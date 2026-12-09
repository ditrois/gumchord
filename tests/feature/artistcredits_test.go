package feature_test

import (
	"app/actions"
	"app/models"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"net/url"
	"testing"
)

func TestCollaborationHasOneSongAndSeparatePublicArtistProfiles(t *testing.T) {
	c := tests.New(t)
	s := song("shared-original")
	s.Collaborators = []actions.ArtistInput{{Name: "Guest Artist", Slug: "guest-artist"}}
	private := song("private-collaboration")
	private.Status = "draft"
	private.Artist = "Private Primary"
	private.ArtistSlug = "private-primary"
	private.Collaborators = []actions.ArtistInput{{Name: "Private Guest", Slug: "private-guest"}}
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s, private}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("songs", 2)
	for _, p := range []string{"/artis/studio-latihan", "/artis/guest-artist", "/chord?q=Guest%20Artist", "/chord?artist=guest-artist"} {
		c.Get(p).AssertOK().AssertSee("Pulang Senja").AssertDontSee("private-collaboration")
	}
	c.Get("/chord/shared-original").AssertOK().AssertSeeHTML(`href="/artis/studio-latihan"`).AssertSeeHTML(`href="/artis/guest-artist"`).AssertSee("Studio Latihan, Guest Artist")
	c.GetJSON("/api/v1/songs/shared-original").AssertOK().AssertJSONPath("data.artist.slug", "studio-latihan").AssertJSONPath("data.artists.1.slug", "guest-artist")
	c.GetJSON("/api/v1/artists/guest-artist").AssertOK().AssertJSONPath("data.song_count", 1)
	c.Get("/artis/private-guest").AssertNotFound()
	c.GetJSON("/api/v1/artists/private-guest").AssertNotFound()
	c.Get("/sitemap.xml").AssertSee("guest-artist").AssertDontSee("private-guest")
	for _, pair := range [][2]string{{"old-public", "studio-latihan"}, {"old-private", "private-primary"}} {
		_, err := db.Exec(c.Context(), "insert into artist_redirects(old_slug,artist_id) select ?,id from artists where slug=?", pair[0], pair[1])
		if err != nil {
			t.Fatal(err)
		}
	}
	c.Get("/artis/old-public").AssertRedirect("/artis/studio-latihan")
	c.Get("/artis/old-private").AssertNotFound()
}

func TestArtistCreditsEditorValidationConflictAndClearing(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	primary := artistID(t, c)
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {"Guest"}, "slug": {"guest"}}).AssertValid()
	guest, err := db.SelectOne[int64](c.Context(), "select id from artists where slug='guest'")
	if err != nil {
		t.Fatal(err)
	}
	f := adminSongForm(primary)
	f["collaborator_ids[]"] = []string{fmt.Sprint(guest)}
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	c.AssertDatabaseHas("song_collaborators", db.Values{"song_id": s.ID, "artist_id": guest, "position": 1})
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.ActingAs(&u).Get(path + "/edit").AssertOK().AssertSeeHTML(fmt.Sprintf(`value="%d" selected`, guest))
	f.Set("revision", fmt.Sprint(s.Revision))
	f["collaborator_ids[]"] = []string{fmt.Sprint(primary)}
	c.ActingAs(&u).Post(path, f).AssertInvalid("collaborator_ids")
	f["collaborator_ids[]"] = []string{fmt.Sprint(guest), fmt.Sprint(guest)}
	c.ActingAs(&u).Post(path, f).AssertInvalid()
	delete(f, "collaborator_ids[]")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseCount("song_collaborators", 0)
	f["collaborator_ids[]"] = []string{fmt.Sprint(guest)}
	c.ActingAs(&u).Post(path, f).AssertInvalid("revision")
	c.AssertDatabaseCount("song_collaborators", 0)
	for _, name := range []string{"Person, Other", "Person feat. Other"} {
		c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {name}, "slug": {"combined"}}).AssertInvalid("name")
	}
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {"Andra & The Backbone"}, "slug": {"band"}}).AssertValid()
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {"Official, Name"}, "slug": {"official-name"}, "single_identity": {"1"}}).AssertValid()
}

func TestCollaborationImportsAreAtomicAndRejectMergedProfiles(t *testing.T) {
	c := tests.New(t)
	s := song("atomic-shared")
	s.Collaborators = []actions.ArtistInput{{Name: "Guest", Slug: "guest"}, {Name: "Guest", Slug: "guest"}}
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err == nil {
		t.Fatal("duplicate credits accepted")
	}
	c.AssertDatabaseCount("artists", 0)
	c.AssertDatabaseCount("songs", 0)
	s.Collaborators = nil
	s.Artist = "First, Second"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err == nil {
		t.Fatal("merged profile accepted")
	}
	s.Artist = "Official, Name"
	s.ArtistSingleIdentity = true
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	credits, err := models.SongCredits(c.Context(), []int64{1})
	if err != nil || len(credits[1]) != 1 {
		t.Fatal(credits, err)
	}
}

func TestPublicationCreditsPreserveChartMetadataAndDetectChangedCollaboration(t *testing.T) {
	c := publicationFixture(t, 2)
	_, err := db.Exec(c.Context(), "insert into artists(name,slug,created_at,updated_at) values('Guest','guest','2026-01-01','2026-01-01')")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(c.Context(), "insert into song_collaborators(song_id,artist_id,position) select s.id,a.id,1 from songs s,artists a where s.slug='schedule-1' and a.slug='guest'")
	if err != nil {
		t.Fatal(err)
	}
	entries := chartSnapshot(100)
	entries[0].Artist = "Studio Latihan, Guest"
	entries[0].Title = "Original scheduled song 1"
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
	publicationViews(t, c, map[int]int{1: 1000, 0: 1})
	plan := savedPublicationPlan(t, c)
	if plan.Slots[0].Slug != "schedule-1" || plan.Slots[0].ChartRank != 1 {
		t.Fatal("collaboration lost chart metadata or views priority", plan)
	}
	_, err = db.Exec(c.Context(), "delete from song_collaborators")
	if err != nil {
		t.Fatal(err)
	}
	duePublications(t, c)
	tickPublication(t, c)
	c.AssertDatabaseHas("songs", db.Values{"slug": "schedule-1", "status": "ready"})
	c.AssertDatabaseHas("publication_slots", db.Values{"song_id": plan.Slots[0].SongID, "status": "skipped"})
}
