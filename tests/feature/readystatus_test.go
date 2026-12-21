package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/handlers/admin"
	"app/models"
	"app/support/charts"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"net/url"
	"strings"
	"testing"
)

func TestReadyMatchingTrendingMetadataCannotExposeThePrivateArrangement(t *testing.T) {
	c, u, s, f := readyFixture(t)
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), f).AssertValid()
	entries := chartSnapshot(0)
	entries[0].Title = f.Get("title")
	entries[0].Artist = "New Test Artist"
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	slug := charts.SongSlug(entries[0].Artist, entries[0].Title, entries[0].Track)
	c.NewBrowser().Get("/lagu/"+slug).AssertOK().AssertSee("Chord untuk lagu ini belum tersedia").AssertDontSee(f.Get("background")).AssertDontSee(f.Get("playing_notes")).AssertDontSeeHTML(`href="/chord/private-ready-song"`).AssertHeader("X-Robots-Tag", "noindex, follow")
	c.NewBrowser().Get("/").AssertOK().AssertSeeHTML(`href="/lagu/` + slug + `"`).AssertDontSeeHTML(`href="/chord/private-ready-song"`)
	c.NewBrowser().Get("/chord/private-ready-song").AssertNotFound()
	c.NewBrowser().Get("/sitemap.xml").AssertDontSee("private-ready-song")
	c.NewBrowser().GetJSON("/api/v1/songs/private-ready-song").AssertNotFound()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "ready"})
}

func readyFixture(t *testing.T) (*laraveltest.Client, models.User, admin.SongRow, url.Values) {
	t.Helper()
	c := tests.New(t, laraveltest.Env(map[string]string{"GOOGLE_CLIENT_ID": "ready-test-client", "GOOGLE_CLIENT_SECRET": "ready-test-secret"}))
	u := adminUser(c)
	c.ActingAs(&u).Post("/admin/backlog", backlogForm()).AssertValid()
	s, err := db.SelectOne[admin.SongRow](c.Context(), "select * from songs")
	if err != nil {
		t.Fatal(err)
	}
	f := adminSongForm(s.ArtistID)
	f.Set("title", "Private Ready Song")
	f.Set("slug", "private-ready-song")
	f.Set("status", "ready")
	f.Set("revision", fmt.Sprint(s.Revision))
	f.Set("youtube_url", s.YouTubeURL)
	f.Set("summary", "An original practice song with chord transitions and source notes.")
	f.Set("background", fullSongStory)
	f.Set("playing_notes", fullPracticeNotes)
	f.Set("credits", "Original test composition and editorial guidance by the test author.")
	f.Set("source_url", "https://example.invalid/original-song")
	return c, u, s, f
}

func TestReadyToPublishStaysPrivateAndVisibleInStudio(t *testing.T) {
	c, u, s, f := readyFixture(t)
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.ActingAs(&u).Post(path, f).AssertValid().AssertSessionHas("status", "Ready to Publish disimpan. Lagu tetap privat sampai jadwal aktif atau tindakan manual menerbitkannya.")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "ready", "revision": 2, "in_backlog": true})
	c.ActingAs(&u).Get(path + "/edit").AssertOK().AssertSee("Ready to Publish").AssertSee("Simpan Ready to Publish").AssertSee("tetap privat").AssertDontSeeHTML(`href="/chord/private-ready-song"`)
	for _, p := range []string{"/admin/songs?status=ready", "/admin/backlog", "/admin/backlog?stage=ready", "/admin/backlog?stage=active&sort=views"} {
		c.ActingAs(&u).Get(p).AssertOK().AssertSee("Private Ready Song").AssertSee("Ready to Publish")
	}
	for _, p := range []string{"/admin/songs?status=draft", "/admin/songs?status=published", "/admin/backlog?stage=pending", "/admin/backlog?stage=working", "/admin/backlog?stage=published"} {
		c.ActingAs(&u).Get(p).AssertOK().AssertDontSee("Private Ready Song")
	}
	for _, p := range []string{"/", "/chord", "/chord?q=Private", "/artis", "/sitemap.xml", "/api/v1/songs", "/api/v1/artists", "/api/v1/songs?q=Private"} {
		c.NewBrowser().Get(p).AssertOK().AssertDontSee("Private Ready Song").AssertDontSee("private-ready-song").AssertDontSee("New Test Artist")
	}
	for _, p := range []string{"/chord/private-ready-song", "/artis/new-test-artist", "/chord/private-ready-song/komentar", "/api/v1/songs/private-ready-song", "/api/v1/artists/new-test-artist", "/auth/google?song=private-ready-song"} {
		c.NewBrowser().Get(p).AssertNotFound()
	}
	c.NewBrowser().GetJSON("/api/v1/songs?status=ready").AssertStatus(400)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "ready"})
}

