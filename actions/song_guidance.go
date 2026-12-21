package actions

import (
	"app/models"
	"app/support/chords"
	"context"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/validation"
)

func PrepareSongGuidance(g models.SongGuidance, key string, capo int) (models.SongGuidance, error) {
	var fields validation.Errors
	g.ArrangementNote = strings.TrimSpace(g.ArrangementNote)
	g.ListeningURL = strings.TrimSpace(g.ListeningURL)
	g.ListeningNote = strings.TrimSpace(g.ListeningNote)
	if g.AlternateCapo != nil {
		if *g.AlternateCapo < 0 || *g.AlternateCapo > 12 || *g.AlternateCapo == capo {
			fields.Add("alternate_capo", "Pilih fret 0–12 yang berbeda dari capo bagan awal.")
		}
		if chords.WithCapo(key, capo) == "" {
			fields.Add("musical_key", "Isi kunci bagan awal sebelum menambah pilihan aransemen.")
		}
	} else if g.ArrangementNote != "" {
		fields.Add("alternate_capo", "Isi capo pilihan aransemen untuk menyimpan catatannya.")
	}
	if utf8.RuneCountInString(g.ArrangementNote) > 320 {
		fields.Add("arrangement_note", "Catatan aransemen maksimal 320 karakter.")
	}
	if g.ListeningURL != "" || g.ListeningStart != nil || g.ListeningNote != "" {
		video, err := CanonicalYouTubeURL(g.ListeningURL)
		if err != nil || len(g.ListeningURL) > 2048 {
			fields.Add("listening_url", "Masukkan URL video YouTube untuk rekaman yang sudah diperiksa.")
		} else {
			g.ListeningURL = video
		}
		if g.ListeningStart == nil || *g.ListeningStart < 0 || *g.ListeningStart > 86399 {
			fields.Add("listening_start", "Isi waktu mulai dalam detik, antara 0 dan 86399.")
		}
		if g.ListeningNote == "" || utf8.RuneCountInString(g.ListeningNote) > 320 {
			fields.Add("listening_note", "Isi petunjuk mendengarkan hingga 320 karakter.")
		}
	}
	if len(fields) > 0 {
		return models.SongGuidance{}, &EditorValidationError{Fields: fields}
	}
	return g, nil
}

func saveSongGuidance(ctx context.Context, id int64, before map[int64]models.SongContentHash, g models.SongGuidance, present bool) error {
	if present {
		if _, err := db.Exec(ctx, "update songs set alternate_capo=?,arrangement_note=?,listening_url=?,listening_start=?,listening_note=? where id=?",
			g.AlternateCapo, g.ArrangementNote, g.ListeningURL, g.ListeningStart, g.ListeningNote, id); err != nil {
			return err
		}
	}
	return recordSongContentChanges(ctx, before, []int64{id})
}
