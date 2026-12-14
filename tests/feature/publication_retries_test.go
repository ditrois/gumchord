package feature_test

import (
	"app/actions"
	"app/database/factories"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"net/url"
	"sync"
	"testing"
	"time"
)

func TestPublicationFillsNewReadyStockWithoutChangingTargetOrExistingSlots(t *testing.T) {
	c := publicationFixture(t, 60)
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where slug<>'schedule-0'"); err != nil {
		t.Fatal(err)
	}
	first := savedPublicationPlan(t, c)
	if len(first.Slots) != 1 {
		t.Fatal("expected a short initial plan")
	}
	if _, err := db.Exec(c.Context(), "update songs set status='ready'"); err != nil {
		t.Fatal(err)
	}
	if slot := tickPublication(t, c); slot != nil {
		t.Fatal("refill published immediately")
	}
	plan, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Target != first.Target || len(plan.Slots) != plan.Target {
		t.Fatalf("did not fill saved target: target=%d slots=%d original=%d", plan.Target, len(plan.Slots), first.Target)
	}
	seen := map[int64]bool{}
	counts := map[string]int{}
	for i, s := range plan.Slots {
		if seen[s.SongID] {
			t.Fatal("duplicate song")
		}
		seen[s.SongID] = true
		counts[s.Pool]++
		if s.ID == first.Slots[0].ID && (s.ScheduledAt != first.Slots[0].ScheduledAt || s.ContentHash != first.Slots[0].ContentHash) {
			t.Fatal("existing slot changed")
		}
		if i > 0 && s.ScheduledAt-plan.Slots[i-1].ScheduledAt < 600 {
			t.Fatal("refill broke gap")
		}
	}
	if d := counts["manual"] - counts["reference"]; d > 1 || d < -1 {
		t.Fatal("unbalanced pools", counts)
	}
	tickPublication(t, c)
	c.AssertDatabaseCount("publication_slots", plan.Target)
}

func TestPublicationRefillsFromOneSourceOnlyAfterResuming(t *testing.T) {
	c := publicationFixture(t, 60)
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where slug<>'schedule-0'"); err != nil {
		t.Fatal(err)
	}
	first := savedPublicationPlan(t, c)
	tickPublication(t, c)
	c.AssertDatabaseCount("publication_slots", 1)
	if err := actions.SetPublicationState(c.Context(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set status='ready' where chord_reference_url=''"); err != nil {
		t.Fatal(err)
	}
	tickPublication(t, c)
	c.AssertDatabaseCount("publication_slots", 1)
	if err := actions.SetPublicationState(c.Context(), true); err != nil {
		t.Fatal(err)
	}
	tickPublication(t, c)
	c.AssertDatabaseCount("publication_slots", first.Target)
	c.AssertDatabaseHas("publication_days", db.Values{"day": first.Day, "target": first.Target})
	c.AssertDatabaseHas("publication_slots", db.Values{"id": first.Slots[0].ID, "scheduled_at": first.Slots[0].ScheduledAt})
}

func TestPublicationRetryPrefersOtherSourceUntilItRunsOut(t *testing.T) {
	c := publicationFixture(t, 4)
	if _, err := db.Exec(c.Context(), "update songs set chord_reference_url='' where slug<>'schedule-3'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where slug='schedule-3'"); err != nil {
		t.Fatal(err)
	}
	plan := savedPublicationPlan(t, c)
	old := plan.Slots[0]
	if _, err := db.Exec(c.Context(), "update publication_slots set status='skipped' where id=?", old.ID); err != nil {
		t.Fatal(err)
	}
	u := adminUser(c)
	path := fmt.Sprintf("/admin/publications/%d/retries", old.ID)
	form := url.Values{"revision": {fmt.Sprint(old.Revision)}}
	if _, err := db.Exec(c.Context(), "update songs set status='ready' where slug='schedule-3'"); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Post(path, form).AssertInvalid("publication")
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where slug='schedule-3'"); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Post(path, form).AssertValid().AssertRedirect("/admin/publications")
	c.AssertDatabaseHas("publication_slots", db.Values{"retry_of": old.ID, "status": "pending", "pool": "manual"})
}

