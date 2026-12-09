package migrations

import (
	"context"
	"go.laravel.com/db"
)

func createYouTubeSnapshots(ctx context.Context) error {
	_, err := db.Exec(ctx, `create table youtube_snapshots (
        id integer primary key autoincrement,
        song_id integer not null references songs(id) on delete cascade,
        youtube_url text not null,
        views integer not null check(views>=0),
        views_display text not null,
        approximate boolean not null,
        captured_on text not null,
        published_on text not null default '',
        published_age text not null default '',
        unique(song_id,youtube_url,captured_on,views_display,published_on,published_age)
    )`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `create index youtube_snapshots_latest on youtube_snapshots(song_id,youtube_url,captured_on desc,id desc)`)
	return err
}
