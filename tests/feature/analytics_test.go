package feature_test

import (
	"app/services"
	"app/tests"
	"go.laravel.com/laraveltest"
	"testing"
)

func TestAnalyticsIsDisabledWithoutAValidMeasurementID(t *testing.T) {
	for _, id := range []string{"", "G-bad", `G-TEST1234\"><script>alert(1)</script>`, "AW-123456789"} {
		t.Run(id, func(t *testing.T) {
			c := tests.New(t, laraveltest.Env(map[string]string{"GA_MEASUREMENT_ID": id}))
			c.Get("/").AssertOK().AssertDontSeeHTML(`name="gumchord-ga4"`).AssertDontSeeHTML(`id="analytics-consent"`).AssertDontSeeHTML(`id="analytics-settings"`)
		})
	}
}

func TestAnalyticsHasNoBannerOrSitePreferences(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"GA_MEASUREMENT_ID": "G-TEST123456"}))
	c.Seed("demo")
	for _, path := range []string{"/", "/chord", "/chord?q=hello%40example.com", "/chord/pulang-pelan-pelan", "/artis", "/artis/gumchord-sessions", "/tools/transpose", "/tools/tuner", "/tersimpan", "/tentang", "/privasi"} {
		c.Get(path).AssertOK().AssertSeeHTML(`name="gumchord-ga4" content="G-TEST123456"`).AssertSeeHTML(`/assets/analytics.mjs?v=20261208-auto-analytics`).AssertDontSeeHTML(`id="analytics-consent"`).AssertDontSeeHTML(`id="analytics-settings"`).AssertDontSeeHTML(`href="/privasi#analitik"`).AssertDontSeeHTML(`data-analytics-choice`).AssertDontSeeHTML(`id="analytics-status"`).AssertDontSeeHTML(`https://www.googletagmanager.com/gtag/js`)
	}
	for _, path := range []string{"/", "/chord", "/chord/pulang-pelan-pelan", "/artis", "/tools/transpose", "/tools/tuner", "/tersimpan", "/tentang"} {
		c.Get(path).AssertOK().AssertDontSeeHTML(`data-analytics-choice`).AssertDontSeeHTML(`class="analytics-preferences"`)
	}
	c.Get("/privasi").AssertOK().AssertSeeHTML(`id="analitik"`).AssertDontSeeHTML(`class="analytics-preferences"`).AssertDontSee("Tolak analitik").AssertDontSee("Izinkan analitik").AssertSee("Google Analytics dimuat otomatis").AssertDontSeeHTML(`id="analytics-close"`)
	c.Get("/chord?q=hello%40example.com").AssertSeeHTML(`data-analytics-results="0"`)
	for _, path := range []string{"/kontak?email=hello%40example.com", "/request-chord", "/admin/login", "/chord/pulang-pelan-pelan/komentar"} {
		c.NewBrowser().Get(path).AssertOK().AssertDontSeeHTML(`name="gumchord-ga4"`).AssertDontSeeHTML(`/assets/analytics.mjs`).AssertDontSeeHTML(`id="analytics-consent"`)
	}
	for _, path := range []string{"/missing-page", "/chord/missing-song"} {
		c.Get(path).AssertNotFound().AssertDontSeeHTML(`name="gumchord-ga4"`).AssertDontSeeHTML(`/assets/analytics.mjs`)
	}
	c.GetJSON("/api/v1/songs").AssertOK().AssertDontSee("G-TEST123456")
}

func TestAnalyticsCanonicalBoundaryRejectsPrivateAndExternalURLs(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"GA_MEASUREMENT_ID": "G-TEST123456"}))
	for _, canonical := range []string{"", "https://example.com/chord", "http://localhost:8510/admin", "http://localhost:8510/kontak", "http://localhost:8510/auth/google/callback", "http://localhost:8510/chord/test/komentar", "http://localhost:8510/chord?q=email@example.com", "http://localhost:8510/chord#token", "http://user:pass@localhost:8510/chord", "http://localhost:8510/chord?page=1", "http://localhost:8510/chord?page=02", "http://localhost:8510/chord?page=10001", "http://localhost:8510/chord?page=2&q=email@example.com", "http://localhost:8510/chord?page=2&page=3", "http://localhost:8510/chord/song?page=2", "http://localhost:8510/artis?page=2", "http://localhost:8510/privasi?page=2"} {
		if got := services.AnalyticsID(c.Context(), canonical); got != "" {
			t.Fatalf("tracking enabled for %q", canonical)
		}
	}
	for _, canonical := range []string{"http://localhost:8510/lagu/original-song", "http://localhost:8510/chord?page=2", "http://localhost:8510/artis/studio-latihan?page=10000"} {
		if got := services.AnalyticsID(c.Context(), canonical); got != "G-TEST123456" {
			t.Fatalf("public page was not eligible: %q", canonical)
		}
	}
}
