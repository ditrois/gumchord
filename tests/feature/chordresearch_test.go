package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/models"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go.laravel.com/db"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

const completeResearchChart = "C   G\nAn original verse for this test.\nAm  F\nThe lantern keeps our doorway bright.\nG   C\nIts steady glow will guide us home."

func TestResearchChordStudioSurveyIsReadOnlyAndAdminOnly(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 3)
	path := "/admin/chord-research"
	if _, err := db.Exec(c.Context(), "update songs set research_notes=? where id=?", "https://example.com/private-original-source", ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set research_notes=? where id=?", "https://chordu.com/chords-fixture", ids[1]); err != nil {
		t.Fatal(err)
	}
	c.NewBrowser().Get(path).AssertRedirect("/admin/login").AssertHeaderContains("Cache-Control", "no-store")
	contributor := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	c.ActingAs(&contributor).Get(path).AssertForbidden().AssertDontSee("Kandidat tautan teks")
	c.ActingAs(&u).Get(path).AssertOK().AssertHeaderContains("Cache-Control", "private").AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertSeeHTML(`<dd id="research-text-candidates">1</dd>`).AssertSeeHTML(`<dd id="research-other-links">1</dd>`).AssertSeeHTML(`<dd id="research-no-reference">1</dd>`).
		AssertDontSee("private-original-source").AssertDontSee("Original queue 00")
	c.AssertDatabaseCount("raw_chords", 0)
	c.AssertDatabaseCount("raw_chord_reviews", 0)
	c.AssertDatabaseHas("songs", db.Values{"id": ids[0], "revision": 1, "status": "draft"})
}

func researchFixture(id int64, i int) actions.ResearchChord {
	return actions.ResearchChord{
		SongID: id, Revision: 1,
		SourceURL:       fmt.Sprintf("https://example.com/original-practice-%d", i),
		SourceTitle:     fmt.Sprintf("Original Test Artist - Original queue %02d", i),
		VersionEvidence: "Synthetic fixture documents the same recording.",
		Complete:        true, Chart: completeResearchChart,
	}
}

func TestResearchChordCommandsSurveyAndGateTheExactManifest(t *testing.T) {
	c, _, ids := rawQueueFixture(t, 3)
	ctx := c.Context()
	a := researchFixture(ids[0], 0)
	if _, err := db.Exec(ctx, "update songs set research_notes=? where id=?", a.SourceURL, a.SongID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "update songs set research_notes='https://chordu.com/chords-original' where id=?", ids[1]); err != nil {
		t.Fatal(err)
	}
	c.Command("chord-references:survey --bucket=text_candidate").AssertSuccessful().
		AssertOutputContains(`"no_reference":1`).AssertOutputContains(`"other_links":1`).AssertOutputContains(`"text_candidate":1`).
		AssertOutputContains(a.SourceURL).AssertOutputMissing("Original queue 02").AssertOutputMissing("https://chordu.com")
	b, err := json.Marshal([]actions.ResearchChord{a})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "fixture.json")
	if err := os.WriteFile(file, b, 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(b))
	c.Command(fmt.Sprintf("chord-references:stage %q", file)).AssertSuccessful().
		AssertOutputContains(digest).AssertOutputContains(`"applied":false`).AssertOutputMissing("lantern")
	c.Command(fmt.Sprintf("chord-references:stage --apply --sha256=wrong --permission-note=fixture %q", file)).AssertFailed()
	c.AssertDatabaseCount("raw_chords", 0)
	c.Command(fmt.Sprintf("chord-references:stage --apply --sha256=%s --permission-note=fixture %q", digest, file)).AssertSuccessful().
		AssertOutputContains(`"applied":true`).AssertOutputContains(`"saved":1`).AssertOutputMissing("lantern")
	c.AssertDatabaseCount("raw_chords", 1)
	c.AssertDatabaseHas("songs", db.Values{"id": a.SongID, "status": "draft"})
}

func TestResearchChordBatchDryRunThenPrivateAtomicSave(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 2)
	ctx := c.Context()
	a, b := researchFixture(ids[0], 0), researchFixture(ids[1], 1)
	b.Chart = "Dm G\nA second original test song.\nC G\nLeaves scatter beneath the window.\nAm F\nWe stop and listen to the wind."
	for _, e := range []actions.ResearchChord{a, b} {
		if _, err := db.Exec(ctx, "update songs set research_notes=? where id=?", e.SourceURL, e.SongID); err != nil {
			t.Fatal(err)
		}
	}
	entries := []actions.ResearchChord{a, b}
	preview, err := actions.StageResearchChords(ctx, entries, "", false)
	if err != nil || len(preview) != 2 || preview[0].Status != "ready_to_save_draft" || preview[1].Status != "ready_to_save_draft" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	c.AssertDatabaseCount("raw_chords", 0)
	if _, err := actions.StageResearchChords(ctx, entries, "", true); err == nil {
		t.Fatal("applied without owner permission scope")
	}
	entries[1].Revision = 2
	held, err := actions.StageResearchChords(ctx, entries, "Authorized synthetic test fixtures", true)
	if err != nil || held[1].Reason != "song_revision_changed" {
		t.Fatalf("stale revision: %+v %v", held, err)
	}
	c.AssertDatabaseCount("raw_chords", 0)
	entries[1].Revision = 1
	saved, err := actions.StageResearchChords(ctx, entries, "Authorized synthetic test fixtures", true)
	if err != nil || saved[0].Status != "saved" || saved[1].Status != "saved" || saved[0].RawID == 0 || saved[1].RawID == 0 {
		t.Fatalf("save: %+v %v", saved, err)
	}
	c.AssertDatabaseHas("raw_chords", db.Values{"song_id": a.SongID, "body": a.Chart, "origin": "manual", "source_url": a.SourceURL, "song_revision": 2})
	c.AssertDatabaseHas("songs", db.Values{"id": a.SongID, "status": "draft", "chordpro": "", "chord_reference_url": "", "revision": 2})
	c.AssertDatabaseCount("raw_chord_reviews", 0)
	c.AssertDatabaseCount("publication_slots", 0)
	second, err := actions.StageResearchChords(ctx, entries, "Authorized synthetic test fixtures", true)
	if err != nil || second[0].Status != "already_saved" || second[0].RawID != saved[0].RawID || second[1].RawID != saved[1].RawID {
		t.Fatalf("rerun: %+v %v", second, err)
	}
	c.AssertDatabaseCount("raw_chords", 2)
	c.ActingAs(&u).Get(fmt.Sprintf("/admin/chord-review/%d", a.SongID)).AssertOK().AssertSee("The lantern keeps our doorway bright.")
	c.NewBrowser().Get("/api/v1/songs").AssertOK().AssertDontSee("The lantern keeps our doorway bright.")
}

