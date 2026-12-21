package actions

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/validation"
)

type SongPracticeChanges struct {
	PracticePresent bool   `json:"practice_present,omitempty" db:"-"`
	PracticeTarget1 int64  `json:"practice_target_1,omitempty" db:"-"`
	PracticeReason1 string `json:"practice_reason_1,omitempty" db:"-"`
	PracticeTarget2 int64  `json:"practice_target_2,omitempty" db:"-"`
	PracticeReason2 string `json:"practice_reason_2,omitempty" db:"-"`
}

func saveSongPracticeLinks(ctx context.Context, songID int64, input SongPracticeChanges) error {
	if input == (SongPracticeChanges{}) {
		return nil
	}
	targets := [2]int64{input.PracticeTarget1, input.PracticeTarget2}
	reasons := [2]string{strings.TrimSpace(input.PracticeReason1), strings.TrimSpace(input.PracticeReason2)}
	var errors validation.Errors
	for i, target := range targets {
		position := i + 1
		suffix := strconv.Itoa(position)
		targetField, reasonField := "practice_target_"+suffix, "practice_reason_"+suffix
		reason := reasons[i]
		if target == 0 {
			if reason != "" {
				errors.Add(targetField, "Pilih lagu untuk alasan latihan ini.")
			}
			continue
		}
		if target == songID {
			errors.Add(targetField, "Pilih lagu yang berbeda dari lagu ini.")
		} else if i > 0 && target == targets[0] {
			errors.Add(targetField, "Pilih lagu yang berbeda untuk setiap rekomendasi.")
		} else {
			available, err := db.SelectOne[int](ctx, `select count(*) from songs
				where id=? and (status='published' or exists(
					select 1 from song_practice_links where song_id=? and target_song_id=? and position=?
				))`, target, songID, target, position)
			if err != nil {
				return err
			}
			if available == 0 {
				errors.Add(targetField, "Pilih lagu yang sudah terbit.")
			}
		}
		if reason == "" || utf8.RuneCountInString(reason) > 160 {
			errors.Add(reasonField, "Isi alasan latihan hingga 160 karakter.")
		}
	}
	if len(errors) != 0 {
		return &EditorValidationError{Fields: errors}
	}
	if _, err := db.Exec(ctx, "delete from song_practice_links where song_id=?", songID); err != nil {
		return err
	}
	for i, target := range targets {
		if target != 0 {
			if _, err := db.Exec(ctx, "insert into song_practice_links(song_id,target_song_id,position,reason) values(?,?,?,?)", songID, target, i+1, reasons[i]); err != nil {
				return err
			}
		}
	}
	return nil
}