func TestReadyRequiresCompleteFieldsAndValidChord(t *testing.T) {
	for _, field := range []string{"language", "musical_key", "difficulty", "chordpro", "rights_note", "summary", "background", "playing_notes", "credits", "source_url"} {
		t.Run(field, func(t *testing.T) {
			c, u, s, f := readyFixture(t)
			f.Set(field, "")
			c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), f).AssertInvalid(field)
			c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "draft", "revision": 1})
		})
	}
	c, u, s, f := readyFixture(t)
	f.Set("chordpro", "{comment: Verse}\nOriginal words without a chord")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), f).AssertInvalid("chordpro")
}

func TestReadyTransitionsNeedExplicitSaveAndKeepRevisionChecks(t *testing.T) {
	c, u, s, f := readyFixture(t)
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.ActingAs(&u).Post(path, f).AssertValid()
	f.Set("summary", "A stale description must not replace the reviewed text.")
	c.ActingAs(&u).Post(path, f).AssertInvalid("revision")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "ready", "revision": 2})
	f.Set("revision", "2")
	f.Set("status", "draft")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "draft", "revision": 3})
	f.Set("revision", "3")
	f.Set("status", "ready")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.NewBrowser().Get("/chord/private-ready-song").AssertNotFound()
	f.Set("revision", "4")
	f.Set("status", "published")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.NewBrowser().Get("/chord/private-ready-song").AssertOK()
	f.Set("revision", "5")
	f.Set("status", "ready")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.NewBrowser().Get("/chord/private-ready-song").AssertNotFound()
	c.NewBrowser().Get("/sitemap.xml").AssertDontSee("private-ready-song")
}

func TestReadyStatusRequiresAdminAndSameSiteRequest(t *testing.T) {
	c, u, s, f := readyFixture(t)
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.NewBrowser().PostJSON(path, map[string]any{"status": "ready"}).AssertUnauthorized()
	visitor := c.Create(factories.User)
	c.ActingAs(&visitor).Post(path, f).AssertForbidden()
	c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post(path, f).AssertStatus(419)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "draft", "revision": 1})
}

func TestReadySourceCannotBeReplacedByAddingTheSameTitleToBacklog(t *testing.T) {
	c, u, s, f := readyFixture(t)
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), f).AssertValid()
	if _, err := db.Exec(c.Context(), "update songs set in_backlog=0 where id=?", s.ID); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Post("/admin/backlog", url.Values{
		"language": {f.Get("language")}, "title": {f.Get("title")}, "artist": {"New Test Artist"},
		"youtube_url": {"https://www.youtube.com/watch?v=ABCDEFGHIJK"},
	}).AssertValid()
	c.AssertDatabaseCount("songs", 1)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "ready", "revision": 2, "youtube_url": f.Get("youtube_url"), "source_url": f.Get("source_url")})
	c.NewBrowser().Get("/chord/private-ready-song").AssertNotFound()
}

func TestEditorialSectionMinimumsApplyToNewPublication(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := adminSongForm(artistID(t, c))
	f.Set("source_url", "https://example.invalid/original-song")
	minimums := []struct {
		field      string
		characters int
	}{
		{"summary", 50}, {"background", 400}, {"playing_notes", 600},
		{"credits", 20}, {"rights_note", 20},
	}
	for _, minimum := range minimums {
		f.Set(minimum.field, "  "+strings.Repeat("é", minimum.characters-3)+"\r\na  ")
	}
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	f.Set("revision", fmt.Sprint(s.Revision))
	for _, status := range []string{"ready", "published"} {
		f.Set("status", status)
		result := c.ActingAs(&u).Post(path, f)
		for _, minimum := range minimums {
			result.AssertInvalid(minimum.field)
		}
		c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "draft"})
	}
	for _, minimum := range minimums {
		f.Set(minimum.field, strings.TrimSpace(f.Get(minimum.field))+"b")
	}
	f.Set("status", "ready")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "ready"})
}

func TestExistingPublishedSongRemainsEditableBelowTheEditorialMinimum(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := adminSongForm(artistID(t, c))
	f.Set("status", "published")
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	if _, err := db.Exec(c.Context(), "update songs set background='',playing_notes='' where id=?", s.ID); err != nil {
		t.Fatal(err)
	}
	f.Set("revision", fmt.Sprint(s.Revision))
	f.Set("background", "")
	f.Set("playing_notes", "")
	f.Set("title", "Corrected legacy title")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), f).AssertValid()
	c.NewBrowser().Get("/chord/new-studio-song").AssertOK().AssertSee("Corrected legacy title")
}
