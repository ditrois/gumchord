package actions

import (
	"app/models"
	"context"
	"crypto/sha256"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

type LanguageReview struct {
	Slug           string `json:"slug"`
	Language       string `json:"language"`
	Revision       int    `json:"revision"`
	ChordproSHA256 string `json:"chordpro_sha256"`
}

// BackfillLanguages updates only reviewed, unchanged songs with unknown language.
func BackfillLanguages(ctx context.Context, reviews []LanguageReview, apply bool) (int, error) {
	if len(reviews) == 0 || len(reviews) > 1000 {
		return 0, fmt.Errorf("provide 1–1000 reviewed songs")
	}
	seen := map[string]bool{}
	for _, review := range reviews {
		if !slugPattern.MatchString(review.Slug) || !models.ValidLanguage(review.Language) || review.Revision < 1 || len(review.ChordproSHA256) != 64 || seen[review.Slug] {
			return 0, fmt.Errorf("invalid or duplicate language review for %q", review.Slug)
		}
		seen[review.Slug] = true
	}
	pending := 0
	err := db.Transaction(ctx, func(ctx context.Context) error {
		for _, review := range reviews {
			row, err := db.SelectOne[struct {
				ID                 int64
				Language, Chordpro string
				Revision           int
			}](ctx, "select id,language,chordpro,revision from songs where slug=?", review.Slug)
			if err != nil {
				return err
			}
			if row.Language == review.Language {
				continue
			}
			if row.Language != "" {
				return fmt.Errorf("%s already has a different language; review it again", review.Slug)
			}
			sum := fmt.Sprintf("%x", sha256.Sum256([]byte(row.Chordpro)))
			if row.Revision != review.Revision || sum != review.ChordproSHA256 || row.Chordpro == "" {
				return fmt.Errorf("%s changed or has no chord content; review it again", review.Slug)
			}
			pending++
			if !apply {
				continue
			}
			before, err := models.SongContentHashes(ctx, []int64{row.ID})
			if err != nil {
				return err
			}
			now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
			result, err := db.Exec(ctx, "update songs set language=?,revision=revision+1,updated_at=? where slug=? and revision=? and language=''", review.Language, now, review.Slug, review.Revision)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrEditConflict
			}
			if err := recordSongContentChanges(ctx, before, []int64{row.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return pending, nil
}