func TestResearchChordTriageHoldsInvalidRecordsWithoutWriting(t *testing.T) {
	checks := []struct {
		reason string
		change func(*actions.ResearchChord)
	}{
		{"completion_or_version_evidence_missing", func(e *actions.ResearchChord) { e.Complete = false }},
		{"completion_or_version_evidence_missing", func(e *actions.ResearchChord) { e.VersionEvidence = " " }},
		{"unsupported_or_automated_reference", func(e *actions.ResearchChord) { e.SourceURL = "https://chordify.net/chords/fixture" }},
		{"unsupported_or_automated_reference", func(e *actions.ResearchChord) { e.SourceURL = "https://example.com@127.0.0.1/fixture" }},
		{"source_title_or_artist_mismatch", func(e *actions.ResearchChord) { e.SourceTitle = "Wrong Artist - Original queue 00" }},
		{"exact_source_not_saved_in_research_notes", func(e *actions.ResearchChord) { e.SourceURL += "/other" }},
		{"incomplete_or_invalid_chart", func(e *actions.ResearchChord) { e.Chart += "\nPreview ends at bar 10" }},
		{"insufficient_lyrics_or_chords", func(e *actions.ResearchChord) { e.Chart = "Intro\nC G Am F\nReff\nC G Am F" }},
		{"insufficient_lyrics_or_chords", func(e *actions.ResearchChord) {
			e.Chart = "Original fixture verse only.\nThere are no chords here.\nThe next line also has no chords."
		}},
		{"song_revision_changed", func(e *actions.ResearchChord) { e.Revision++ }},
	}
	c, _, ids := rawQueueFixture(t, 1)
	ctx := c.Context()
	for _, tc := range checks {
		t.Run(tc.reason, func(t *testing.T) {
			e := researchFixture(ids[0], 0)
			if _, err := db.Exec(ctx, "update songs set research_notes=? where id=?", e.SourceURL, e.SongID); err != nil {
				t.Fatal(err)
			}
			tc.change(&e)
			out, err := actions.StageResearchChords(ctx, []actions.ResearchChord{e}, "Authorized test fixtures", true)
			if err != nil || len(out) != 1 || out[0].Reason != tc.reason {
				t.Fatalf("%+v %v", out, err)
			}
			c.AssertDatabaseCount("raw_chords", 0)
		})
	}
}

func TestResearchChordDuplicateGuardAcrossNewBatchAndSavedHistory(t *testing.T) {
	c, u, ids := rawQueueFixture(t, 2)
	ctx := c.Context()
	a, b := researchFixture(ids[0], 0), researchFixture(ids[1], 1)
	b.Chart = "[D]An original verse for this test.\n[G]The lantern keeps our doorway bright.\n[A]Its steady glow will guide us home."
	for _, e := range []actions.ResearchChord{a, b} {
		if _, err := db.Exec(ctx, "update songs set research_notes=? where id=?", e.SourceURL, e.SongID); err != nil {
			t.Fatal(err)
		}
	}
	out, err := actions.StageResearchChords(ctx, []actions.ResearchChord{a, b}, "Authorized test fixtures", true)
	if err != nil || out[0].Reason != "same_lyrics_used_on_another_song" || out[1].Reason != "same_lyrics_used_on_another_song" {
		t.Fatalf("in-batch duplicate: %+v %v", out, err)
	}
	c.AssertDatabaseCount("raw_chords", 0)
	c.ActingAs(&u).Post(fmt.Sprintf("/tugas-buat-chord/%d", a.SongID), url.Values{
		"revision": {"1"}, "raw_chords": {"Judul / artis: Original queue 00\nSumber referensi: https://example.com/manual\nSalinan mentah dari referensi.\n\n" + a.Chart},
	}).AssertValid().AssertRedirect("/tugas-buat-chord")
	out, err = actions.StageResearchChords(ctx, []actions.ResearchChord{b}, "Authorized test fixtures", true)
	if err != nil || out[0].Reason != "same_lyrics_used_on_another_song" {
		t.Fatalf("historical duplicate: %+v %v", out, err)
	}
	c.AssertDatabaseCount("raw_chords", 1)
}
