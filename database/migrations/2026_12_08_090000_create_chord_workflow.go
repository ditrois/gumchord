package migrations

import (
	"context"
	"go.laravel.com/db"
)

func createChordWorkflow(ctx context.Context) error {
	for _, query := range []string{
		`alter table users add column can_submit_chords boolean not null default false`,
		`create table raw_chords (id integer primary key autoincrement, song_id integer not null references songs(id), origin text not null check(origin in ('manual','reference')), body text not null, source_url text not null default '', content_hash text not null, permission_note text not null, submitted_by integer references users(id), song_revision integer not null, captured_at integer not null, unique(song_id,source_url,content_hash,origin))`,
		`create index raw_chords_latest on raw_chords(song_id,id desc)`,
		`create table raw_chord_reviews (raw_id integer primary key references raw_chords(id), reviewed_by integer not null references users(id), reviewed_at integer not null, song_revision integer not null)`,
		`create table chord_tasks (id integer primary key autoincrement, kind text not null check(kind in ('prema','jyo')), day text not null, state text not null default 'prepared' check(state in ('prepared','posting','open','closed')), issue_number integer not null default 0, created_at integer not null, unique(kind,day))`,
		`create table chord_task_songs (task_id integer not null references chord_tasks(id), song_id integer not null references songs(id), raw_id integer references raw_chords(id), primary key(task_id,song_id))`,
		`create table chord_workflow_lock (id integer primary key check(id=1))`,
		`insert into chord_workflow_lock(id)values(1)`,
		`alter table publication_days add column target integer not null default 0`,
		`alter table publication_slots add column pool text not null default 'legacy'`,
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			return err
		}
	}
	return nil
}
