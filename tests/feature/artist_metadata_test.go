package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"html"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestArtistFallbackMatchesApprovedDescriptionsAndExcludesPrivateSongs(t *testing.T) {
	c := tests.New(t)
	al := song("al-amnesia")
	al.Title, al.Artist, al.ArtistSlug = "Amnesia", "Al-Ghazali", "al-ghazali"
	batch := []actions.SongInput{al}
	for i, title := range []string{"Iqro'", "Dunia Yang Nanti", "Bersenja Gurau", "Menari-nari", "Lesung Pipi", "Private draft title", "Private ready title"} {
		s := song(fmt.Sprintf("raim-%d", i))
		s.Title, s.Artist, s.ArtistSlug = title, "Raim Laode", "raim-laode"
		if i >= 5 {
			s.Status = "draft"
		}
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set status='ready' where slug='raim-6'"); err != nil {
		t.Fatal(err)
	}
	assertArtistMetadata(t, c, "/artis/al-ghazali", "Chord gitar Al-Ghazali: Amnesia. Lihat lirik, ubah nada, dan latihan dengan autoscroll di GumChord.")
	assertArtistMetadata(t, c, "/artis/raim-laode", "Chord gitar Raim Laode: Lesung Pipi, Menari-nari, dan Bersenja Gurau. Lihat lirik dan ubah nada di GumChord.")
	c.Get("/artis/raim-laode").AssertDontSee("Private draft title").AssertDontSee("Private ready title").
		AssertSeeHTML(`<p class="page-intro">Kumpulan chord untuk menemani latihanmu.</p>`)
	c.AssertDatabaseHas("artists", db.Values{"slug": "raim-laode", "summary": ""})
	assertArtistMetadata(t, c, "/chord", "Jelajahi chord dan cari lagu berdasarkan judul atau nama artis.")
}

func TestArtistFallbackTracksPaginationAndEmptySearchResults(t *testing.T) {
	c := tests.New(t)
	var batch []actions.SongInput
	for i := range 26 {
		s := song(fmt.Sprintf("artist-metadata-%d", i))
		s.Title = fmt.Sprintf("Original track %d", i)
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	assertArtistMetadata(t, c, "/artis/studio-latihan?page=2", "Chord gitar Studio Latihan: Original track 1 dan Original track 0. Lihat lirik dan ubah nada di GumChord.")
	assertArtistMetadata(t, c, "/artis/studio-latihan?q=missing-song", "Chord gitar Studio Latihan. Lihat lirik dan ubah nada di GumChord.")
	c.Get("/artis/studio-latihan?page=2").AssertHeaderMissing("X-Robots-Tag").AssertSeeHTML(`rel="canonical" href="http://localhost:8510/artis/studio-latihan?page=2"`)
	c.Get("/artis/studio-latihan?q=missing-song").AssertHeader("X-Robots-Tag", "noindex,follow")
}

func TestArtistFallbackEscapesNamesAndTitlesAndUsesCanonicalCollaborator(t *testing.T) {
	c := tests.New(t)
	s := song("escaped-artist-metadata")
	s.Artist = `Ruang "Senja" & <Musik>`
	s.Title = `Langit "Biru" & <img src=x onerror=alert(1)>`
	s.Collaborators = []actions.ArtistInput{{Name: "Guest Artist", Slug: "guest-artist"}}
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	for _, artist := range []struct{ slug, name string }{{s.ArtistSlug, s.Artist}, {"guest-artist", "Guest Artist"}} {
		want := "Chord gitar " + artist.name + ": " + s.Title + ". Lihat lirik, ubah nada, dan latihan dengan autoscroll di GumChord."
		assertArtistMetadata(t, c, "/artis/"+artist.slug, want)
		c.Get("/artis/" + artist.slug).AssertDontSeeHTML(`<img src=x onerror=alert(1)>`)
	}
}

func TestArtistCuratedSummaryIsPreservedInMetadataAndVisibleIntro(t *testing.T) {
	c := tests.New(t)
	s := song("curated-artist-metadata")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	summary := `Panduan latihan "senja" & sumber <b>tercatat</b>.`
	if _, err := db.Exec(c.Context(), "update artists set summary=? where slug=?", summary, s.ArtistSlug); err != nil {
		t.Fatal(err)
	}
	assertArtistMetadata(t, c, "/artis/"+s.ArtistSlug, summary)
	c.Get("/artis/" + s.ArtistSlug).AssertSeeHTML(`<p class="page-intro">` + html.EscapeString(summary) + `</p>`)
	c.AssertDatabaseHas("artists", db.Values{"slug": s.ArtistSlug, "summary": summary})
}

func assertArtistMetadata(t *testing.T, c *laraveltest.Client, path, want string) {
	t.Helper()
	escaped := html.EscapeString(want)
	c.NewBrowser().Get(path).AssertOK().AssertHeaderMissing("Set-Cookie").
		AssertSeeHTML(`name="description" content="` + escaped + `"`).
		AssertSeeHTML(`property="og:description" content="` + escaped + `"`).
		AssertSeeHTML(`name="twitter:description" content="` + escaped + `"`)
}
