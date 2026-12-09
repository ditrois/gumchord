package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"net/url"
	"strings"
	"testing"
	"time"
)

func reportForm() url.Values {
	return url.Values{"category": {"correction"}, "name": {"Test Reporter"}, "email": {"reporter@example.invalid"}, "page_url": {"http://localhost:8510/chord/test-song"}, "message": {"The verse chord alignment needs a closer review."}}
}
func TestContactFormPrefillsOnlyPublishedSongsAndRemainsPrivate(t *testing.T) {
	c := tests.New(t)
	published := song("public-report-song")
	draft := song("secret-report-song")
	draft.Status = "draft"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{published, draft}); err != nil {
		t.Fatal(err)
	}
	c.Get("/kontak").AssertOK().AssertSee("Bantu chord-nya makin pas.").AssertSeeHTML(`name="_token"`).AssertHeader("Cache-Control", "no-store, private").AssertHeaderMissing("X-Robots-Tag")
	c.Get("/kontak?lagu=public-report-song").AssertOK().AssertSeeHTML(`value="http://localhost:8510/chord/public-report-song"`).AssertSeeHTML(`rel="canonical" href="http://localhost:8510/kontak"`).AssertHeader("X-Robots-Tag", "noindex, follow")
	for _, slug := range []string{"secret-report-song", "missing", "%3Cscript%3E"} {
		c.Get("/kontak?lagu=" + slug).AssertOK().AssertSeeHTML(`placeholder="https://gumchord.com/chord/..." value=""`)
	}
	c.Get("/chord/public-report-song").AssertOK().AssertSeeHTML(`href="/kontak?lagu=public-report-song"`)
	c.Get("/").AssertOK().AssertSee("Kontak &amp; koreksi").AssertHeaderMissing("Set-Cookie")
	c.Get("/sitemap.xml").AssertOK().AssertSee("http://localhost:8510/kontak").AssertDontSee("/admin/reports")
}
func TestReportsAcceptAllCategoriesAndCannotMassAssignStatus(t *testing.T) {
	for _, category := range []string{"correction", "copyright", "general"} {
		t.Run(category, func(t *testing.T) {
			c := tests.New(t)
			f := reportForm()
			f.Set("category", category)
			f.Set("status", "resolved")
			f.Set("revision", "99")
			f.Set("id", "999")
			c.Post("/kontak", f).AssertRedirect("/kontak").AssertSessionHas("report_status", "Pesan diterima. Pengelola akan meninjaunya dan dapat menghubungimu melalui email yang kamu isi.").AssertSee("Pesan diterima.")
			c.AssertDatabaseHas("reports", db.Values{"category": category, "email": "reporter@example.invalid", "status": "new", "revision": 1})
			c.AssertDatabaseCount("reports", 1)
			for _, path := range []string{"/", "/chord", "/kontak", "/sitemap.xml"} {
				c.NewBrowser().Get(path).AssertOK().AssertDontSee("reporter@example.invalid").AssertDontSee(f.Get("message"))
			}
		})
	}
}
func TestReportsValidateBoundariesAndEscapeOldInput(t *testing.T) {
	cases := []struct{ field, value string }{
		{"category", "invalid"}, {"category", ""}, {"name", ""}, {"name", strings.Repeat("x", 121)},
		{"email", "invalid"}, {"email", ""}, {"message", "short"}, {"message", strings.Repeat("x", 6001)},
		{"page_url", "https://evil.example/chord/test"}, {"page_url", "javascript:alert(1)"}, {"page_url", "https://localhost:8510@evil.example"}, {"page_url", strings.Repeat("x", 2049)},
	}
	for _, tc := range cases {
		t.Run(tc.field+tc.value[:min(len(tc.value), 25)], func(t *testing.T) {
			c := tests.New(t)
			f := reportForm()
			f.Set(tc.field, tc.value)
			c.From("/kontak").Post("/kontak", f).AssertInvalid(tc.field)
			c.AssertDatabaseCount("reports", 0)
		})
	}
	c := tests.New(t)
	f := reportForm()
	f.Set("email", "bad")
	f.Set("message", `</textarea><script>alert("report")</script>`)
	c.From("/kontak").Post("/kontak", f).AssertInvalid("email").AssertSessionHasInput("message", f.Get("message")).AssertDontSeeHTML(`<script>alert("report")</script>`).AssertSeeHTML(`&lt;/textarea&gt;&lt;script&gt;`)
	c = tests.New(t)
	f = reportForm()
	f.Del("page_url")
	c.Post("/kontak", f).AssertValid()
	c.AssertDatabaseCount("reports", 1)
	c = tests.New(t)
	f = reportForm()
	f.Set("category", "copyright")
	f.Set("email", "bad")
	c.From("/kontak").Post("/kontak", f).AssertInvalid("email").AssertSeeHTML(`<option value="copyright" selected>Laporan hak cipta</option>`)
}
func TestContactHoneypotCSRFAndRequestLimits(t *testing.T) {
	c := tests.New(t)
	f := reportForm()
	f.Set("website", "https://spam.example")
	c.Post("/kontak", f).AssertSessionHas("report_status", "Pesan diterima. Pengelola akan meninjaunya dan dapat menghubungimu melalui email yang kamu isi.")
	c.AssertDatabaseCount("reports", 0)
	c.NewBrowser().WithHeader("Sec-Fetch-Site", "cross-site").Post("/kontak", reportForm()).AssertStatus(419)
	f = reportForm()
	f.Set("message", strings.Repeat("x", 45000))
	c.NewBrowser().Post("/kontak", f).AssertStatus(413)
	c.AssertDatabaseCount("reports", 0)
}
func TestReportRateLimitsTrackRealVisitorsAndIncludeHourlyLimit(t *testing.T) {
	c := tests.New(t)
	first := c.NewBrowser().WithIP("198.51.100.10")
	for i := range 3 {
		first.WithHeader("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i)).Post("/kontak", reportForm()).AssertValid()
	}
	first.WithHeader("X-Forwarded-For", "203.0.113.99").Post("/kontak", reportForm()).AssertStatus(429)
	c.NewBrowser().WithIP("198.51.100.11").Post("/kontak", reportForm()).AssertValid()
	for range 7 {
		c.Travel(21 * time.Second)
		first.Post("/kontak", reportForm()).AssertValid()
	}
	c.Travel(21 * time.Second)
	first.Post("/kontak", reportForm()).AssertStatus(429)
	c.AssertDatabaseCount("reports", 11)
}
func TestReportInboxRequiresAdminAndEscapesMessages(t *testing.T) {
	c := tests.New(t)
	r := c.Create(factories.Report, func(r *models.Report) {
		r.Message = `<script>reportAttack()</script>`
		r.Name = `<img src=x onerror=bad()>`
	})
	path := fmt.Sprintf("/admin/reports/%d", r.ID)
	for _, p := range []string{"/admin/reports", path} {
		c.Get(p).AssertRedirect("/admin/login")
	}
	c.PostJSON(path, map[string]any{"status": "resolved", "revision": 1}).AssertUnauthorized()
	visitor := c.Create(factories.User)
	for _, p := range []string{"/admin/reports", path} {
		c.ActingAs(&visitor).Get(p).AssertForbidden()
	}
	c.ActingAs(&visitor).PostJSON(path, map[string]any{"status": "resolved", "revision": 1}).AssertForbidden()
	if err := actions.UpdateReport(auth.WithUser(c.Context(), &visitor), r.ID, actions.ReportStatus{Status: "resolved", Revision: 1}); err == nil {
		t.Fatal("direct unauthorized report update allowed")
	}
	u := adminUser(c)
	c.ActingAs(&u).Get("/admin/reports").AssertOK().AssertSee("Laporan pengunjung.").AssertDontSeeHTML(`<img src=x onerror=bad()>`).AssertHeader("Cache-Control", "no-store, private").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	c.ActingAs(&u).Get(path).AssertOK().AssertSeeHTML(`&lt;script&gt;reportAttack()&lt;/script&gt;`).AssertDontSeeHTML(`<script>reportAttack()</script>`).AssertSee(r.Email)
	c.NewBrowser().Get(fmt.Sprintf("/reports/%d", r.ID)).AssertNotFound()
}
func TestReportStatusUpdatesAreValidatedAndRevisionProtected(t *testing.T) {
	c := tests.New(t)
	r := c.Create(factories.Report)
	u := adminUser(c)
	path := fmt.Sprintf("/admin/reports/%d", r.ID)
	c.ActingAs(&u).From(path).Post(path, url.Values{"status": {"resolved"}, "revision": {"1"}}).AssertSessionHas("status", "Status laporan disimpan.").AssertSeeHTML(`<option value="resolved" selected>Selesai</option>`)
	c.AssertDatabaseHas("reports", db.Values{"id": r.ID, "status": "resolved", "revision": 2})
	c.ActingAs(&u).From(path).Post(path, url.Values{"status": {"spam"}, "revision": {"1"}}).AssertInvalid("revision")
	c.ActingAs(&u).From(path).Post(path, url.Values{"status": {"invalid"}, "revision": {"2"}}).AssertInvalid("status")
	c.ActingAs(&u).From(path).Post(path, url.Values{"status": {"spam"}}).AssertInvalid("revision")
	c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post(path, url.Values{"status": {"spam"}, "revision": {"2"}}).AssertStatus(419)
	c.ActingAs(&u).Post(path, url.Values{"status": {"spam"}, "revision": {"2"}}).AssertValid()
	c.ActingAs(&u).Post(path, url.Values{"status": {"new"}, "revision": {"3"}}).AssertValid()
	c.AssertDatabaseHas("reports", db.Values{"id": r.ID, "status": "new", "revision": 4})
}
func TestReportInboxFiltersPaginatesAndHandlesMissingRecords(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	for i := range 26 {
		c.Create(factories.Report, func(r *models.Report) {
			r.Name = fmt.Sprintf("Reporter %02d", i)
			if i == 0 {
				r.Status = "resolved"
			}
		})
	}
	c.ActingAs(&u).Get("/admin/reports").AssertOK().AssertSee("Reporter 25").AssertDontSee("Reporter 00").AssertSee("Berikutnya")
	c.ActingAs(&u).Get("/admin/reports?page=2").AssertOK().AssertSee("Reporter 00").AssertDontSee("Reporter 25")
	c.ActingAs(&u).Get("/admin/reports?status=resolved").AssertOK().AssertSee("Reporter 00").AssertDontSee("Reporter 25")
	c.ActingAs(&u).Get("/admin/reports?status=spam").AssertOK().AssertSee("Belum ada laporan yang cocok.")
	for _, p := range []string{"/admin/reports?status=bogus", "/admin/reports?page=-1", "/admin/reports?page=no"} {
		c.ActingAs(&u).Get(p).AssertStatus(400)
	}
	for _, p := range []string{"/admin/reports/bad", "/admin/reports/0", "/admin/reports/99999"} {
		c.ActingAs(&u).Get(p).AssertNotFound()
		c.ActingAs(&u).Post(p, nil).AssertNotFound()
	}
}
