package feature_test

import (
	"app/actions"
	"app/handlers/catalogue"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"strings"
	"testing"
	"time"
)

func TestMobileAPIPublishedCatalogueAndReader(t *testing.T) {
	c := tests.New(t)
	s := song("our-api-song")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	c.GetJSON("/api/v1/songs").AssertOK().AssertHeaderMissing("Set-Cookie").AssertHeader("Cache-Control", "no-store").AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertJSONCount("data", 1).AssertJSONPath("meta.per_page", 24).AssertJSONPath("meta.total", 1).AssertJSONPath("data.0.url", "http://localhost:8510/chord/our-api-song").AssertJSONPath("data.0.artist.slug", "studio-latihan")
	result := c.GetJSON("/api/v1/songs/our-api-song").AssertOK().AssertJSONPath("data.slug", "our-api-song").JSON[struct {
		Data catalogue.APISongDetail `json:"data"`
	}]()
	if result.Data.Lines[0].Label != "Intro" || result.Data.Lines[1].Segments[1].Chord != "G/B" {
		t.Fatalf("Chord line contract: %+v", result.Data.Lines)
	}
	c.GetJSON("/api/v1/artists").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.song_count", 1)
	c.GetJSON("/api/v1/artists/studio-latihan").AssertOK().AssertJSONPath("data.slug", "studio-latihan").AssertJSONPath("data.name", "Studio Latihan").AssertJSONPath("data.song_count", 1)
}

func TestMobileAPINeverExposesDraftsOrPrivateColumns(t *testing.T) {
	c := tests.New(t)
	published, draft := song("public-song"), song("hidden-song")
	draft.Status, draft.Title, draft.Artist, draft.ArtistSlug = "draft", "Draft Secret", "Hidden Artist", "hidden-artist"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{published, draft}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update artists set source_notes=?,aliases=? where slug=?", "PRIVATE SOURCE NOTES", "artist alias", "studio-latihan"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/songs", "/api/v1/artists", "/api/v1/songs/public-song", "/api/v1/artists/studio-latihan"} {
		c.GetJSON(path).AssertOK().AssertDontSee("Draft Secret").AssertDontSee("hidden-song").AssertDontSee("PRIVATE SOURCE NOTES").AssertJSONMissingPath("data.source_notes").AssertJSONMissingPath("data.chordpro").AssertHeaderMissing("Set-Cookie")
	}
	for _, path := range []string{"/api/v1/songs/hidden-song", "/api/v1/artists/hidden-artist", "/api/v1/songs/missing", "/api/v1/artists/missing", "/api/v1/unknown"} {
		c.GetJSON(path).AssertNotFound().AssertHeaderContains("Content-Type", "application/json")
	}
	c.GetJSON("/api/v1/songs?q=Draft").AssertOK().AssertJSONCount("data", 0)
	c.GetJSON("/api/v1/artists?q=Hidden").AssertOK().AssertJSONCount("data", 0)
	c.GetJSON("/api/v1/artists?q=alias").AssertOK().AssertJSONCount("data", 1)
	published.Status = "draft"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{published}); err != nil {
		t.Fatal(err)
	}
	c.GetJSON("/api/v1/songs/public-song").AssertNotFound()
	c.GetJSON("/api/v1/artists/studio-latihan").AssertNotFound()
	c.GetJSON("/api/v1/songs").AssertOK().AssertJSONCount("data", 0).AssertJSONPath("meta.total", 0)
}

func TestMobileAPIValidatesFiltersAndUsesLiteralSearch(t *testing.T) {
	c := tests.New(t)
	c.Seed("demo")
	c.GetJSON("/api/v1/songs?q=ruang&genre=Pop&artist=ruang-senja").AssertOK().AssertJSONCount("data", 2).AssertJSONPath("data.0.title", "Nada Pertama")
	for _, q := range []string{"%25", "%5f", "%27%20OR%201%3D1--", "%5c"} {
		c.GetJSON("/api/v1/songs?q="+q).AssertOK().AssertJSONCount("data", 0)
		c.GetJSON("/api/v1/artists?q="+q).AssertOK().AssertJSONCount("data", 0)
	}
	for _, path := range []string{"/api/v1/songs?page=-1", "/api/v1/songs?page=10001", "/api/v1/songs?page=1.5", "/api/v1/songs?genre=nope", "/api/v1/songs?artist=a/b", "/api/v1/songs?status=draft", "/api/v1/songs?q=a&q=b", "/api/v1/artists?genre=Pop", "/api/v1/artists?page=nope", "/api/v1/songs?q=" + strings.Repeat("x", 121)} {
		c.GetJSON(path).AssertStatus(400).AssertHeaderContains("Content-Type", "application/json").AssertHeader("Cache-Control", "no-store")
	}
	c.PostJSON("/api/v1/songs", map[string]string{"title": "Unauthorized mutation"}).AssertStatus(405)
	c.AssertDatabaseMissing("songs", db.Values{"title": "Unauthorized mutation"})
}

