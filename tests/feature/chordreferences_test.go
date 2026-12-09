package feature_test

import (
	"app/actions"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"strings"
	"testing"
)

func TestChordReferenceIsSeparateEditableAndPrivate(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	a := artistID(t, c)
	f := adminSongForm(a)
	ref := "https://chordtela.web.id/chord/original-artist/original-fixture"
	f.Set("chord_reference_url", ref)
	f.Set("source_url", "https://example.com/official-release")
	f.Set("youtube_url", "https://www.youtube.com/watch?v=aqz-KE-bpKQ")
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "chord_reference_url": ref, "source_url": f.Get("source_url"), "youtube_url": f.Get("youtube_url"), "status": "draft", "chordpro": f.Get("chordpro")})
	c.ActingAs(&u).Get(path + "/edit").AssertOK().AssertSeeHTML(`name="chord_reference_url"`).AssertSeeHTML(`value="` + ref + `"`).AssertSeeHTML(`href="` + ref + `" target="_blank" rel="noopener noreferrer"`)
	if _, err := db.Exec(c.Context(), "update songs set in_backlog=1 where id=?", s.ID); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/backlog").AssertOK().AssertSeeHTML(`href="` + ref + `"`).AssertSee("Referensi chord")
	f.Set("revision", fmt.Sprint(s.Revision))
	f.Set("status", "published")
	c.ActingAs(&u).Post(path, f).AssertValid()
	for _, p := range []string{"/chord/new-studio-song", "/api/v1/songs/new-studio-song", "/sitemap.xml"} {
		c.NewBrowser().Get(p).AssertOK().AssertDontSee(ref).AssertDontSee("chord_reference_url")
	}
	// Reimports preserve the private reference because they do not edit it.
	imported := song("new-studio-song")
	imported.Artist = "GumChord Sessions"
	imported.ArtistSlug = "gumchord-sessions"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{imported}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "chord_reference_url": ref})
	f.Set("revision", "3")
	f.Set("chord_reference_url", "")
	f.Set("status", "draft")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "chord_reference_url": ""})
}

func TestChordReferenceValidationKeepsTheLastSavedValueAndRevision(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	a := artistID(t, c)
	f := adminSongForm(a)
	ref := "https://www.chordindonesia.com/original-fixture.html"
	f.Set("chord_reference_url", ref)
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	f.Set("revision", fmt.Sprint(s.Revision))
	for _, bad := range []string{"http://example.com/chord", "javascript:alert(1)", "https://example.com/" + strings.Repeat("a", 2048), "not a URL"} {
		f.Set("chord_reference_url", bad)
		c.ActingAs(&u).Post(path, f).AssertInvalid("chord_reference_url")
		c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "chord_reference_url": ref, "revision": s.Revision})
	}
	f.Set("chord_reference_url", "https://www.chordtela.com/original-fixture.html")
	c.ActingAs(&u).Post(path, f).AssertValid()
	f.Set("chord_reference_url", ref)
	c.ActingAs(&u).Post(path, f).AssertInvalid("revision")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "chord_reference_url": "https://www.chordtela.com/original-fixture.html"})
}

func TestBacklogCanStoreOneChordReferenceWithoutChordContent(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := backlogForm()
	ref := "https://www.chordtela.com/original-fixture.html"
	f.Set("chord_reference_url", ref)
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"title": f.Get("title"), "chord_reference_url": ref, "status": "draft", "chordpro": "", "youtube_url": "https://www.youtube.com/watch?v=AbC_dE-f123"})
	c.ActingAs(&u).Get("/admin/backlog?stage=pending&sort=views").AssertOK().AssertSeeHTML(`href="` + ref + `"`)
	f.Set("chord_reference_url", "https://example.com/new-link")
	c.ActingAs(&u).Post("/admin/backlog", f).AssertValid()
	c.AssertDatabaseCount("songs", 1)
	c.AssertDatabaseHas("songs", db.Values{"chord_reference_url": ref})
}

func TestPrivateChordReferenceDoesNotBlockScheduledSong(t *testing.T) {
	c := publicationFixture(t, 1)
	ref := "https://www.chordindonesia.com/original-fixture.html"
	if _, err := db.Exec(c.Context(), "update songs set chord_reference_url=?", ref); err != nil {
		t.Fatal(err)
	}
	plan := savedPublicationPlan(t, c)
	if len(plan.Slots) != 1 {
		t.Fatal("private reference blocked eligibility")
	}
	duePublications(t, c)
	slot := tickPublication(t, c)
	if slot == nil || slot.Status != "published" {
		t.Fatal("scheduled song with reference could not publish")
	}
	c.NewBrowser().GetJSON("/api/v1/songs/" + slot.Slug).AssertOK().AssertDontSee(ref).AssertDontSee("chord_reference_url")
}
