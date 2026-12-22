package feature_test

import (
	"app/actions"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"strings"
	"testing"
)

func song(slug string) actions.SongInput {
	return actions.SongInput{Language: "Indonesia", Title: "Pulang Senja", Slug: slug, Artist: "Studio Latihan", ArtistSlug: "studio-latihan", Key: "C", Genre: "Pop", Difficulty: "Pemula", Status: "published", RightsNote: "Original test composition.", Chordpro: "{comment: Intro}\n[C]Langkah kecil [G/B]pulang\n[Am7]Sore yang [Fmaj7]tenang"}
}

func TestCatalogueAndChordReader(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.Get("/").AssertOK().AssertSee("Cari lagunya.").AssertDontSee("Mulai dari sini.").AssertDontSee("Kenalan lewat lagu.")
	c.Get("/chord/pulang-pelan-pelan").AssertOK().AssertSee("GumChord Sessions").AssertSeeHTML(`data-original="C"`).AssertSee("Autoscroll")
	c.Get("/artis").AssertOK().AssertSee("Ruang Senja")
	c.Get("/artis/ruang-senja").AssertOK().AssertSee("Nada Pertama").AssertDontSee("Kopi dan Cerita")
	for _, path := range []string{"/tools/transpose", "/tersimpan", "/tentang", "/robots.txt", "/up"} {
		c.Get(path).AssertOK()
	}
}
func TestSongStartAndMapUseExistingChartData(t *testing.T) {
	c := tests.New(t)
	labelled := song("song-map")
	labelled.Chordpro = "Opening without a chord\n{comment: Intro & <tag>}\n[C][G][Am][F][Dm]\n{start_of_chorus}\n[C]Original refrain\n{start_of_chorus}\n[F]Original reprise"
	unlabelled := song("no-song-map")
	unlabelled.Chordpro = "[C]An unlabelled original line"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{labelled, unlabelled}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set capo=4 where slug=?", labelled.Slug); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/song-map").AssertOK().AssertSee("Mulai bermain").
		AssertSeeHTML("<dt>Kunci bagan awal</dt><dd>C</dd>").
		AssertSeeHTML("<dt>Capo</dt><dd>Fret 4</dd>").
		AssertSeeHTML("<dt>Akor pembuka</dt><dd>C · G · Am · F</dd>").
		AssertSeeHTML(`href="#bagian-lagu-1">Intro &amp; &lt;tag&gt;</a>`).
		AssertSeeHTML(`href="#bagian-lagu-2">Reff</a>`).
		AssertSeeHTML(`href="#bagian-lagu-3">Reff (2)</a>`).
		AssertSeeHTML(`id="bagian-lagu-3" tabindex="-1">Reff</h2>`)
	c.Get("/chord/no-song-map").AssertOK().AssertSee("Mulai bermain").AssertDontSee("Peta lagu")
}

func TestSearchBySongAndArtist(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.Get("/chord?q=pulang").AssertOK().AssertSee("Pulang Pelan-Pelan").AssertDontSee("Kopi dan Cerita")
	c.Get("/chord?q=ruang").AssertOK().AssertSee("Nada Pertama").AssertSee("Sampai Pagi Datang")
	c.Get("/chord?q=not-a-song").AssertOK().AssertSee("Belum ketemu lagunya.")
	c.Get("/chord?q=%25").AssertOK().AssertSee("0 chord ditemukan")
	c.Get("/chord?q=%27%20OR%201%3D1--").AssertOK().AssertSee("0 chord ditemukan")
	c.Get("/chord?q=ruang").AssertOK().AssertHeader("X-Robots-Tag", "noindex,follow")
}
func TestDraftsAreNotPublicAnywhere(t *testing.T) {
	c := tests.New(t)
	published := song("published-song")
	draft := song("private-draft")
	draft.Status = "draft"
	draft.Title = "Private Draft Title"
	draft.Artist = "Hidden Artist"
	draft.ArtistSlug = "hidden-artist"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{published, draft}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/chord", "/artis", "/sitemap.xml"} {
		c.Get(path).AssertOK().AssertDontSee("private-draft").AssertDontSee("Private Draft Title").AssertDontSee("hidden-artist")
	}
	c.Get("/chord/private-draft").AssertNotFound()
	c.Get("/artis/hidden-artist").AssertNotFound()
	c.Get("/chord/missing").AssertNotFound()
	c.Get("/missing-route").AssertNotFound().AssertSee("Lagunya belum ada di sini.")
}
func TestUntrustedContentIsEscaped(t *testing.T) {
	c := tests.New(t)
	s := song("escaped-song")
	s.Title = `<script>alert(1)</script>`
	s.Chordpro = `[C]<img src=x onerror=alert(1)>`
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/escaped-song").AssertOK().AssertDontSeeHTML(`<script>alert(1)</script>`).AssertDontSeeHTML(`<img src=x onerror=alert(1)>`).AssertSeeHTML(`&lt;img src=x onerror=alert(1)&gt;`).AssertSeeHTML(`<title>Chord Studio Latihan — &lt;script&gt;alert(1)&lt;/script&gt; | Lirik Lagu dan Kunci Gitar Mudah | GumChord</title>`)
}

