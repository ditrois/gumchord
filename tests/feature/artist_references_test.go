package feature_test

import (
	"app/actions"
	"app/tests"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/db"
	"golang.org/x/net/html"
)

func TestArtistReferencesRenderDescriptiveSafeLinksWithoutChangingNotes(t *testing.T) {
	c := tests.New(t)
	s := song("artist-references")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	const notes = "Studio \"Session\" — recording & version:\nhttps://example.com/recording?x=1&y=2#credits\n\nKanal: https://www.youtube.com/@studio\n\nContext stays unknown."
	if _, err := db.Exec(c.Context(), "update artists set source_notes=? where slug=?", notes, s.ArtistSlug); err != nil {
		t.Fatal(err)
	}
	res := c.Get("/artis/" + s.ArtistSlug).AssertOK().AssertHeaderMissing("X-Robots-Tag").
		AssertSee("Context stays unknown.").AssertSeeHTML(`rel="canonical" href="http://localhost:8510/artis/studio-latihan"`)
	want := []referenceLink{{"https://example.com/recording?x=1&y=2#credits", `Studio "Session" — recording & version`}, {"https://www.youtube.com/@studio", "Kanal"}}
	if got := artistReferenceLinks(t, res.Body); !reflect.DeepEqual(got, want) {
		t.Errorf("reference links = %#v, want %#v", got, want)
	}
	c.AssertDatabaseHas("artists", db.Values{"slug": s.ArtistSlug, "source_notes": notes})
	c.Get("/artis/"+s.ArtistSlug+"?q=missing").AssertOK().AssertHeader("X-Robots-Tag", "noindex,follow")
	c.Get("/chord/" + s.Slug).AssertOK().AssertDontSeeHTML(`id="referensi-artis"`)
}

func TestArtistReferencesEscapeHTMLAndKeepUnsafeSchemesUnlinked(t *testing.T) {
	c := tests.New(t)
	s := song("unsafe-artist-references")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	const notes = "<script id=\"source-injection\">alert(1)</script>\n\njavascript:alert(1)\n\ndata:text/html,<img src=x onerror=alert(1)>\n\n//evil.test/path\n\njavascript:https://evil.test/path\n\n<a href=\"https://evil.test\" onclick=\"alert(1)\">Fake link</a>\n\nRecording <claims> & \"version\":\nhttps://example.com/safe?a=1&b=2"
	if _, err := db.Exec(c.Context(), "update artists set source_notes=? where slug=?", notes, s.ArtistSlug); err != nil {
		t.Fatal(err)
	}
	res := c.Get("/artis/" + s.ArtistSlug).AssertOK().AssertSeeHTML("&lt;script").AssertSeeHTML("&lt;claims&gt;").
		AssertDontSeeHTML(`<script id="source-injection">`).AssertDontSeeHTML(`<img src=x onerror=alert(1)>`).AssertDontSeeHTML(`<a href="https://evil.test"`)
	want := []referenceLink{{"https://example.com/safe?a=1&b=2", `Recording <claims> & "version"`}}
	if got := artistReferenceLinks(t, res.Body); !reflect.DeepEqual(got, want) {
		t.Errorf("only the safe destination may become a link: %#v", got)
	}
}

func TestArtistReferencesStayPrivateForDraftAndReadyArtists(t *testing.T) {
	c := tests.New(t)
	for _, status := range []string{"draft", "ready"} {
		s := song("references-" + status)
		s.Artist, s.ArtistSlug, s.Status = "Private "+status, "private-"+status, "draft"
		if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(c.Context(), "update songs set status=? where slug=?", status, s.Slug); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(c.Context(), "update artists set source_notes=? where slug=?", "Private source:\nhttps://example.com/"+status, s.ArtistSlug); err != nil {
			t.Fatal(err)
		}
		c.Get("/artis/" + s.ArtistSlug).AssertNotFound().AssertDontSee("Private source").AssertDontSee("https://example.com/" + status)
	}
}

type referenceLink struct{ URL, Label string }

func TestArtistOfficialLinksDistinguishChannelsAndLinkHubs(t *testing.T) {
	c := tests.New(t)
	s := song("official-link-type")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ url, label string }{
		{"https://www.youtube.com/@studio", "Kanal resmi"},
		{"https://youtube.com/channel/studio", "Kanal resmi"},
		{"https://linktr.ee/studio", "Kumpulan tautan"},
		{"https://example.com/artist", "Tautan resmi"},
		{"https://youtube.com.evil.test/@studio", "Tautan resmi"},
		{"https://youtube.com/watch?v=recording", "Tautan resmi"},
	} {
		if _, err := db.Exec(c.Context(), "update artists set official_url=? where slug=?", test.url, s.ArtistSlug); err != nil {
			t.Fatal(err)
		}
		c.Get("/artis/" + s.ArtistSlug).AssertOK().AssertSeeHTML(`href="` + test.url + `" target="_blank" rel="noopener noreferrer">` + test.label + ` Studio Latihan ↗</a>`).
			AssertDontSee("Website resmi Studio Latihan")
	}
}

func artistReferenceLinks(t *testing.T, body string) []referenceLink {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var links []referenceLink
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "section" {
			continue
		}
		for _, attr := range node.Attr {
			if attr.Key != "id" || attr.Val != "referensi-artis" {
				continue
			}
			for child := range node.Descendants() {
				if child.Type != html.ElementNode || child.Data != "a" {
					continue
				}
				var link referenceLink
				for _, a := range child.Attr {
					if a.Key == "href" {
						link.URL = a.Val
					}
					if a.Key == "tabindex" || a.Key == "onclick" {
						t.Errorf("references must use ordinary keyboard-accessible anchors: %v", child.Attr)
					}
				}
				for text := range child.Descendants() {
					if text.Type == html.TextNode {
						link.Label += text.Data
					}
				}
				if link.URL == "" || strings.TrimSpace(link.Label) == "" {
					t.Error("each reference needs a real destination and readable label")
				}
				links = append(links, link)
			}
		}
	}
	return links
}
