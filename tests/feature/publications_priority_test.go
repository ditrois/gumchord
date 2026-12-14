package feature_test

import (
	"app/actions"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"testing"
	"time"
)

func publicationChart(t *testing.T, c *laraveltest.Client, songs []int) {
	t.Helper()
	entries := chartSnapshot(100)
	for rank, song := range songs {
		entries[rank].Artist = " studio LATIHAN "
		entries[rank].Title = fmt.Sprintf(" original scheduled SONG %d ", song)
	}
	if err := actions.ReplaceChart(c.Context(), entries); err != nil {
		t.Fatal(err)
	}
}

func publicationViews(t *testing.T, c *laraveltest.Client, values map[int]int) {
	t.Helper()
	for i, views := range values {
		if _, err := db.Exec(c.Context(), `insert into youtube_snapshots(song_id,youtube_url,views,views_display,approximate,captured_on) select id,youtube_url,?,?,0,? from songs where slug=?`, views, fmt.Sprint(views), c.Now().In(actions.PublicationZone).Format(time.DateOnly), fmt.Sprintf("schedule-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublicationRandomQuotaBalancedPoolsAndHighestViewsFirst(t *testing.T) {
	c := publicationFixture(t, 60)
	values := map[int]int{}
	for i := range 60 {
		values[i] = 1000 - i
	}
	publicationViews(t, c, values)
	publicationChart(t, c, []int{59, 58})
	plan := savedPublicationPlan(t, c)
	if plan.Target < 10 || plan.Target > 30 || len(plan.Slots) != plan.Target {
		t.Fatalf("invalid quota: %+v", plan)
	}
	counts := map[string]int{}
	last := map[string]int{"manual": -1, "reference": -1}
	for _, slot := range plan.Slots {
		counts[slot.Pool]++
		index := -1
		fmt.Sscanf(slot.Slug, "schedule-%d", &index)
		if index < last[slot.Pool] {
			t.Fatal("higher-view candidate was not first")
		}
		last[slot.Pool] = index
	}
	diff := counts["manual"] - counts["reference"]
	if diff > 1 || diff < -1 {
		t.Fatal("pools are not balanced", counts)
	}
	if plan.Slots[0].Slug != "schedule-0" {
		t.Fatal("Spotify displaced higher views")
	}
	u := adminUser(c)
	c.ActingAs(&u).Get("/admin/publications").AssertOK().AssertSee("10–30").AssertSee("Views YouTube")
}

func TestPublicationViewsKeepEligibilityAndSnapshotRefreshDoesNotInvalidateContent(t *testing.T) {
	c := publicationFixture(t, 60)
	publicationViews(t, c, map[int]int{0: 10000, 1: 9999, 2: 9998, 3: 9997})
	for _, q := range []string{"update songs set chordpro='[C][G]' where slug='schedule-0'", "update songs set status='draft' where slug='schedule-1'"} {
		if _, err := db.Exec(c.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	plan := savedPublicationPlan(t, c)
	if plan.Slots[0].Slug != "schedule-2" {
		t.Fatal("ineligible song displaced eligible views leader")
	}
	publicationViews(t, c, map[int]int{2: 20000})
	duePublications(t, c)
	if slot := tickPublication(t, c); slot == nil || slot.SongID != plan.Slots[0].SongID {
		t.Fatal("views-only update invalidated content hash")
	}
}

func TestPublicationReprioritizesPendingSongsWithoutChangingTimesPoolsOrHistory(t *testing.T) {
	c := publicationFixture(t, 60)
	old := savedPublicationPlan(t, c)
	c.TravelTo(time.Unix(old.Slots[0].ScheduledAt, 0))
	published := tickPublication(t, c)
	if published == nil {
		t.Fatal("no publication")
	}
	c.Travel(time.Minute)
	values := map[int]int{}
	for i := range 60 {
		values[i] = i + 100
	}
	publicationViews(t, c, values)
	preview, err := actions.PrioritizePublicationPlan(c.Context(), false)
	if err != nil || len(preview.Slots) != len(old.Slots) {
		t.Fatal(err)
	}
	unchanged, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range unchanged.Slots {
		if s.SongID != old.Slots[i].SongID {
			t.Fatal("preview wrote")
		}
	}
	applied, err := actions.PrioritizePublicationPlan(c.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	last := map[string]int{"manual": 1000, "reference": 1000}
	for i, s := range applied.Slots {
		if s.ID != old.Slots[i].ID || s.ScheduledAt != old.Slots[i].ScheduledAt || s.Pool != old.Slots[i].Pool || seen[s.SongID] {
			t.Fatal("slot identity, time, pool or duplicate guard changed")
		}
		seen[s.SongID] = true
		if s.Status == "published" {
			if s.SongID != published.SongID || s.PublishedAt != published.PublishedAt {
				t.Fatal("published history changed")
			}
		} else {
			index := 0
			fmt.Sscanf(s.Slug, "schedule-%d", &index)
			if index > last[s.Pool] || s.SongID != preview.Slots[i].SongID {
				t.Fatal("views were not prioritized within pool")
			}
			last[s.Pool] = index
		}
	}
	again, err := actions.PrioritizePublicationPlan(c.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range again.Slots {
		if s.SongID != applied.Slots[i].SongID {
			t.Fatal("not repeatable")
		}
	}
	c.AssertDatabaseCount("publication_slots", len(old.Slots))
	if tickPublication(t, c) != nil {
		t.Fatal("gap bypassed")
	}
}

func TestPublicationPriorityPreservesEditedDeletedSkippedAndOverdueSlots(t *testing.T) {
	c := publicationFixture(t, 8)
	plan := savedPublicationPlan(t, c)
	for _, q := range []struct {
		sql string
		id  int64
	}{
		{"update songs set summary='Edited original summary' where id=?", plan.Slots[0].SongID},
		{"update publication_slots set status='skipped',reason='Already reviewed' where song_id=?", plan.Slots[1].SongID},
		{"delete from songs where id=?", plan.Slots[2].SongID},
		{"update publication_slots set scheduled_at=1 where song_id=?", plan.Slots[3].SongID},
	} {
		if _, err := db.Exec(c.Context(), q.sql, q.id); err != nil {
			t.Fatal(err)
		}
	}
	before, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	publicationViews(t, c, map[int]int{7: 9999, 6: 9998})
	after, err := actions.PrioritizePublicationPlan(c.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		a, b := before.Slots[i], after.Slots[i]
		if a.ID != b.ID || a.SongID != b.SongID || a.ContentHash != b.ContentHash || a.Status != b.Status || a.ScheduledAt != b.ScheduledAt || a.Reason != b.Reason {
			t.Fatal("protected slot changed")
		}
	}
}

func TestPublicationPriorityAssignmentFailureRollsBackEverySlot(t *testing.T) {
	c := publicationFixture(t, 4)
	plan := savedPublicationPlan(t, c)
	publicationViews(t, c, map[int]int{3: 9999, 2: 9998})
	if _, err := db.Exec(c.Context(), "create trigger reject_priority before update of song_id on publication_slots when new.song_id is not null begin select raise(abort,'Test assignment failure');end"); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrioritizePublicationPlan(c.Context(), true); err == nil {
		t.Fatal("expected assignment failure")
	}
	unchanged, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range unchanged.Slots {
		if s.SongID != plan.Slots[i].SongID || s.ScheduledAt != plan.Slots[i].ScheduledAt {
			t.Fatal("partial update survived")
		}
	}
}

func TestPublicationFillsTargetWhenEitherSourceRunsOut(t *testing.T) {
	for _, tc := range []struct {
		name, update   string
		referenceCount func(target int) int
	}{
		{"manual only", "update songs set chord_reference_url=''", func(int) int { return 0 }},
		{"reference only", "update songs set chord_reference_url='https://chordtela.com/' || slug", func(target int) int { return target }},
		{"one reference", "update songs set chord_reference_url='' where slug<>'schedule-1'", func(int) int { return 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := publicationFixture(t, 60)
			if _, err := db.Exec(c.Context(), tc.update); err != nil {
				t.Fatal(err)
			}
			plan := savedPublicationPlan(t, c)
			if plan.Target < 10 || plan.Target > 30 || len(plan.Slots) != plan.Target {
				t.Fatalf("target=%d slots=%d", plan.Target, len(plan.Slots))
			}
			reference := 0
			for _, slot := range plan.Slots {
				if slot.Pool == "reference" {
					reference++
				}
				c.TravelTo(time.Unix(slot.ScheduledAt, 0))
				if published := tickPublication(t, c); published == nil || published.ID != slot.ID {
					t.Fatalf("expected publication of slot %d, got %+v", slot.ID, published)
				}
			}
			if reference != tc.referenceCount(plan.Target) {
				t.Fatalf("reference=%d, want %d", reference, tc.referenceCount(plan.Target))
			}
			c.AssertDatabaseCount("publication_slots", plan.Target)
		})
	}
}