func TestSongMetadataUsesTheStoredLanguageAndKeepsEditorialSummary(t *testing.T) {
	c := tests.New(t)
	s := song("metadata-song")
	s.Title = "Untuk Perempuan Yang Sedang Di Pelukan"
	s.Artist = "Payung Teduh"
	s.ArtistSlug = "payung-teduh"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	title := "Chord Payung Teduh — Untuk Perempuan Yang Sedang Di Pelukan | Lirik Lagu dan Kunci Gitar Mudah | GumChord"
	for _, test := range []struct{ language, description string }{
		{"Indonesia", "Chord dan lirik lagu berbahasa Indonesia: Untuk Perempuan Yang Sedang Di Pelukan dari Payung Teduh. Ubah nada dan latihan gitar dengan autoscroll."},
		{"Bali", "Chord dan lirik lagu berbahasa Bali: Untuk Perempuan Yang Sedang Di Pelukan dari Payung Teduh. Ubah nada dan latihan gitar dengan autoscroll."},
		{"Inggris", "Chord dan lirik lagu berbahasa Inggris: Untuk Perempuan Yang Sedang Di Pelukan dari Payung Teduh. Ubah nada dan latihan gitar dengan autoscroll."},
		{"", "Chord dan lirik lagu: Untuk Perempuan Yang Sedang Di Pelukan dari Payung Teduh. Ubah nada dan latihan gitar dengan autoscroll."},
	} {
		if _, err := db.Exec(c.Context(), "update songs set language=?,summary=? where slug=?", test.language, "Original editorial summary remains visible.", s.Slug); err != nil {
			t.Fatal(err)
		}
		c.Get("/chord/" + s.Slug).AssertOK().AssertSeeHTML("<title>" + title + "</title>").AssertSeeHTML(`name="description" content="` + test.description + `"`).AssertSeeHTML(`property="og:title" content="` + title + `"`).AssertSeeHTML(`property="og:description" content="` + test.description + `"`).AssertSeeHTML(`<p class="song-summary">Original editorial summary remains visible.</p>`).AssertSeeHTML(`rel="canonical" href="http://localhost:8510/chord/metadata-song"`)
	}
}
func TestInvalidQueriesAreRejected(t *testing.T) {
	c := tests.New(t)
	for _, path := range []string{"/chord?page=-1", "/chord?page=hello", "/chord?page=10001", "/chord?q=" + strings.Repeat("a", 121)} {
		c.Get(path).AssertStatus(400)
	}
}
func TestSitemapContainsCanonicalPublishedURLs(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.Get("/sitemap.xml").AssertOK().AssertHeader("Content-Type", "application/xml; charset=utf-8").AssertSee("http://localhost:8510/chord/pulang-pelan-pelan").AssertSee("http://localhost:8510/artis/ruang-senja")
}
func TestImportIsIdempotentAndPublishesChanges(t *testing.T) {
	c := tests.New(t)
	s := song("our-song")
	for range 2 {
		if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
			t.Fatal(err)
		}
	}
	c.AssertDatabaseCount("songs", 1)
	c.AssertDatabaseCount("artists", 1)
	s.Title = "Updated Title"
	s.Status = "draft"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord/our-song").AssertNotFound()
	c.AssertDatabaseHas("songs", db.Values{"slug": "our-song", "title": "Updated Title", "status": "draft"})
}
func TestInvalidImportDoesNotWritePartialData(t *testing.T) {
	c := tests.New(t)
	valid := song("valid-song")
	invalid := song("invalid-song")
	invalid.RightsNote = ""
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{valid, invalid}); err == nil {
		t.Fatal("expected invalid rights note to fail")
	}
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
	invalid = valid
	invalid.Slug = "../escape"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{invalid}); err == nil {
		t.Fatal("expected invalid slug")
	}
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{valid, valid}); err == nil {
		t.Fatal("expected duplicate import slug")
	}
}
func TestArtistCollisionRollsBackEarlierChanges(t *testing.T) {
	c := tests.New(t)
	s := song("existing-song")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	first := song("new-song")
	second := song("other-song")
	second.Artist = "Wrong Artist"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{first, second}); err == nil {
		t.Fatal("expected artist collision")
	}
	c.AssertDatabaseCount("songs", 1)
	c.AssertDatabaseMissing("songs", db.Values{"slug": "new-song"})
}
func TestPaginationDoesNotDropPublishedSongs(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"GA_MEASUREMENT_ID": "G-TEST123456"}))
	batch := []actions.SongInput{}
	for i := range 26 {
		s := song("song-" + string(rune('a'+i)))
		s.Title = "Track " + string(rune('A'+i))
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	c.Get("/chord").AssertOK().AssertSee("Track Z").AssertDontSee("Track A").AssertSee("Berikutnya")
	c.Get("/chord?page=1").AssertOK().AssertSeeHTML(`rel="canonical" href="http://localhost:8510/chord"`).AssertHeaderMissing("X-Robots-Tag")
	c.Get("/chord?page=2").AssertOK().AssertSee("Track A").AssertDontSee("Track Z").AssertSee("Sebelumnya").AssertSeeHTML(`rel="canonical" href="http://localhost:8510/chord?page=2"`).AssertHeaderMissing("X-Robots-Tag").AssertSeeHTML(`href="/chord"`).AssertDontSeeHTML(`href="/chord?page=1"`).AssertSeeHTML(`name="gumchord-ga4" content="G-TEST123456"`)
	c.Get("/chord?page=02&utm_source=test").AssertOK().AssertSeeHTML(`rel="canonical" href="http://localhost:8510/chord?page=2"`)
	c.Get("/chord?q=Track&page=2").AssertOK().AssertHeader("X-Robots-Tag", "noindex,follow").AssertSeeHTML(`href="/chord?q=Track"`).AssertDontSeeHTML(`href="/chord?page=2"`)
	for _, path := range []string{"/chord?page=3", "/chord?page=9999", "/chord?q=missing&page=2"} {
		c.Get(path).AssertNotFound().AssertHeader("Cache-Control", "no-store, private").AssertDontSeeHTML(`rel="canonical"`).AssertDontSeeHTML(`name="gumchord-ga4"`)
	}
}

