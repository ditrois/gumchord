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

type EditorialField struct {
	Name, Label    string
	Count, Minimum int
}

func (f SongChanges) EditorialFields() []EditorialField {
	return []EditorialField{
		{"summary", "Ringkasan lagu", editorialCharacterCount(f.Summary), 50},
		{"background", "Cerita di balik lagu", editorialCharacterCount(f.Background), 400},
		{"playing_notes", "Catatan bermain", editorialCharacterCount(f.PlayingNotes), 600},
		{"credits", "Kredit lagu", editorialCharacterCount(f.Credits), 20},
		{"rights_note", "Catatan sumber / izin", editorialCharacterCount(f.RightsNote), 20},
	}
}

func editorialCharacterCount(text string) int {
	return utf8.RuneCountInString(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")))
}

func (f EditorialField) lengthMessage() string {
	return fmt.Sprintf("%s harus berisi minimal %d karakter. Saat ini %d karakter.", f.Label, f.Minimum, f.Count)
}

func requireEditorialLength(ctx context.Context, id int64, f SongChanges) error {
	if f.Status == models.SongDraft {
		return nil
	}
	var fields validation.Errors
	for _, field := range f.EditorialFields() {
		if field.Count < field.Minimum {
			fields.Add(field.Name, field.lengthMessage())
		}
	}
	if len(fields) == 0 {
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
	return &EditorValidationError{Fields: fields}
}
