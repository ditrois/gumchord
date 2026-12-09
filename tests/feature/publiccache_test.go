package feature_test

import (
	"app/tests"
	"testing"
)

func TestPublicCacheOnlySharesAnonymousSuccessfulCataloguePages(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	for _, path := range []string{"/", "/chord", "/chord/pulang-pelan-pelan", "/artis", "/artis/gumchord-sessions", "/tools/transpose", "/tools/tuner", "/tersimpan", "/tentang", "/privasi", "/sitemap.xml", "/robots.txt"} {
		c.NewBrowser().Get(path).AssertOK().AssertHeader("Cache-Control", "public, max-age=0, s-maxage=300, must-revalidate").AssertHeaderMissing("Set-Cookie")
	}
	for _, path := range []string{"/chord?q=Pulang", "/chord?page=1", "/?utm_source=example", "/chord?language=Bali"} {
		c.NewBrowser().Get(path).AssertOK().AssertHeader("Cache-Control", "no-store, private")
	}
	for _, header := range []string{"Cookie", "Authorization"} {
		c.NewBrowser().WithHeader(header, "test=private").Get("/").AssertOK().AssertHeader("Cache-Control", "no-store, private")
	}
	c.NewBrowser().Get("/chord/pulang-pelan-pelan/komentar.css").AssertNotFound().AssertHeader("Cache-Control", "no-store, private")
	c.NewBrowser().Get("/chord/not-published").AssertNotFound().AssertHeader("Cache-Control", "no-store, private")
	c.NewBrowser().Get("/chord?page=0").AssertBadRequest().AssertHeader("Cache-Control", "no-store, private")
	c.NewBrowser().Get("/chord?page=2").AssertNotFound().AssertHeader("Cache-Control", "no-store, private")
	for _, path := range []string{"/kontak", "/request-chord", "/admin/login", "/chord/pulang-pelan-pelan/komentar"} {
		c.NewBrowser().Get(path).AssertOK().AssertHeader("Cache-Control", "no-store, private")
	}
	c.NewBrowser().Get("/auth/google").AssertStatus(503).AssertHeader("Cache-Control", "no-store, private")
	c.NewBrowser().Get("/api/v1/songs").AssertOK().AssertHeader("Cache-Control", "no-store")
}
