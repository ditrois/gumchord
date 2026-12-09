package migrations

import (
	"context"
	"go.laravel.com/db"
)

func createSongContentDates(ctx context.Context) error {
	_, err := db.Exec(ctx, `create table song_content_dates (song_id integer primary key references songs(id) on delete cascade, content_hash text not null, modified_at text not null)`)
	return err
}
