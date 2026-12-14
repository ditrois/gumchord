package migrations

import (
	"context"
	"go.laravel.com/db"
)

func addPublicationRetries(ctx context.Context) error {
	sequence, err := db.SelectOne[int64](ctx, "select coalesce((select seq from sqlite_sequence where name='publication_slots'),0)")
	if err != nil {
		return err
	}
	for _, query := range []string{
		`create table publication_slots_revised (id integer primary key autoincrement, day text not null references publication_days(day), song_id integer references songs(id) on delete set null, title text not null, artist_name text not null, slug text not null, revision integer not null, content_hash text not null, scheduled_at integer not null, status text not null default 'pending' check(status in ('pending','published','skipped','expired')), published_at integer not null default 0, reason text not null default '', verified_at integer not null default 0, verification_attempts integer not null default 0, verification_error text not null default '', pool text not null default 'legacy', retry_of integer references publication_slots_revised(id))`,
		`insert into publication_slots_revised(id,day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,status,published_at,reason,verified_at,verification_attempts,verification_error,pool) select id,day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,status,published_at,reason,verified_at,verification_attempts,verification_error,pool from publication_slots`,
		`drop table publication_slots`,
		`alter table publication_slots_revised rename to publication_slots`,
		`create unique index publication_once on publication_slots(song_id) where status in ('pending','published')`,
		`create index publication_due on publication_slots(day,status,scheduled_at,id)`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			return err
		}
	}
	_, err = db.Exec(ctx, "update sqlite_sequence set seq=max(seq,?) where name='publication_slots'", sequence)
	return err
}
