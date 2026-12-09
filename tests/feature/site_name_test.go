package feature_test

import (
	"app/resources"
	"app/tests"
	"bytes"
	"encoding/json/v2"
	"html/template"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"golang.org/x/net/html"
)

func TestHomepageDeclaresOneCanonicalWebSite(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://gumchord.com/"}))
	for _, path := range []string{"/", "/?utm_source=test"} {
		res := c.Get(path).AssertOK().AssertHeaderMissing("X-Robots-Tag").
			AssertSeeHTML(`aria-label="GumChord beranda"`).
			AssertSeeHTML(`property="og:site_name" content="GumChord"`).
			AssertSeeHTML(`rel="canonical" href="https://gumchord.com/"`)
		nodes := websiteNodes(t, res.Body)
		if len(nodes) != 1 {
			t.Fatalf("%s: want one WebSite entity, got %d", path, len(nodes))
		}
		want := map[string]any{"@context": "https://schema.org", "@type": "WebSite", "name": "GumChord", "url": "https://gumchord.com/"}
		if len(nodes[0]) != len(want) {
			t.Errorf("unexpected site identity fields: %v", nodes[0])
		}
		for key, value := range want {
			if nodes[0][key] != value {
				t.Errorf("%s = %v, want %v", key, nodes[0][key], value)
			}
		}
	}
}

func TestWebSiteIdentityIsOnlyOnHomepage(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	for _, path := range []string{"/chord", "/chord/pulang-pelan-pelan", "/artis", "/artis/gumchord-sessions", "/tools/transpose", "/tools/tuner", "/tersimpan", "/privasi"} {
		res := c.Get(path).AssertOK()
		if nodes := websiteNodes(t, res.Body); len(nodes) != 0 {
			t.Errorf("%s must not redeclare the homepage WebSite entity", path)
		}
	}
}

func TestSiteNameTemplateEscapesJSONAndScriptTerminators(t *testing.T) {
	view, err := template.ParseFS(resources.Views, "site-name.html")
	if err != nil {
		t.Fatal(err)
	}
	canonical := "https://example.test/?q=\"</script><script id=\"schema-injection\">alert(1)</script>&line=\u2028\u2029"
	var out bytes.Buffer
	if err := view.Execute(&out, map[string]string{"Canonical": canonical}); err != nil {
		t.Fatal(err)
	}
	nodes := websiteNodes(t, out.String())
	if len(nodes) != 1 || nodes[0]["url"] != canonical {
		t.Fatalf("JSON must round-trip the original URL safely, got %v", nodes)
	}
	if strings.Contains(out.String(), `<script id="schema-injection">`) {
		t.Fatal("canonical URL escaped its JSON-LD script")
	}
}

func websiteNodes(t *testing.T, body string) []map[string]any {
	t.Helper()
	var nodes []map[string]any
	for _, entity := range schemaNodes(t, body) {
		if entity["@type"] == "WebSite" {
			nodes = append(nodes, entity)
		}
	}
	return nodes
}

func schemaNodes(t *testing.T, body string) []map[string]any {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var nodes []map[string]any
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "script" {
			continue
		}
		for _, attr := range node.Attr {
			if attr.Key != "type" || attr.Val != "application/ld+json" {
				continue
			}
			var raw strings.Builder
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				raw.WriteString(child.Data)
			}
			if strings.HasPrefix(strings.TrimSpace(raw.String()), "[") {
				var entities []map[string]any
				if err := json.Unmarshal([]byte(raw.String()), &entities); err != nil {
					t.Fatalf("invalid rendered JSON-LD array: %v", err)
				}
				nodes = append(nodes, entities...)
			} else {
				var entity map[string]any
				if err := json.Unmarshal([]byte(raw.String()), &entity); err != nil {
					t.Fatalf("invalid rendered JSON-LD: %v", err)
				}
				nodes = append(nodes, entity)
			}
		}
	}
	return nodes
}
