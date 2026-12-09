package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"golang.org/x/net/html"
)

func TestSongBreadcrumbSchemaMatchesVisibleNavigationAndCanonicalURLs(t *testing.T) {
	for _, collaboration := range []bool{false, true} {
		t.Run(fmt.Sprint(collaboration), func(t *testing.T) {
			c := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://gumchord.com/"}))
			s := song("breadcrumb-song")
			s.Title, s.Artist, s.ArtistSlug = "Iqro'", "Raim Laode", "raim-laode"
			if collaboration {
				s.Collaborators = []actions.ArtistInput{{Name: "Guest Artist", Slug: "guest-artist"}}
			}
			if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
				t.Fatal(err)
			}
			for _, query := range []string{"", "?utm_source=test"} {
				res := c.Get("/chord/" + s.Slug + query).AssertOK().AssertHeaderMissing("X-Robots-Tag")
				assertBreadcrumbMatchesNavigation(t, c, res.Body, "https://gumchord.com", "/chord/"+s.Slug, s.Title, 1+len(s.Collaborators))
			}
		})
	}
}

func TestBreadcrumbSchemaEscapesArtistAndSongText(t *testing.T) {
	c := tests.New(t)
	s := song("escaped-breadcrumb")
	s.Artist = `Ruang "Senja" & <Musik>`
	s.Title = `Nada </script><script id="breadcrumb-injection">alert(1)</script> & "é"`
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	res := c.Get("/chord/" + s.Slug).AssertOK().AssertDontSeeHTML(`<script id="breadcrumb-injection">`)
	assertBreadcrumbMatchesNavigation(t, c, res.Body, "http://localhost:8510", "/chord/"+s.Slug, s.Title, 1)
}

func TestBreadcrumbSchemaStaysOffPrivateAndNonSongPages(t *testing.T) {
	c := tests.New(t)
	public := song("breadcrumb-public")
	draft, ready := song("breadcrumb-draft"), song("breadcrumb-ready")
	draft.Status, ready.Status = "draft", "draft"
	draft.Title, ready.Title = "Hidden breadcrumb draft", "Hidden breadcrumb ready"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{public, draft, ready}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set status='ready' where slug=?", ready.Slug); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/chord", "/artis", "/artis/studio-latihan", "/tools/transpose", "/tersimpan", "/privasi"} {
		res := c.Get(path).AssertOK().AssertDontSee(draft.Title).AssertDontSee(ready.Title)
		if len(breadcrumbNodes(t, res.Body)) != 0 {
			t.Errorf("%s must not contain a song BreadcrumbList", path)
		}
	}
	for _, slug := range []string{draft.Slug, ready.Slug, "missing-breadcrumb"} {
		res := c.Get("/chord/" + slug).AssertNotFound()
		if len(breadcrumbNodes(t, res.Body)) != 0 {
			t.Errorf("private/missing song %s exposes breadcrumb metadata", slug)
		}
	}
}

func assertBreadcrumbMatchesNavigation(t *testing.T, c *laraveltest.Client, body, root, songPath, title string, artists int) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var names, paths []string
	for node := range doc.Descendants() {
		if node.Data != "nav" {
			continue
		}
		for _, attr := range node.Attr {
			if attr.Key != "class" || attr.Val != "breadcrumb" {
				continue
			}
			for link := range node.Descendants() {
				if link.Type != html.ElementNode || link.Data != "a" {
					continue
				}
				for _, a := range link.Attr {
					if a.Key == "href" {
						paths = append(paths, a.Val)
					}
				}
				var text strings.Builder
				for child := range link.Descendants() {
					if child.Type == html.TextNode {
						text.WriteString(child.Data)
					}
				}
				names = append(names, text.String())
			}
			if node.LastChild == nil || node.LastChild.FirstChild == nil || node.LastChild.FirstChild.Data != title {
				t.Fatal("visible breadcrumb must preserve the current unlinked song title")
			}
		}
	}
	nodes := breadcrumbNodes(t, body)
	if len(nodes) != artists || len(names) != artists+1 || len(paths) != len(names) {
		t.Fatalf("want %d trails matching visible navigation, got schema=%d names=%v paths=%v", artists, len(nodes), names, paths)
	}
	for i, entity := range nodes {
		if entity["@context"] != "https://schema.org" {
			t.Error("missing schema context")
		}
		items, ok := entity["itemListElement"].([]any)
		if !ok || len(items) != 3 {
			t.Fatalf("want three ordered breadcrumb items, got %v", entity)
		}
		wantNames := []string{names[0], names[i+1], title}
		wantPaths := []string{paths[0], paths[i+1], songPath}
		for j, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok || item["@type"] != "ListItem" || item["position"] != float64(j+1) || item["name"] != wantNames[j] || item["item"] != root+wantPaths[j] {
				t.Errorf("trail %d item %d does not match visible/canonical navigation: %v", i, j, raw)
			}
			c.NewBrowser().Get(wantPaths[j]).AssertOK()
		}
	}
}

func breadcrumbNodes(t *testing.T, body string) []map[string]any {
	t.Helper()
	var nodes []map[string]any
	for _, entity := range schemaNodes(t, body) {
		if entity["@type"] == "BreadcrumbList" {
			nodes = append(nodes, entity)
		}
	}
	return nodes
}
