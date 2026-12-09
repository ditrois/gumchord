package migrations

import (
	"context"
	"go.laravel.com/db"
)

func addLanguage(ctx context.Context) error {
	_, err := db.Exec(ctx, "alter table songs add column language text not null default ''")
	return err
}

func createCommunity(ctx context.Context) error {
	for _, sql := range []string{
		`create table chart_entries(rank integer primary key, artist text not null, title text not null, track text not null, updated_at text not null)`,
		`create table visitors(id integer primary key references users(id) on delete cascade, google_sub text not null unique)`,
		`create table comments(id integer primary key, song_id integer not null references songs(id) on delete cascade, visitor_id integer not null references visitors(id), parent_id integer references comments(id), body text not null, created_at text not null)`,
		`create index comments_song on comments(song_id,id)`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
