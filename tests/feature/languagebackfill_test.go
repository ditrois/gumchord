package feature_test

import (
	"app/actions"
	"app/tests"
	"crypto/sha256"
	"fmt"
	"go.laravel.com/db"
	"testing"
)

func TestLanguageBackfillDryRunPreservesContentAndRejectsStaleReviewsAtomically(t *testing.T) {
	c := tests.New(t)
	a, b := song("review-a"), song("review-b")
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{a, b}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(c.Context(), "update songs set language='' "); err != nil {
		t.Fatal(err)
	}
	review := func(s actions.SongInput) actions.LanguageReview {
		return actions.LanguageReview{Slug: s.Slug, Language: "Indonesia", Revision: 1, ChordproSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(s.Chordpro)))}
	}
	reviews := []actions.LanguageReview{review(a), review(b)}
	n, err := actions.BackfillLanguages(c.Context(), reviews, false)
	if err != nil || n != 2 {
		t.Fatalf("dry-run: %d %v", n, err)
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": a.Slug, "language": "", "revision": 1})
	reviews[1].Revision = 2
	if _, err := actions.BackfillLanguages(c.Context(), reviews, true); err == nil {
		t.Fatal("stale review applied")
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": a.Slug, "language": "", "revision": 1})
	reviews[1] = review(b)
	reviews[1].ChordproSHA256 = fmt.Sprintf("%064d", 0)
	if _, err := actions.BackfillLanguages(c.Context(), reviews, true); err == nil {
		t.Fatal("changed lyrics applied")
	}
	c.AssertDatabaseHas("songs", db.Values{"slug": a.Slug, "language": "", "revision": 1})
	reviews[1] = review(b)
	n, err = actions.BackfillLanguages(c.Context(), reviews, true)
	if err != nil || n != 2 {
		t.Fatalf("apply: %d %v", n, err)
	}
	for _, s := range []actions.SongInput{a, b} {
		c.AssertDatabaseHas("songs", db.Values{"slug": s.Slug, "language": "Indonesia", "revision": 2, "status": s.Status, "chordpro": s.Chordpro})
	}
	n, err = actions.BackfillLanguages(c.Context(), reviews, true)
	if err != nil || n != 0 {
		t.Fatalf("idempotent rerun: %d %v", n, err)
	}
	reviews[0].Language = "Bali"
	if _, err := actions.BackfillLanguages(c.Context(), reviews, true); err == nil {
		t.Fatal("known language overwritten")
	}
}
