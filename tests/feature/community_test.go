package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/handlers/googlelogin"
	"app/services"
	"app/support/charts"
	"app/tests"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLanguageMetadataPersistsWithoutWebFilter(t *testing.T) {
	c := tests.New(t)
	bali := song("bali-song")
	bali.Language = "Bali"
	jawa := song("jawa-song")
	jawa.Language = "Jawa"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{bali, jawa}); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord?language=Bali&q=Pulang").AssertOK().AssertSeeHTML(`href="/chord/bali-song"`).AssertSeeHTML(`href="/chord/jawa-song"`).AssertDontSeeHTML(`name="language"`).AssertHeaderMissing("Set-Cookie")
	c.GetJSON("/api/v1/songs?language=Bali").AssertOK().AssertJSONPath("meta.total", 1).AssertJSONPath("data.0.language", "Bali")
	c.GetJSON("/api/v1/songs/bali-song").AssertOK().AssertJSONPath("data.language", "Bali")
	c.GetJSON("/api/v1/artists?language=Bali").AssertBadRequest()
	c.Get("/chord?language=unlisted").AssertOK().AssertSeeHTML(`href="/chord/bali-song"`).AssertSeeHTML(`href="/chord/jawa-song"`).AssertHeaderMissing("X-Robots-Tag")
	bali.Language = ""
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{bali}); err == nil {
		t.Fatal("empty language import must fail without clearing the existing language")
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": "bali-song", "language": "Bali"})
	u := adminUser(c)
	id := artistID(t, c)
	c.ActingAs(&u).Get("/admin/songs/create").AssertOK().AssertSeeHTML(`name="language"`)
	form := adminSongForm(id)
	form.Set("language", "Inggris")
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"slug": "new-studio-song", "language": "Inggris"})
}
func TestRequestsUsePrivateInbox(t *testing.T) {
	c := tests.New(t)
	c.Get("/request-chord").AssertOK().AssertSeeHTML(`<option value="request" selected>`).AssertHeader("Cache-Control", "no-store, private")
	form := reportForm()
	form.Set("category", "request")
	c.Post("/kontak", form).AssertRedirect("/request-chord")
	c.AssertDatabaseHas("reports", db.Values{"category": "request", "status": "new"})
	c.NewBrowser().Get("/").AssertOK().AssertDontSee(form.Get("message"))
}
func TestCommentAuthEscapingRepliesAndDraftExclusion(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.Get("/chord/pulang-pelan-pelan/komentar").AssertOK().AssertSee("Komentar akan tersedia").AssertHeader("Cache-Control", "no-store, private")
	c.Post("/chord/pulang-pelan-pelan/komentar", url.Values{"body": {"hello"}}).AssertUnauthorized()
	c.Get("/auth/google?lagu=pulang-pelan-pelan").AssertStatus(503)
	c.Get("/auth/google/callback?state=forged&code=fake").AssertBadRequest()
	u := c.Create(factories.User)
	if _, err := db.Exec(c.Context(), "insert into visitors(id,google_sub)values(?,'original-test')", u.ID); err != nil {
		t.Fatal(err)
	}
	browser := c.NewBrowser().ActingAs(&u)
	browser.Post("/chord/pulang-pelan-pelan/komentar", url.Values{"body": {"<script>test</script>"}}).AssertRedirect("/chord/pulang-pelan-pelan/komentar").AssertSeeHTML("&lt;script&gt;test&lt;/script&gt;").AssertDontSeeHTML("<script>test</script>")
	id, err := db.SelectOne[int64](c.Context(), "select id from comments order by id limit 1")
	if err != nil {
		t.Fatal(err)
	}
	browser.Post("/chord/pulang-pelan-pelan/komentar", url.Values{"body": {"A reply"}, "parent": {fmt.Sprint(id)}}).AssertValid().AssertSee("A reply")
	browser.Post("/chord/nada-pertama/komentar", url.Values{"body": {"wrong song"}, "parent": {fmt.Sprint(id)}}).AssertStatus(422)
	browser.WithHeader("Sec-Fetch-Site", "cross-site").Post("/chord/pulang-pelan-pelan/komentar", url.Values{"body": {"forged"}}).AssertStatus(419)
	draft := song("private-comments")
	draft.Status = "draft"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{draft}); err != nil {
		t.Fatal(err)
	}
	c.NewBrowser().Get("/chord/private-comments/komentar").AssertNotFound()
	c.NewBrowser().Get("/chord/pulang-pelan-pelan").AssertOK().AssertHeaderMissing("Set-Cookie")
}

type googleTransport func(*http.Request) (*http.Response, error)

