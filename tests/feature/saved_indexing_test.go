package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"testing"
)

func TestSavedUtilityIsCrawlableAndNoindex(t *testing.T) {
	c := tests.New(t)
	for _, agent := range []string{"Mozilla/5.0", "Googlebot/2.1 (+http://www.google.com/bot.html)"} {
		for _, path := range []string{"/tersimpan", "/tersimpan?utm_source=test"} {
			c.NewBrowser().WithHeader("User-Agent", agent).Get(path).AssertOK().
				AssertHeader("X-Robots-Tag", "noindex,follow").AssertHeaderMissing("Set-Cookie").
				AssertSeeHTML(`rel="canonical" href="http://localhost:8510/tersimpan"`).
				AssertSeeHTML(`<div id="saved-songs" class="song-grid"></div>`).
				AssertSee("Favorit disimpan di browser ini.")
		}
		c.NewBrowser().WithHeader("User-Agent", agent).Head("/tersimpan").AssertOK().
			AssertHeader("X-Robots-Tag", "noindex,follow")
	}
	c.Get("/robots.txt").AssertOK().
		AssertSee("User-agent: *\nAllow: /\nDisallow: /admin\nSitemap: http://localhost:8510/sitemap.xml\n").
		AssertDontSee("Disallow: /tersimpan")
}

func TestSavedNoindexPreservesPublicIndexabilityAndSitemap(t *testing.T) {
	c := tests.New(t)
	var batch []actions.SongInput
	for i := range 26 {
		s := song(fmt.Sprintf("saved-indexing-%d", i))
		s.Title = fmt.Sprintf("Original public test song %d", i)
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/chord", "/chord?page=2", "/chord/saved-indexing-0", "/artis", "/artis/studio-latihan", "/artis/studio-latihan?page=2", "/tools/transpose"} {
		c.NewBrowser().Get(path).AssertOK().AssertHeaderMissing("X-Robots-Tag").
			AssertDontSeeHTML(`name="robots" content="noindex`)
	}
	c.Get("/sitemap.xml").AssertOK().AssertDontSee("/tersimpan").
		AssertSee("http://localhost:8510/chord/saved-indexing-0").
		AssertSee("http://localhost:8510/artis/studio-latihan")
	// The server sends only the favourites shell, even when the catalogue has songs.
	c.Get("/tersimpan").AssertOK().AssertSeeHTML(`<div id="saved-songs" class="song-grid"></div>`).
		AssertDontSee("Original public test song")
}
