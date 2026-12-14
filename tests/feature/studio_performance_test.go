package feature_test

import (
	"app/actions"
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"sync/atomic"
	"testing"
)

func countStudioQueries(count *atomic.Int64) laraveltest.Option {
	return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.QueryListener = func(_ context.Context, _ db.ExecutedQuery) { count.Add(1) }
	})
}

func TestPublicationReadinessDoesNotQueryPerReadySong(t *testing.T) {
	for _, size := range []int{2, 200} {
		t.Run(map[int]string{2: "small", 200: "large"}[size], func(t *testing.T) {
			var count atomic.Int64
			c := publicationFixture(t, size, countStudioQueries(&count))
			u := adminUser(c)
			count.Store(0)
			c.ActingAs(&u).Get("/admin/publications").AssertOK()
			if got := count.Load(); got > 12 {
				t.Fatalf("%d candidates caused %d queries; readiness must batch lookups", size, got)
			}
			t.Logf("%d Ready songs: %d queries", size, count.Load())
		})
	}
}

func BenchmarkStudioPublications(b *testing.B) {
	var count atomic.Int64
	c := publicationFixture(b, 200, countStudioQueries(&count))
	u := adminUser(c)
	b.ResetTimer()
	count.Store(0)
	for b.Loop() {
		c.ActingAs(&u).Get("/admin/publications").AssertOK()
	}
	b.ReportMetric(float64(count.Load())/float64(b.N), "queries/request")
}

func TestPublicationReadinessPagesDoNotHideLaterBlockedSongs(t *testing.T) {
	c := publicationFixture(t, 30)
	u := adminUser(c)
	if _, err := db.Exec(c.Context(), "update songs set summary='' where slug='schedule-29'"); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/publications").AssertOK().AssertSee("24 dari 30").AssertDontSee("Original scheduled song 29").AssertSeeHTML(`href="/admin/publications?page=2"`)
	c.ActingAs(&u).Get("/admin/publications?page=2").AssertOK().AssertSee("6 dari 30").AssertSee("Original scheduled song 29").AssertSee("Required Ready fields")
	c.ActingAs(&u).Get("/admin/publications?page=-1").AssertBadRequest()
}

func TestBatchedPublicationValidationKeepsOptionalReviewRules(t *testing.T) {
	c := publicationFixture(t, 6)
	for _, q := range []string{
		"update songs set reviewer='Synthetic reviewer' where slug='schedule-1'",
		"update songs set reviewed_on='2026-12-08' where slug='schedule-2'",
		"update songs set reviewer='Synthetic reviewer',reviewed_on='2026-12-09' where slug='schedule-3'",
		"update songs set reviewer='Synthetic reviewer',reviewed_on='2026-12-08' where slug='schedule-4'",
		"update songs set release_year=100 where slug='schedule-5'",
	} {
		if _, err := db.Exec(c.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	blocks, err := actions.PublicationBlocks(c.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 4 {
		t.Fatalf("review requirements changed during batching: %+v", blocks)
	}
}
