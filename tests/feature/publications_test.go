package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/services"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func publicationFixture(t testing.TB, count int, options ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	c := tests.New(t, options...)
	c.TravelTo(time.Date(2026, 12, 8, 0, 0, 0, 0, actions.PublicationZone))
	input := []actions.SongInput{}
	for i := 0; i < count; i++ {
		s := song(fmt.Sprintf("schedule-%d", i))
		s.Title, s.Status = fmt.Sprintf("Original scheduled song %d", i), "draft"
		input = append(input, s)
	}
	if len(input) > 0 {
		if err := actions.ImportSongs(c.Context(), input); err != nil {
			t.Fatal(err)
		}
		_, err := db.Exec(c.Context(), "update songs set status='ready',summary=?,background=?,playing_notes=?,credits=?,source_url=?,rights_note=?", fullSongSummary, fullSongStory, fullPracticeNotes, "Original test author.", "https://example.invalid/original-song", "Original test composition.")
		if err != nil {
			t.Fatal(err)
		}
		for i := range count {
			ref := ""
			if i%2 == 1 {
				ref = fmt.Sprintf("https://chordtela.com/original-%d.html", i)
			}
			if _, err := db.Exec(c.Context(), "update songs set youtube_url=?,chord_reference_url=? where slug=?", fmt.Sprintf("https://www.youtube.com/watch?v=Video%06d", i), ref, fmt.Sprintf("schedule-%d", i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	return c
}

func savedPublicationPlan(t *testing.T, c *laraveltest.Client) actions.PublicationPlan {
	t.Helper()
	plan, err := actions.PublicationPlanForToday(c.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.SetPublicationState(c.Context(), true); err != nil {
		t.Fatal(err)
	}
	return plan
}

func duePublications(t *testing.T, c *laraveltest.Client) {
	t.Helper()
	if _, err := db.Exec(c.Context(), "update publication_slots set scheduled_at=1"); err != nil {
		t.Fatal(err)
	}
}

func tickPublication(t *testing.T, c *laraveltest.Client) *actions.PublicationSlot {
	t.Helper()
	slot, err := actions.RunPublication(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	return slot
}

func TestPublicationDryRunAndPersistentRandomSchedule(t *testing.T) {
	c := publicationFixture(t, 60)
	plan, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil || len(plan.Slots) < 10 || len(plan.Slots) > 30 || plan.Day != "2026-12-08" {
		t.Fatalf("dry run: %d %s %v", len(plan.Slots), plan.Day, err)
	}
	c.AssertDatabaseCount("publication_slots", 0)
	c.AssertDatabaseCount("publication_days", 0)
	c.AssertDatabaseHas("publication_settings", db.Values{"enabled": false})
	plan = savedPublicationPlan(t, c)
	seen := map[int64]bool{}
	last := int64(0)
	for _, slot := range plan.Slots {
		if seen[slot.SongID] || (last > 0 && slot.ScheduledAt-last < 600) || time.Unix(slot.ScheduledAt, 0).In(actions.PublicationZone).Format(time.DateOnly) != plan.Day {
			t.Fatalf("invalid schedule: %+v", slot)
		}
		seen[slot.SongID], last = true, slot.ScheduledAt
	}
	stored, err := actions.PublicationPlanForToday(c.Context(), true)
	if err != nil || len(stored.Slots) != len(plan.Slots) || stored.Target != plan.Target {
		t.Fatal(err)
	}
	for i, slot := range stored.Slots {
		if slot.SongID != plan.Slots[i].SongID || slot.ScheduledAt != plan.Slots[i].ScheduledAt {
			t.Fatal("a second run reshuffled the saved schedule")
		}
	}
	c.AssertDatabaseCount("publication_days", 1)
	c.AssertDatabaseCount("publication_slots", len(plan.Slots))
	c.NewBrowser().Get("/sitemap.xml").AssertDontSee("schedule-")
}

func TestPublicationOneAtATimeGapPauseAndPublicVisibility(t *testing.T) {
	c := publicationFixture(t, 3)
	savedPublicationPlan(t, c)
	duePublications(t, c)
	first := tickPublication(t, c)
	if first == nil || first.Status != "published" {
		t.Fatal("first due song was not published")
	}
	c.NewBrowser().Get("/chord/" + first.Slug).AssertOK()
	c.NewBrowser().GetJSON("/api/v1/songs/"+first.Slug).AssertOK().AssertJSONPath("data.slug", first.Slug)
	c.NewBrowser().Get("/sitemap.xml").AssertSee(first.Slug)
	if tickPublication(t, c) != nil {
		t.Fatal("burst publication after a repeated run")
	}
	c.Travel(9 * time.Minute)
	if tickPublication(t, c) != nil {
		t.Fatal("minimum gap was not respected")
	}
	c.Travel(time.Minute)
	if err := actions.SetPublicationState(c.Context(), false); err != nil {
		t.Fatal(err)
	}
	if tickPublication(t, c) != nil {
		t.Fatal("published while paused")
	}
	if err := actions.SetPublicationState(c.Context(), true); err != nil {
		t.Fatal(err)
	}
	second := tickPublication(t, c)
	if second == nil || second.SongID == first.SongID {
		t.Fatal("resuming did not publish the next song once")
	}
	c.AssertDatabaseHas("songs", db.Values{"id": first.SongID, "revision": 2})
}

func TestPublicationRejectsChordOnlyIncompleteAndDuplicateEntries(t *testing.T) {
	c := publicationFixture(t, 5)
	for _, q := range []string{
		"update songs set chordpro='{comment: Intro}\n[C][G][Am]' where slug='schedule-0'",
		"update songs set credits='' where slug='schedule-1'",
		"update songs set title='Duplicate title' where slug in ('schedule-2','schedule-3')",
		"update songs set status='draft' where slug='schedule-4'",
	} {
		if _, err := db.Exec(c.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil || len(plan.Slots) != 0 || len(plan.Blocked) != 4 {
		t.Fatalf("ineligible entries were not excluded: %+v %v", plan, err)
	}
	c.AssertDatabaseCount("publication_slots", 0)
}

func TestPublicationRejectsEditsIncludingChangesWithoutRevisionBump(t *testing.T) {
	for _, edit := range []string{"chordpro='[C]A different original verse'", "status='draft'", "revision=revision+1"} {
		t.Run(edit, func(t *testing.T) {
			c := publicationFixture(t, 1)
			plan := savedPublicationPlan(t, c)
			duePublications(t, c)
			if _, err := db.Exec(c.Context(), "update songs set "+edit+" where id=?", plan.Slots[0].SongID); err != nil {
				t.Fatal(err)
			}
			if tickPublication(t, c) != nil {
				t.Fatal("a changed song was published")
			}
			c.AssertDatabaseHas("publication_slots", db.Values{"song_id": plan.Slots[0].SongID, "status": "skipped"})
			c.NewBrowser().Get("/chord/" + plan.Slots[0].Slug).AssertNotFound()
		})
	}
}

func TestPublicationDailyLimitAndMissedSlotsAcrossWITAMidnight(t *testing.T) {
	c := publicationFixture(t, 60)
	plan := savedPublicationPlan(t, c)
	duePublications(t, c)
	for i := 0; i < len(plan.Slots); i++ {
		if tickPublication(t, c) == nil {
			t.Fatalf("publication %d failed", i)
		}
		c.Travel(10 * time.Minute)
	}
	if tickPublication(t, c) != nil {
		t.Fatal("published above the daily limit")
	}
	unplanned, err := db.SelectOne[int64](c.Context(), "select id from songs where status='ready' limit 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "insert into publication_slots(day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at)values('2026-12-08',?,'extra','test','extra',1,'unused',1)", unplanned); err != nil {
		t.Fatal(err)
	}
	if tickPublication(t, c) != nil {
		t.Fatal("an extra due slot bypassed the daily cap")
	}
	count, _ := db.SelectOne[int](c.Context(), "select count(*)from songs where status='published'")
	if count != plan.Target {
		t.Fatal(count)
	}
	if len(plan.Slots) != plan.Target {
		t.Fatal("wrong planned count")
	}

	c2 := publicationFixture(t, 4)
	c2.TravelTo(time.Date(2026, 12, 8, 23, 0, 0, 0, actions.PublicationZone))
	savedPublicationPlan(t, c2)
	duePublications(t, c2)
	c2.Travel(59 * time.Minute)
	if tickPublication(t, c2) == nil {
		t.Fatal("expected one publication before midnight")
	}
	c2.Travel(4 * time.Minute)
	if tickPublication(t, c2) != nil {
		t.Fatal("cross-midnight gap was not respected")
	}
	expired, _ := db.SelectOne[int](c2.Context(), "select count(*)from publication_slots where status='expired'")
	if expired != 3 {
		t.Fatalf("old jobs were not expired: %d", expired)
	}
	c2.AssertDatabaseHas("publication_days", db.Values{"day": "2026-12-09"})
}

func TestPublicationAuditAndGapSurviveSongRemoval(t *testing.T) {
	c := publicationFixture(t, 3)
	savedPublicationPlan(t, c)
	duePublications(t, c)
	first := tickPublication(t, c)
	if _, err := db.Exec(c.Context(), "delete from songs where id=?", first.SongID); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("publication_slots", db.Values{"id": first.ID, "status": "published"})
	if tickPublication(t, c) != nil {
		t.Fatal("deleting the last published song bypassed the gap")
	}
	history, err := actions.PublicationHistory(c.Context())
	if err != nil || len(history) != 3 || history[0].Title == "" {
		t.Fatal("deleted-song history was lost", err)
	}
}

func TestPublicationConcurrentTicksNeverDoublePublish(t *testing.T) {
	c := publicationFixture(t, 5)
	savedPublicationPlan(t, c)
	duePublications(t, c)
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			_, err := actions.RunPublication(db.Concurrent(c.Context()))
			errors <- err
		})
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	n, _ := db.SelectOne[int](c.Context(), "select count(*)from songs where status='published'")
	if n != 1 {
		t.Fatalf("concurrent ticks published %d songs", n)
	}
}

func TestPublicationEmptyAndLateDayQueues(t *testing.T) {
	c := publicationFixture(t, 0)
	savedPublicationPlan(t, c)
	if tickPublication(t, c) != nil {
		t.Fatal("empty queue")
	}
	c2 := publicationFixture(t, 5)
	c2.TravelTo(time.Date(2026, 12, 8, 23, 57, 0, 0, actions.PublicationZone))
	plan, err := actions.PublicationPlanForToday(c2.Context(), true)
	if err != nil || len(plan.Slots) != 0 {
		t.Fatal("late start forced a burst", err)
	}
}

func TestPublicationControlsAreAdminOnlyAndSameSite(t *testing.T) {
	c := publicationFixture(t, 1)
	c.NewBrowser().Get("/admin/publications").AssertRedirect("/admin/login")
	c.NewBrowser().PostJSON("/admin/publications", map[string]any{"enabled": "1"}).AssertUnauthorized()
	visitor := c.Create(factories.User)
	c.ActingAs(&visitor).Get("/admin/publications").AssertForbidden()
	c.ActingAs(&visitor).Post("/admin/publications", url.Values{"enabled": {"1"}}).AssertForbidden()
	u := adminUser(c)
	c.ActingAs(&u).Get("/admin/publications").AssertOK().AssertSee("Jadwal terbit otomatis").AssertSee("Dijeda")
	c.ActingAs(&u).Post("/admin/publications", url.Values{"enabled": {"1"}}).AssertRedirect("/admin/publications")
	c.AssertDatabaseHas("publication_settings", db.Values{"enabled": true})
	c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post("/admin/publications", url.Values{"enabled": {"0"}}).AssertStatus(419)
	c.AssertDatabaseHas("publication_settings", db.Values{"enabled": true})
	c.NewBrowser().Get("/admin/publications").AssertHeaderContains("Cache-Control", "no-store")
}

func TestPublicationPublicVerificationGraceAndFailurePause(t *testing.T) {
	for _, success := range []bool{true, false} {
		t.Run(fmt.Sprint(success), func(t *testing.T) {
			c := publicationFixture(t, 1)
			savedPublicationPlan(t, c)
			duePublications(t, c)
			slot := tickPublication(t, c)
			calls := 0
			services.From(c.Context()).HTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				status, body := 200, "/chord/"+slot.Slug
				if r.URL.Path == "/sitemap.xml" {
					body += "</loc>"
				}
				if strings.HasPrefix(r.URL.Path, "/api/") {
					body = fmt.Sprintf(`{"data":{"slug":%q}}`, slot.Slug)
				}
				if !success {
					status, body = 503, "Unavailable"
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})}
			if err := actions.VerifyPublication(c.Context()); err != nil || calls != 0 {
				t.Fatal("verification ignored cache grace", err)
			}
			c.Travel(6 * time.Minute)
			for i := 0; i < 3; i++ {
				if err := actions.VerifyPublication(c.Context()); err != nil {
					t.Fatal(err)
				}
			}
			state, err := actions.PublicationState(c.Context())
			if err != nil || state.Enabled != success {
				t.Fatalf("unexpected state: %+v %v", state, err)
			}
			if success && calls != 4 {
				t.Fatalf("expected four checks once: %d", calls)
			}
			if !success && !strings.Contains(state.LastError, "paused") {
				t.Fatal("failed verification was not reported")
			}
			c.AssertDatabaseHas("songs", db.Values{"id": slot.SongID, "status": "published"})
		})
	}
}

func TestPublicationPlanBlocksShortExistingReadySong(t *testing.T) {
	c := publicationFixture(t, 2)
	if _, err := db.Exec(c.Context(), "update songs set background='Short story',playing_notes='Short notes' where slug='schedule-0'"); err != nil {
		t.Fatal(err)
	}
	plan, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) != 1 || !strings.Contains(plan.Blocked[0].Reason, "Cerita di balik lagu harus berisi minimal 400 karakter") {
		t.Fatalf("expected the short Ready song to be blocked, got %+v", plan.Blocked)
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": "schedule-0", "status": "ready"})
}