func TestMobileAPIPaginationIsStableForSongsAndArtists(t *testing.T) {
	c := tests.New(t)
	batch := []actions.SongInput{}
	for i := range 27 {
		s := song(fmt.Sprintf("track-%02d", i))
		s.Title, s.Artist, s.ArtistSlug = fmt.Sprintf("Track %02d", i), fmt.Sprintf("Artist %02d", i), fmt.Sprintf("artist-%02d", i)
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	c.GetJSON("/api/v1/songs").AssertOK().AssertJSONCount("data", 24).AssertJSONPath("meta.has_more", true).AssertJSONPath("meta.last_page", 2).AssertJSONPath("data.0.slug", "track-26")
	c.GetJSON("/api/v1/songs?page=2").AssertOK().AssertJSONCount("data", 3).AssertJSONPath("data.0.slug", "track-02").AssertJSONPath("meta.has_more", false)
	c.GetJSON("/api/v1/songs?page=3").AssertOK().AssertJSONCount("data", 0)
	c.GetJSON("/api/v1/artists").AssertOK().AssertJSONCount("data", 24).AssertJSONPath("data.0.slug", "artist-00")
	c.GetJSON("/api/v1/artists?page=2").AssertOK().AssertJSONCount("data", 3).AssertJSONPath("data.0.slug", "artist-24").AssertJSONPath("meta.total", 27)
}

func TestMobileAPICORSIsReadOnlyWithoutCredentials(t *testing.T) {
	c := tests.New(t)
	c.WithHeader("Origin", "https://mobile.example").GetJSON("/api/v1/songs").AssertOK().AssertHeader("Access-Control-Allow-Origin", "*").AssertHeaderMissing("Access-Control-Allow-Credentials").AssertHeaderMissing("Set-Cookie")
	c.Get("/api/v1/songs").AssertOK().AssertHeaderContains("Content-Type", "application/json")
	c.Get("/api/v2/songs").AssertNotFound()
}

func TestCatalogueAPIUsesIndependentRateLimits(t *testing.T) {
	c := tests.New(t).TravelTo(time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC))
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{song("api-budget-song")}); err != nil {
		t.Fatal(err)
	}
	for range 24 {
		c.GetJSON("/api/v1/songs").AssertOK().AssertHeader("X-RateLimit-Limit", "24")
	}
	c.GetJSON("/api/v1/songs?q=%20").AssertStatus(429).AssertHeader("Cache-Control", "no-store").AssertHeader("Retry-After", "3")
	c.GetJSON("/api/v1/artists/studio-latihan?q=irrelevant").AssertStatus(429)
	for range 36 {
		c.GetJSON("/api/v1/songs?q=original").AssertOK().AssertHeader("X-RateLimit-Limit", "36")
	}
	c.GetJSON("/api/v1/artists?q=studio").AssertStatus(429).AssertHeader("Retry-After", "2")
	for range 60 {
		c.GetJSON("/api/v1/songs/api-budget-song?q=irrelevant").AssertOK().AssertHeader("X-RateLimit-Limit", "60")
	}
	c.GetJSON("/api/v1/songs/nonexistent").AssertStatus(429).AssertHeader("Retry-After", "1")
	c.Get("/chord/api-budget-song").AssertOK().AssertHeaderMissing("X-RateLimit-Limit")
	c.Get("/artis/studio-latihan").AssertOK().AssertHeaderMissing("X-RateLimit-Limit")
	c.Get("/sitemap.xml").AssertOK().AssertSee("api-budget-song").AssertHeaderMissing("X-RateLimit-Limit")
	c.Get("/robots.txt").AssertOK().AssertHeaderMissing("X-RateLimit-Limit")
}
