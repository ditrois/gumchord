package actions

import (
	"app/models"
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/validation"
)

const MinEditorialCharacters = 1000

func EditorialCharacterCount(background, playingNotes string) int {
	count := func(text string) int {
		text = strings.ReplaceAll(text, "\r\n", "\n")
		return utf8.RuneCountInString(strings.TrimSpace(text))
	}
	return count(background) + count(playingNotes)
}

func editorialLengthMessage(background, playingNotes string) string {
	count := EditorialCharacterCount(background, playingNotes)
	if count >= MinEditorialCharacters {
		return ""
	}
	return fmt.Sprintf("Cerita di balik lagu dan Catatan bermain harus berjumlah minimal %d karakter. Saat ini %d karakter.", MinEditorialCharacters, count)
}

func requireEditorialLength(ctx context.Context, id int64, f SongChanges) error {
	if f.Status == models.SongDraft {
		return nil
	}
	message := editorialLengthMessage(f.Background, f.PlayingNotes)
	if message == "" {
		return nil
	}
	if f.Status == models.SongPublished && id != 0 {
		status, err := db.SelectOne[string](ctx, "select status from songs where id=?", id)
		if err != nil {
			return err
		}
		if status == models.SongPublished {
			return nil
		}
	}
	var fields validation.Errors
	fields.Add("background", message)
	return &EditorValidationError{Fields: fields}
}
