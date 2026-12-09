package feature_test

import (
	"app/actions"
	"app/tests"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestSongCommentsUseNeutralContainerAndKeepAccessibleFrame(t *testing.T) {
	c := tests.New(t)
	s := song("comments-semantics")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	res := c.Get("/chord/" + s.Slug).AssertOK()
	doc, err := html.Parse(strings.NewReader(res.Body))
	if err != nil {
		t.Fatal(err)
	}
	attr := func(node *html.Node, key string) string {
		for _, a := range node.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	var containers, frames int
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && attr(node, "id") == "komentar" {
			containers++
			if node.Data != "div" || attr(node, "class") != "comments-section" {
				t.Errorf("comments wrapper must be a neutral div preserving its class, got <%s class=%q>", node.Data, attr(node, "class"))
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if child.Type != html.ElementNode || child.Data != "iframe" {
					continue
				}
				frames++
				for key, want := range map[string]string{
					"src": "/chord/" + s.Slug + "/komentar", "title": "Komentar lagu",
					"loading": "lazy", "class": "comments-frame",
				} {
					if got := attr(child, key); got != want {
						t.Errorf("comments iframe %s = %q, want %q", key, got, want)
					}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if containers != 1 || frames != 1 {
		t.Fatalf("want one comments anchor and its iframe, got %d containers and %d frames", containers, frames)
	}
	c.Get("/chord/"+s.Slug+"/komentar").AssertOK().
		AssertSeeHTML("<h2>Komentar</h2>").AssertHeader("Cache-Control", "no-store, private")
}