func (f googleTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestGoogleCallbackStateReplayAndIndependentVisitorIdentity(t *testing.T) {
	for _, localProxy := range []bool{false, true} {
		t.Run(fmt.Sprintf("local_proxy=%t", localProxy), func(t *testing.T) { testGoogleCallback(t, localProxy) })
	}
}
func testGoogleCallback(t *testing.T, localProxy bool) {
	c := tests.New(t)
	c.Seed("demo")
	svc := services.From(c.Context())
	svc.GoogleLocalProxy = localProxy
	svc.GoogleID = "test-client"
	svc.GoogleSecret = "test-secret"
	calls := 0
	svc.HTTP = &http.Client{Transport: googleTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if localProxy {
			if r.URL.Scheme != "http" || r.URL.Host != "127.0.0.1:18131" {
				t.Fatalf("OAuth did not stay on loopback: %s", r.URL)
			}
			switch r.URL.Path {
			case "/token":
				r.URL.Host = "oauth2.googleapis.com"
			case "/userinfo":
				r.URL.Host = "openidconnect.googleapis.com"
			default:
				t.Fatalf("unexpected proxy path %s", r.URL.Path)
			}
		} else if r.URL.Scheme != "https" {
			t.Fatal("direct Google transport must use TLS")
		}
		body := `{"access_token":"test-access","token_type":"Bearer"}`
		if r.URL.Host == "oauth2.googleapis.com" {
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("code_verifier") != "test-verifier" {
				t.Fatal("missing PKCE verifier")
			}
		} else if r.URL.Host == "openidconnect.googleapis.com" {
			if r.Header.Get("Authorization") != "Bearer test-access" {
				t.Fatal("missing bearer")
			}
			body = `{"sub":"google-test-subject","name":"Visitor"}`
		} else {
			t.Fatalf("unexpected host %s", r.URL.Host)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	flow := googlelogin.Flow{State: "test-state", Verifier: "test-verifier", Song: "pulang-pelan-pelan", Expires: date.Now(c.Context()).Unix() + 300}
	browser := c.NewBrowser().WithSession(map[string]any{"google_flow": flow})
	browser.Get("/auth/google/callback?state=test-state&code=test-code").AssertRedirect("/chord/pulang-pelan-pelan#komentar").AssertSessionMissing("google_flow")
	c.AssertDatabaseHas("visitors", db.Values{"google_sub": "google-test-subject"})
	c.AssertDatabaseCount("users", 1)
	c.AssertDatabaseHas("users", db.Values{"name": "Visitor", "is_admin": false})
	browser.Get("/auth/google/callback?state=test-state&code=test-code").AssertBadRequest()
	if calls != 2 {
		t.Fatalf("replayed OAuth request: %d calls", calls)
	}
	browser.Get("/admin").AssertForbidden()
	browser.Post("/auth/logout", nil).AssertRedirect("/chord")
	browser.Post("/chord/pulang-pelan-pelan/komentar", url.Values{"body": {"after logout"}}).AssertUnauthorized()
}
func TestChartLinksOnlyMatchPublishedCatalogue(t *testing.T) {
	c := tests.New(t)
	s := song("chart-match")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	entries := chartSnapshot(0)
	entries[0].Artist, entries[0].Title = s.Artist, s.Title
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	c.Get("/").AssertOK().AssertSee("Lagu trending minggu ini").AssertSeeHTML(`href="/chord/chart-match"`).AssertDontSeeHTML(`href="https://open.spotify.com/`)
	c.Get("/chord/chart-match").AssertOK().AssertSee("Lagu trending minggu ini")
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where slug=?", s.Slug); err != nil {
		t.Fatal(err)
	}
	c.Get("/").AssertOK().AssertDontSeeHTML(`href="/chord/chart-match"`).AssertSeeHTML(`href="/lagu/` + charts.SongSlug(s.Artist, s.Title, entries[0].Track) + `"`).AssertDontSeeHTML(`href="https://open.spotify.com/`)
}

func TestGenreRemovedFromWebAndOptionalForEditors(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	for _, path := range []string{"/", "/chord", "/chord/pulang-pelan-pelan"} {
		c.Get(path).AssertOK().AssertDontSeeHTML(`href="/chord?genre=`).AssertDontSeeHTML(`name="genre"`).AssertDontSeeHTML(`<dt>Genre</dt>`)
	}
	u := adminUser(c)
	c.ActingAs(&u).Get("/admin/songs/create").AssertOK().AssertDontSeeHTML(`name="genre"`)
	form := adminSongForm(artistID(t, c))
	form.Del("genre")
	c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"slug": "new-studio-song", "genre": ""})
	s := song("no-genre-import")
	s.Genre = ""
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
}
