package actions

import (
	"app/services"
	"app/support/charts"
	"context"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

func ReplaceChart(ctx context.Context, entries []charts.Entry) error {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = guarded

	if err := charts.Validate(entries); err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "delete from chart_entries"); err != nil {
			return err
		}
		now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
		for _, entry := range entries {
			if _, err := db.Exec(ctx, `insert into trending_songs(track,slug,artist,title,first_seen_at,last_seen_at)values(?,?,?,?,?,?) on conflict(track) do update set artist=excluded.artist,title=excluded.title,last_seen_at=excluded.last_seen_at`, entry.Track, charts.SongSlug(entry.Artist, entry.Title, entry.Track), entry.Artist, entry.Title, now, now); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, "insert into chart_entries(rank,artist,title,track,updated_at)values(?,?,?,?,?)", entry.Rank, entry.Artist, entry.Title, entry.Track, now); err != nil {
				return err
			}
		}
		return nil
	})
}
