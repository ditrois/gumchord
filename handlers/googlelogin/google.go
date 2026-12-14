package googlelogin

import (
	"app/models"
	"app/services"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/web"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Flow struct {
	State, Verifier, Song string
	Expires               int64
}

func random() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func callback(r *web.Request) string {
	return strings.TrimRight(config.From(r).App.URL, "/") + "/auth/google/callback"
}
func Create(r *web.Request) *web.Response {
	s := services.From(r)
	if s.GoogleID == "" || s.GoogleSecret == "" {
		return web.Text("Login Google belum dikonfigurasi oleh pengelola.").WithStatus(503)
	}
	slug := r.URL.Query().Get("lagu")
	if _, err := db.SelectOne[int64](r, "select id from songs where slug=? and status='published'", slug); err != nil {
		return web.Fail(err)
	}
	if user := models.CurrentUser(r); user != nil && (user.IsAdmin || user.CanSubmitChords) {
		return web.Redirect("/chord/" + slug + "#komentar")
	}
	flow := Flow{State: random(), Verifier: random(), Song: slug, Expires: date.Now(r).Add(10 * time.Minute).Unix()}
	r.Session().Put("google_flow", flow)
	sum := sha256.Sum256([]byte(flow.Verifier))
	q := url.Values{"client_id": {s.GoogleID}, "redirect_uri": {callback(r)}, "response_type": {"code"}, "scope": {"openid profile"}, "state": {flow.State}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	return web.Redirect("https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode())
}
func Show(r *web.Request) *web.Response {
	flow, ok := r.Session().Value[Flow]("google_flow")
	r.Session().Forget("google_flow")
	if !ok || flow.State == "" || subtle.ConstantTimeCompare([]byte(flow.State), []byte(r.URL.Query().Get("state"))) != 1 || flow.Expires < date.Now(r).Unix() {
		return web.Abort(400)
	}
	if r.URL.Query().Get("error") != "" {
		return web.Redirect("/chord/" + flow.Song)
	}
	if user := models.CurrentUser(r); user != nil && (user.IsAdmin || user.CanSubmitChords) {
		return web.Redirect("/chord/" + flow.Song + "#komentar")
	}
	code := r.URL.Query().Get("code")
	if code == "" || len(code) > 4096 {
		return web.Abort(400)
	}
	s := services.From(r)
	form := url.Values{"code": {code}, "client_id": {s.GoogleID}, "client_secret": {s.GoogleSecret}, "redirect_uri": {callback(r)}, "grant_type": {"authorization_code"}, "code_verifier": {flow.Verifier}}
	req, err := http.NewRequestWithContext(r, "POST", googleEndpoint(s.GoogleLocalProxy, "token"), strings.NewReader(form.Encode()))
	if err != nil {
		return web.Fail(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := s.HTTP.Do(req)
	if err != nil {
		return web.Text("Login Google gagal. Silakan coba lagi.").WithStatus(502)
	}
	defer response.Body.Close()
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if response.StatusCode != 200 || json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&token) != nil || token.AccessToken == "" || !strings.EqualFold(token.TokenType, "Bearer") {
		return web.Abort(400)
	}
	req, err = http.NewRequestWithContext(r, "GET", googleEndpoint(s.GoogleLocalProxy, "userinfo"), nil)
	if err != nil {
		return web.Fail(err)
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	profile, err := s.HTTP.Do(req)
	if err != nil {
		return web.Text("Profil Google gagal dimuat. Silakan coba lagi.").WithStatus(502)
	}
	defer profile.Body.Close()
	var user struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
	}
	if profile.StatusCode != 200 || json.NewDecoder(io.LimitReader(profile.Body, 64<<10)).Decode(&user) != nil || user.Sub == "" || len(user.Sub) > 255 || strings.TrimSpace(user.Name) == "" || len(user.Name) > 500 {
		return web.Abort(400)
	}

	var identity models.User
	err = db.Transaction(r, func(ctx context.Context) error {
		id, lookupErr := db.SelectOne[int64](ctx, "select id from visitors where google_sub=?", user.Sub)
		if lookupErr != nil {
			var missing *db.NotFoundError
			if !errors.As(lookupErr, &missing) {
				return lookupErr
			}
			disabledPassword, err := hash.Make(ctx, random())
			if err != nil {
				return err
			}
			now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
			result, err := db.Exec(ctx, "insert into users(name,email,password,is_admin,created_at,updated_at)values(?,?,?,0,?,?)", user.Name, random()+"@visitors.invalid", disabledPassword, now, now)
			if err != nil {
				return err
			}
			id, err = result.LastInsertId()
			if err != nil {
				return err
			}
			if _, err = db.Exec(ctx, "insert into visitors(id,google_sub)values(?,?)", id, user.Sub); err != nil {
				return err
			}
		}
		var err error
		identity, err = db.SelectOne[models.User](ctx, "select * from users where id=? and is_admin=0", id)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "update users set name=? where id=?", user.Name, id)
		identity.Name = user.Name
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	if err = auth.Login(r, &identity, false); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/chord/" + flow.Song + "#komentar")
}
func Destroy(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil && (user.IsAdmin || user.CanSubmitChords) {
		return web.Text("Sesi Studio tetap aktif. Gunakan tombol Keluar di Studio untuk mengakhirinya.").WithStatus(403)
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/chord")
}

func googleEndpoint(localProxy bool, endpoint string) string {
	if localProxy {
		return "http://127.0.0.1:18131/" + endpoint
	}
	if endpoint == "token" {
		return "https://oauth2.googleapis.com/token"
	}
	return "https://openidconnect.googleapis.com/v1/userinfo"
}