func TestAdminRetriesSkippedPublicationWithFreshRevisionAndPreservesHistory(t *testing.T) {
	c := publicationFixture(t, 2)
	plan := savedPublicationPlan(t, c)
	u := adminUser(c)
	old := plan.Slots[0]
	if _, err := db.Exec(c.Context(), "update publication_slots set status='skipped',reason='Original skip evidence' where id=?", old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update publication_slots set status='published',published_at=? where id<>?", c.Now().Unix(), old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set status='published' where id<>?", old.SongID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/publications/%d/retries", old.ID)
	form := url.Values{"revision": {fmt.Sprint(old.Revision)}}
	c.NewBrowser().PostJSON(path, map[string]any{"revision": old.Revision}).AssertUnauthorized()
	viewer := c.Create(factories.User)
	c.ActingAs(&viewer).PostJSON(path, map[string]any{"revision": old.Revision}).AssertForbidden()
	c.ActingAs(&u).Get("/admin/publications").AssertOK().AssertSee("Periksa & jadwalkan ulang")
	stale := url.Values{"revision": {fmt.Sprint(old.Revision + 1)}}
	c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post(path, form).AssertStatus(419)
	c.ActingAs(&u).Post(path, stale).AssertInvalid("revision")
	c.ActingAs(&u).Post(path, form).AssertValid().AssertRedirect("/admin/publications")
	c.ActingAs(&u).Post(path, form).AssertValid()
	c.AssertDatabaseCount("publication_slots", 3)
	c.AssertDatabaseHas("publication_slots", db.Values{"id": old.ID, "status": "skipped", "reason": "Original skip evidence", "scheduled_at": old.ScheduledAt, "content_hash": old.ContentHash})
	next, err := db.SelectOne[struct{ ID, ScheduledAt int64 }](c.Context(), "select id,scheduled_at from publication_slots where retry_of=?", old.ID)
	if err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseHas("publication_slots", db.Values{"id": next.ID, "song_id": old.SongID, "status": "pending", "retry_of": old.ID})
	if next.ScheduledAt <= c.Now().Unix()+600 {
		t.Fatal("retry scheduled too soon")
	}
	// Retrying never bypasses the current Ready/review checks.
	if _, err := db.Exec(c.Context(), "update songs set status='draft' where id=?", old.SongID); err != nil {
		t.Fatal(err)
	}
	c.TravelTo(time.Unix(next.ScheduledAt, 0))
	tickPublication(t, c)
	c.AssertDatabaseHas("songs", db.Values{"id": old.SongID, "status": "draft"})
	c.AssertDatabaseHas("publication_slots", db.Values{"id": next.ID, "status": "skipped"})
	c.ActingAs(&u).Post(path, form).AssertInvalid("publication")
}

func TestLateRefillKeepsBalanceAndDailyBoundary(t *testing.T) {
	c := publicationFixture(t, 60)
	c.TravelTo(time.Date(2026, 12, 8, 23, 38, 0, 0, actions.PublicationZone))
	if _, err := db.Exec(c.Context(), "update songs set status='draft'"); err != nil {
		t.Fatal(err)
	}
	first := savedPublicationPlan(t, c)
	if _, err := db.Exec(c.Context(), "update songs set status='ready'"); err != nil {
		t.Fatal(err)
	}
	tickPublication(t, c)
	plan, err := actions.PublicationPlanForToday(c.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Target != first.Target || len(plan.Slots) > 2 || len(plan.Slots) == 0 {
		t.Fatalf("invalid late plan: %+v", plan)
	}
	for _, s := range plan.Slots {
		if time.Unix(s.ScheduledAt, 0).In(actions.PublicationZone).Format(time.DateOnly) != plan.Day {
			t.Fatal("crossed WITA boundary")
		}
	}
}

func TestConcurrentPublicationRetriesCreateOnlyOneNewAttempt(t *testing.T) {
	c := publicationFixture(t, 2)
	plan := savedPublicationPlan(t, c)
	u := adminUser(c)
	old := plan.Slots[0]
	if _, err := db.Exec(c.Context(), "update publication_slots set status='skipped',reason='Original evidence' where id=?", old.ID); err != nil {
		t.Fatal(err)
	}
	ctx := auth.WithUser(c.Context(), &u)
	var group sync.WaitGroup
	errors := make(chan error, 4)
	for range 4 {
		group.Go(func() { errors <- actions.RetryPublication(db.Concurrent(ctx), old.ID, old.Revision) })
	}
	group.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	c.AssertDatabaseCount("publication_slots", 3)
	c.AssertDatabaseHas("publication_slots", db.Values{"id": old.ID, "status": "skipped", "reason": "Original evidence"})
}
