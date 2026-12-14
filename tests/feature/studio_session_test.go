package feature_test

import (
	"app/database/factories"
	"app/handlers/googlelogin"
	"app/models"
	"app/services"
	"app/tests"
	"fmt"
	"go.laravel.com/date"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestCommentLoginAndLogoutCannotReplaceStudioSession(t *testing.T) {
	for _, admin := range []bool{true, false} {
		t.Run(map[bool]string{true: "admin", false: "contributor"}[admin], func(t *testing.T) {
			c := tests.New(t)
			c.Seed("demo")
			u := c.Create(factories.User, func(u *models.User) { u.IsAdmin = admin; u.CanSubmitChords = !admin })
			svc := services.From(c.Context())
			svc.GoogleID = "fixture-client"
			svc.GoogleSecret = "fixture-secret"
			var external atomic.Int64
			svc.HTTP = &http.Client{Transport: googleTransport(func(r *http.Request) (*http.Response, error) {
				external.Add(1)
				return nil, fmt.Errorf("unexpected external OAuth")
			})}
			flow := googlelogin.Flow{State: "fixture-state", Verifier: "fixture-verifier", Song: "pulang-pelan-pelan", Expires: date.Now(c.Context()).Unix() + 300}
			c.WithSession(map[string]any{"google_flow": flow})
			c.Get("/admin/login").AssertOK()
			destination := "/admin"
			if !admin {
				destination = "/tugas-buat-chord"
			}
			c.Post("/admin/login", url.Values{"email": {u.Email}, "password": {"password"}}).AssertRedirect(destination).AssertAuthenticatedAs(&u)
			c.Get("/auth/google?lagu=pulang-pelan-pelan").AssertRedirect("/chord/pulang-pelan-pelan#komentar").AssertAuthenticatedAs(&u)
			c.Get("/auth/google/callback?state=fixture-state&code=fixture-code").AssertRedirect("/chord/pulang-pelan-pelan#komentar").AssertAuthenticatedAs(&u).AssertSessionMissing("google_flow")
			c.Post("/auth/logout", nil).AssertForbidden().AssertAuthenticatedAs(&u)
			c.Get("/chord/pulang-pelan-pelan/komentar").AssertOK().AssertSee("Sesi Studio aktif").AssertDontSee("Masuk dengan Google")
			c.Get("/admin/login").AssertRedirect(destination)
			if admin {
				c.Get("/admin/songs").AssertOK()
			} else {
				c.Get("/tugas-buat-chord").AssertOK()
				c.Get("/admin/songs").AssertForbidden()
			}
			if external.Load() != 0 {
				t.Fatal("external OAuth replaced Studio session")
			}
			c.AssertDatabaseCount("visitors", 0)
		})
	}
}

func TestVisitorCanSignIntoStudioWithoutRedirectingIntoForbiddenPage(t *testing.T) {
	c := tests.New(t)
	visitor := c.Create(factories.User)
	admin := adminUser(c)
	c.ActingAs(&visitor).Get("/admin/songs").AssertForbidden().AssertSee("Akun admin diperlukan").AssertSeeHTML(`href="/admin/login"`).AssertDontSee("Tambah lagu")
	c.ActingAs(&visitor).Get("/admin/login").AssertOK().AssertSee("Email admin")
	c.ActingAs(&visitor).Post("/admin/login", url.Values{"email": {admin.Email}, "password": {"password"}}).AssertRedirect("/admin")
	c.NewBrowser().Get("/admin/songs").AssertRedirect("/admin/login")
}

func TestExpiredStudioSessionRequestsLoginWithoutGrantingAccess(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.Get("/admin/login").AssertOK()
	c.Post("/admin/login", url.Values{"email": {u.Email}, "password": {"password"}}).AssertAuthenticatedAs(&u)
	c.Travel(121 * time.Minute)
	c.Get("/admin/songs").AssertRedirect("/admin/login").AssertGuest()
	c.PostJSON("/admin/publications", map[string]any{"enabled": "1"}).AssertUnauthorized()
}