func TestArtistPaginationAndFiltersKeepTheirScope(t *testing.T) {
	c := tests.New(t)
	batch := []actions.SongInput{}
	for i := range 26 {
		s := song("artist-song-" + string(rune('a'+i)))
		s.Title = "Artist Track " + string(rune('A'+i))
		batch = append(batch, s)
	}
	other := song("other-artist")
	other.Artist = "Different Studio"
	other.ArtistSlug = "different-studio"
	other.Title = "Unrelated Track"
	batch = append(batch, other)
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	c.Get("/artis/studio-latihan").AssertOK().AssertSee("Artist Track Z").AssertDontSee("Artist Track A").AssertDontSee("Unrelated Track").AssertSeeHTML(`href="/artis/studio-latihan?page=2"`)
	c.Get("/artis/studio-latihan?page=2").AssertOK().AssertSee("Artist Track A").AssertDontSee("Artist Track Z").AssertDontSee("Unrelated Track").AssertSeeHTML(`rel="canonical" href="http://localhost:8510/artis/studio-latihan?page=2"`).AssertHeaderMissing("X-Robots-Tag").AssertSeeHTML(`href="/artis/studio-latihan"`).AssertDontSeeHTML(`href="/artis/studio-latihan?page=1"`)
	c.Get("/artis/studio-latihan?q=Artist&page=2").AssertOK().AssertHeader("X-Robots-Tag", "noindex,follow").AssertSeeHTML(`href="/artis/studio-latihan?q=Artist"`)
	c.Get("/artis/studio-latihan?page=3").AssertNotFound()
	c.Get("/artis/different-studio?page=2").AssertNotFound()
	c.Get("/artis/studio-latihan?language=Bali").AssertOK().AssertSee("Artist Track Z").AssertDontSee("Unrelated Track").AssertDontSeeHTML(`name="language"`).AssertSeeHTML(`href="/artis/studio-latihan?page=2"`)
	c.Get("/artis/studio-latihan?q=Unrelated").AssertOK().AssertSee("0 chord ditemukan")
}

func TestEmptyCatalogueKeepsOnlyTheFirstPage(t *testing.T) {
	c := tests.New(t)
	c.Get("/chord").AssertOK().AssertSee("0 chord ditemukan")
	c.Get("/chord?q=missing").AssertOK().AssertSee("0 chord ditemukan").AssertHeader("X-Robots-Tag", "noindex,follow")
	c.Get("/chord?page=2").AssertNotFound()
	c.Get("/chord?q=missing&page=2").AssertNotFound()
}

func TestSongListCardsLinkTheirWholeContentToTheChord(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.Get("/chord").AssertOK().AssertSeeHTML(`<a class="song-card" href="/chord/pulang-pelan-pelan"><span class="artist-name">GumChord Sessions</span>`).AssertDontSeeHTML(`href="/artis/gumchord-sessions"`)
	c.Get("/artis/ruang-senja").AssertOK().AssertSeeHTML(`<a class="song-card" href="/chord/nada-pertama">`).AssertDontSeeHTML(`<a class="artist-name"`)
	c.Get("/chord/pulang-pelan-pelan").AssertOK().AssertSeeHTML(`href="/artis/gumchord-sessions"`)
}
