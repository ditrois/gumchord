package feature_test

import (
	"app/support/tuner"
	"app/tests"
	"encoding/json/v2"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestTunerRendersSharedTuningsWithoutSessionsOrAudioAutostart(t *testing.T) {
	c := tests.New(t)
	response := c.NewBrowser().Get("/tools/tuner").AssertOK().AssertHeaderMissing("Set-Cookie").AssertHeaderMissing("X-Robots-Tag").
		AssertSeeHTML(`rel="canonical" href="http://localhost:8510/tools/tuner"`).
		AssertSeeHTML(`href="/tools/tuner" aria-current="page"`).
		AssertSeeHTML(`/assets/tuner.mjs?v=20261208-tuner`).AssertSee("Guitalele standar").AssertSee("Ukulele standar (high G)").
		AssertSeeHTML(`id="tuner-controls" class="tuner-actions" hidden`).AssertSee("Mikrofon tidak aktif.")
	doc, err := html.Parse(strings.NewReader(response.Body))
	if err != nil {
		t.Fatal(err)
	}
	var presets []tuner.Instrument
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		for _, attr := range node.Attr {
			if attr.Key == "autoplay" {
				t.Fatal("audio must not autoplay")
			}
			if attr.Key == "id" && attr.Val == "tuner-presets" {
				var raw strings.Builder
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					raw.WriteString(child.Data)
				}
				if err := json.Unmarshal([]byte(raw.String()), &presets); err != nil {
					t.Fatalf("invalid contextual preset JSON: %v", err)
				}
			}
		}
	}
	if len(presets) != 3 || len(presets[2].Strings) != 4 || presets[2].Strings[0].Note != "G4" {
		t.Fatalf("incorrect rendered presets: %+v", presets)
	}
	c.NewBrowser().Head("/tools/tuner").AssertOK().AssertHeaderMissing("Set-Cookie").AssertHeaderMissing("X-Robots-Tag")
	c.Get("/sitemap.xml").AssertOK().AssertSee("http://localhost:8510/tools/tuner")
	for _, path := range []string{"/tools/transpose", "/privasi"} {
		c.Get(path).AssertOK().AssertDontSeeHTML(`src="/assets/tuner.mjs`).AssertSeeHTML(`href="/tools/tuner"`)
	}
	c.Get("/privasi").AssertSee("tanpa direkam, disimpan, atau diunggah")
}
