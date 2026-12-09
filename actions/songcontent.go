package actions

import (
	"app/models"
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

func recordSongContentChanges(ctx context.Context, before map[int64]string, ids []int64) error {
	after, err := models.SongContentHashes(ctx, ids)
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC().Format(time.RFC3339)
	for id, hash := range after {
		if hash == before[id] {
			continue
		}
		if _, err := db.Exec(ctx, `insert into song_content_dates(song_id,content_hash,modified_at) values(?,?,?) on conflict(song_id) do update set content_hash=excluded.content_hash,modified_at=excluded.modified_at`, id, hash, now); err != nil {
			return err
		}
	}
	return nil
}
