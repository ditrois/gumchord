package migrations

import (
	"context"
	"go.laravel.com/db"
)

func createPublications(ctx context.Context) error {
	for _, sql := range []string{
		`create table publication_settings (id integer primary key check(id=1), enabled boolean not null default false, last_checked_at integer not null default 0, last_error text not null default '')`,
		`insert into publication_settings(id)values(1)`,
		`create table publication_days (day text primary key, planned_at integer not null, eligible integer not null, blocked integer not null)`,
		`create table publication_slots (id integer primary key autoincrement, day text not null references publication_days(day), song_id integer references songs(id) on delete set null, title text not null, artist_name text not null, slug text not null, revision integer not null, content_hash text not null, scheduled_at integer not null, status text not null default 'pending' check(status in ('pending','published','skipped','expired')), published_at integer not null default 0, reason text not null default '', verified_at integer not null default 0, verification_attempts integer not null default 0, verification_error text not null default '', unique(day,song_id))`,
		`create unique index publication_once on publication_slots(song_id) where status in ('pending','published')`,
		`create index publication_due on publication_slots(day,status,scheduled_at,id)`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
