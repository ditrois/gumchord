package migrations

import (
	"context"
	"go.laravel.com/db"
)

func createChordTaskDismissals(ctx context.Context) error {
	for _, statement := range []string{
		`create table chord_task_dismissals (
			id integer primary key autoincrement,
			song_id integer not null references songs(id),
			task_id integer references chord_tasks(id),
			dismissed_by integer not null references users(id),
			dismissed_at integer not null,
			restored_by integer references users(id),
			restored_at integer not null default 0
		)`,
		`create unique index chord_task_dismissals_active_song on chord_task_dismissals(song_id) where restored_at=0`,
		`create index chord_task_dismissals_history on chord_task_dismissals(song_id,id desc)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
