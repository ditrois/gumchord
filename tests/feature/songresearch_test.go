package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"strings"
	"testing"
)

func TestSongResearchNotesStayPrivateAndSeparateAfterPublishing(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := adminSongForm(artistID(t, c))
	const notes = "PRIVATE RESEARCH — version remains unverified.\n\nChordify — original fixture:\nhttps://chordify.net/chords/private-original-fixture\n\nChordU — cover fixture:\nhttps://chordu.com/private-cover-fixture?x=1&y=2\n\n<script id=\"research-injection\">alert(1)</script>\n\njavascript:alert(1)"
	const reference = "https://example.com/selected-chord-reference"
	f.Set("research_notes", notes)
	f.Set("chord_reference_url", reference)
	f.Set("playing_notes", "Public practice guidance.\n\n"+fullPracticeNotes)
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "research_notes": notes, "chord_reference_url": reference, "playing_notes": f.Get("playing_notes"), "chordpro": f.Get("chordpro"), "status": "draft"})
	c.ActingAs(&u).Get(path + "/edit").AssertOK().AssertSee("Catatan riset / sumber chord (privat)").
		AssertSeeHTML(`name="research_notes"`).AssertSeeHTML(`href="https://chordify.net/chords/private-original-fixture" target="_blank" rel="noopener noreferrer"`).
		AssertSeeHTML(`href="https://chordu.com/private-cover-fixture?x=1&amp;y=2" target="_blank" rel="noopener noreferrer"`).
		AssertSeeHTML("&lt;script").AssertDontSeeHTML(`<script id="research-injection">`).AssertDontSeeHTML(`href="javascript:`)

	f.Set("revision", fmt.Sprint(s.Revision))
	f.Set("status", "published")
	c.ActingAs(&u).Post(path, f).AssertValid()
	for _, publicPath := range []string{"/", "/chord", "/chord/new-studio-song", "/api/v1/songs", "/api/v1/songs/new-studio-song", "/sitemap.xml", "/robots.txt"} {
		c.NewBrowser().Get(publicPath).AssertOK().AssertDontSee("PRIVATE RESEARCH").AssertDontSee("private-original-fixture").AssertDontSee("private-cover-fixture").AssertDontSee("research_notes")
	}
	c.NewBrowser().Get("/chord/new-studio-song").AssertOK().AssertSee("Public practice guidance.")
	c.NewBrowser().Get(path + "/edit").AssertRedirect("/admin/login").AssertDontSee("PRIVATE RESEARCH")
	c.NewBrowser().PostJSON(path, map[string]any{"research_notes": "Unauthorized research overwrite"}).AssertUnauthorized()
	viewer := c.Create(factories.User)
	c.NewBrowser().ActingAs(&viewer).Get(path + "/edit").AssertForbidden().AssertDontSee("PRIVATE RESEARCH")
	c.NewBrowser().ActingAs(&viewer).PostJSON(path, map[string]any{"research_notes": "Forbidden research overwrite"}).AssertForbidden()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "research_notes": notes})

	f.Set("revision", "2")
	f.Set("research_notes", "Updated private research.")
	if _, err := db.Exec(c.Context(), "update song_content_dates set modified_at=? where song_id=?", "2026-01-01T00:00:00Z", s.ID); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "research_notes": "Updated private research.", "chord_reference_url": reference, "playing_notes": f.Get("playing_notes")})
	c.AssertDatabaseHas("song_content_dates", db.Values{"song_id": s.ID, "modified_at": "2026-01-01T00:00:00Z"})
	f.Set("research_notes", "Stale private overwrite")
	c.ActingAs(&u).Post(path, f).AssertInvalid("revision")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "research_notes": "Updated private research."})
}

func TestSongResearchLimitsPreserveTheSavedNotes(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	f := adminSongForm(artistID(t, c))
	var links []string
	for i := range 5 {
		links = append(links, fmt.Sprintf("Source %d:\nhttps://example.com/source-%d", i, i))
	}
	notes := strings.Join(links, "\n\n")
	f.Set("research_notes", notes)
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	f.Set("revision", fmt.Sprint(s.Revision))
	for _, invalid := range []string{notes + "\n\nSixth:\nhttps://example.com/six", strings.Repeat("x", 20001), "Source:\nhttps://example.com/" + strings.Repeat("x", 2048)} {
		f.Set("research_notes", invalid)
		c.ActingAs(&u).Post(path, f).AssertInvalid("research_notes")
		c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "research_notes": notes, "revision": s.Revision})
	}
	f.Set("research_notes", "")
	c.ActingAs(&u).Post(path, f).AssertValid()
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "research_notes": ""})
}

func TestReimportPreservesPrivateSongResearch(t *testing.T) {
	c := tests.New(t)
	s := song("research-import")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	const notes = "Private import research.\n\nSource:\nhttps://example.com/private-import-reference"
	if _, err := db.Exec(c.Context(), "update songs set research_notes=? where slug=?", notes, s.Slug); err != nil {
		t.Fatal(err)
	}
	s.Title = "Updated original title"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{s}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": s.Slug, "research_notes": notes, "title": s.Title})
}

func TestScheduledPublicationKeepsResearchNotesPrivate(t *testing.T) {
	c := publicationFixture(t, 1)
	const notes = "PRIVATE SCHEDULED RESEARCH\n\nSource:\nhttps://example.com/private-scheduled-reference"
	if _, err := db.Exec(c.Context(), "update songs set research_notes=?", notes); err != nil {
		t.Fatal(err)
	}
	plan := savedPublicationPlan(t, c)
	if len(plan.Slots) != 1 {
		t.Fatal("private research must not affect publication eligibility")
	}
	duePublications(t, c)
	slot := tickPublication(t, c)
	if slot == nil || slot.Status != "published" {
		t.Fatal("scheduled song with private research could not publish")
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": slot.Slug, "research_notes": notes, "status": "published"})
	c.NewBrowser().GetJSON("/api/v1/songs/" + slot.Slug).AssertOK().AssertDontSee("PRIVATE SCHEDULED RESEARCH").AssertDontSee("private-scheduled-reference").AssertDontSee("research_notes")
}

func TestContributorTaskShowsSafePrivateReferencesForEachEligibleSong(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 2)
	notes := "Original source:\nhttps://example.invalid/source?x=1&y=2\n\nUnverified cover.\n<script>alert(1)</script>\n\njavascript:alert(2)"
	if _, err := db.Exec(c.Context(), "update songs set research_notes=? where id=?", notes, ids[0]); err != nil {
		t.Fatal(err)
	}
	contributor := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	c.ActingAs(&contributor).Get("/tugas-buat-chord").AssertOK().AssertSee("Catatan referensi").AssertSee("Unverified cover.").AssertSeeHTML(`href="https://example.invalid/source?x=1&amp;y=2" target="_blank" rel="noopener noreferrer"`).AssertSeeHTML("&lt;script&gt;").AssertDontSeeHTML("<script>alert(1)</script>").AssertDontSeeHTML(`href="javascript:`)
	for _, path := range []string{"/", "/chord", "/api/v1/songs", "/sitemap.xml"} {
		c.NewBrowser().Get(path).AssertOK().AssertDontSee("Unverified cover.").AssertDontSee("example.invalid/source")
	}
	c.NewBrowser().Get("/tugas-buat-chord").AssertRedirect("/admin/login").AssertDontSee("Unverified cover.")
}
