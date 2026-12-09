package feature_test

import (
	"app/tests"
	"testing"
)

func TestLegacyPrivacyPermanentlyRedirectsToCurrentPolicy(t *testing.T) {
	c := tests.New(t)
	for _, agent := range []string{"Mozilla/5.0", "Googlebot/2.1 (+http://www.google.com/bot.html)"} {
		t.Run(agent, func(t *testing.T) {
			for _, path := range []string{"/privacy", "/privacy?utm_source=legacy"} {
				c.NewBrowser().WithHeader("User-Agent", agent).WithoutRedirects().Get(path).
					AssertStatus(301).AssertHeader("Location", "/privasi").AssertHeaderMissing("Set-Cookie")
			}
			c.NewBrowser().WithHeader("User-Agent", agent).WithoutRedirects().Head("/privacy").
				AssertStatus(301).AssertHeader("Location", "/privasi")
			res := c.NewBrowser().WithHeader("User-Agent", agent).Get("/privacy").
				AssertRedirect("/privasi").AssertOK().AssertSee("Kebijakan privasi").
				AssertSeeHTML(`rel="canonical" href="http://localhost:8510/privasi"`).
				AssertSeeHTML(`href="/privasi">Privasi</a>`).AssertHeaderMissing("Location")
			if len(res.Redirects) != 1 {
				t.Errorf("want one redirect to the current policy, got %d", len(res.Redirects))
			}
		})
	}
	c.NewBrowser().WithoutRedirects().Get("/privasi").AssertOK().AssertHeaderMissing("Location")
}

func TestUnrelatedRemovedPagesKeepRealNotFoundResponses(t *testing.T) {
	c := tests.New(t)
	for _, path := range []string{"/terms", "/upgrade", "/privacy/missing", "/missing-route"} {
		c.NewBrowser().WithoutRedirects().Get(path).AssertNotFound().AssertHeaderMissing("Location")
	}
}
