package migrations

import (
	"app/support/charts"
	"context"
	"go.laravel.com/db"
)

func createTrendingSongs(ctx context.Context) error {
	if _, err := db.Exec(ctx, `create table trending_songs(track text primary key not null,slug text not null unique,artist text not null,title text not null,first_seen_at text not null,last_seen_at text not null)`); err != nil {
		return err
	}
	entries, err := db.Select[struct{ Track, Artist, Title, UpdatedAt string }](ctx, "select track,artist,title,updated_at from chart_entries order by rank")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, err := db.Exec(ctx, `insert into trending_songs(track,slug,artist,title,first_seen_at,last_seen_at)values(?,?,?,?,?,?) on conflict(track) do nothing`, entry.Track, charts.SongSlug(entry.Artist, entry.Title, entry.Track), entry.Artist, entry.Title, entry.UpdatedAt, entry.UpdatedAt); err != nil {
			return err
		}
	}
	return nil
}
