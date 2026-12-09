package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"golang.org/x/net/html"
)

func TestOpenGraphURLMatchesEachPublicPageCanonical(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://gumchord.com"}))
	var batch []actions.SongInput
	for i := range 26 {
		s := song(fmt.Sprintf("social-song-%d", i))
		s.Title = fmt.Sprintf(`Original "Evening" & <Rain> %d`, i)
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ path, canonicalPath string }{
		{"/", "/"},
		{"/?utm_source=test", "/"},
		{"/chord", "/chord"},
		{"/tools/tuner?utm_source=test", "/tools/tuner"},
		{"/chord?utm_source=test", "/chord"},
		{"/chord?page=02&utm_source=test", "/chord?page=2"},
		{"/chord?q=Evening&utm_source=test", "/chord"},
		{"/chord/social-song-0", "/chord/social-song-0"},
		{"/chord/social-song-0?utm_source=test#reader", "/chord/social-song-0"},
		{"/artis", "/artis"},
		{"/artis/studio-latihan", "/artis/studio-latihan"},
		{"/artis/studio-latihan?utm_source=test", "/artis/studio-latihan"},
		{"/artis/studio-latihan?page=02&utm_source=test", "/artis/studio-latihan?page=2"},
	} {
		t.Run(test.path, func(t *testing.T) {
			res := c.Get(test.path).AssertOK()
			doc, err := html.Parse(strings.NewReader(res.Body))
			if err != nil {
				t.Fatal(err)
			}
			var canonical, ogURL []string
			var walk func(*html.Node)
			walk = func(node *html.Node) {
				if node.Type == html.ElementNode && (node.Data == "link" || node.Data == "meta") {
					attrs := map[string]string{}
					for _, a := range node.Attr {
						attrs[a.Key] = a.Val
					}
					if node.Data == "link" && attrs["rel"] == "canonical" {
						canonical = append(canonical, attrs["href"])
					}
					if node.Data == "meta" && attrs["property"] == "og:url" {
						ogURL = append(ogURL, attrs["content"])
					}
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
			}
			walk(doc)
			want := "https://gumchord.com" + test.canonicalPath
			if len(canonical) != 1 || canonical[0] != want {
				t.Errorf("canonical URLs = %q, want exactly [%q]", canonical, want)
			}
			if len(ogURL) != 1 || ogURL[0] != want {
				t.Errorf("Open Graph URLs = %q, want exactly [%q]", ogURL, want)
			}
		})
	}
}
