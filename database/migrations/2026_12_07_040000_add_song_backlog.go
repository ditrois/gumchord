package migrations

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addSongBacklog(ctx context.Context) error {
	if err := schema.Alter(ctx, "songs", func(t *schema.Blueprint) {
		t.String("youtube_url").Default("")
		t.Boolean("in_backlog").Default(false)
		t.Index("in_backlog", "status", "id")
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `create unique index songs_backlog_identity on songs(artist_id,title collate nocase,youtube_url) where in_backlog=1`)
	return err
}
