package migrations

import (
	"context"
	"fmt"
	"go.laravel.com/db"
)

func addArtistCredits(ctx context.Context) error {
	for _, sql := range []string{
		`alter table artists add column single_identity boolean not null default false`,
		`create table song_collaborators(song_id integer not null references songs(id) on delete cascade,artist_id integer not null references artists(id) on delete cascade,position integer not null check(position>0),primary key(song_id,artist_id),unique(song_id,position))`,
		`create index song_collaborators_artist on song_collaborators(artist_id,song_id)`,
		`create view song_artist_credits as select id as song_id,artist_id,0 as position from songs union all select c.song_id,c.artist_id,c.position from song_collaborators c join songs s on s.id=c.song_id where c.artist_id<>s.artist_id`,
		`create table artist_redirects(old_slug text primary key,artist_id integer not null references artists(id) on delete cascade)`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			return err
		}
	}
	return backfillArtistCredits(ctx)
}

func backfillArtistCredits(ctx context.Context) error {
	type credit struct{ Name, Slug string }
	pairs := []struct {
		Name, Slug     string
		Primary, Other credit
	}{
		{"eńau, Ari Lesmana", "enau-ari-lesmana", credit{"eńau", "enau"}, credit{"Ari Lesmana", "ari-lesmana"}},
		{"Gloria Jessica, Ade Govinda", "gloria-jessica-ade-govinda", credit{"Gloria Jessica", "gloria-jessica"}, credit{"Ade Govinda", "ade-govinda"}},
		{"Kahitna, Monita Tahalea", "kahitna-monita-tahalea", credit{"Kahitna", "kahitna"}, credit{"Monita Tahalea", "monita-tahalea"}},
		{"Virgoun, Audy", "virgoun-audy", credit{"Virgoun", "virgoun"}, credit{"Audy", "audy"}},
		{"Lealona, The Jeblogs", "lealona-the-jeblogs", credit{"Lealona", "lealona"}, credit{"The Jeblogs", "the-jeblogs"}},
		{"For Revenge, Stereo Wall", "for-revenge-stereo-wall", credit{"For Revenge", "for-revenge"}, credit{"Stereo Wall", "stereo-wall"}},
		{"Fourtwnty, Charita Utami", "fourtwnty-charita-utami", credit{"Fourtwnty", "fourtwnty"}, credit{"Charita Utami", "charita-utami"}},
	}
	now, err := db.SelectOne[string](ctx, "select strftime('%Y-%m-%d %H:%M:%S','now')")
	if err != nil {
		return err
	}
	resolve := func(c credit) (int64, error) {
		existing, err := db.Select[struct {
			ID         int64
			Name, Slug string
		}](ctx, "select id,name,slug from artists where slug=? or name=? collate nocase order by id", c.Slug, c.Name)
		if err != nil {
			return 0, err
		}
		for _, a := range existing {
			if a.Name == c.Name {
				return a.ID, nil
			}
		}
		if len(existing) > 0 {
			return 0, fmt.Errorf("artist slug collision for %s", c.Slug)
		}
		r, err := db.Exec(ctx, "insert into artists(name,slug,created_at,updated_at)values(?,?,?,?)", c.Name, c.Slug, now, now)
		if err != nil {
			return 0, err
		}
		return r.LastInsertId()
	}
	for _, p := range pairs {
		rows, err := db.Select[struct{ ID int64 }](ctx, "select id from artists where name=? and slug=?", p.Name, p.Slug)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		primary, err := resolve(p.Primary)
		if err != nil {
			return err
		}
		other, err := resolve(p.Other)
		if err != nil {
			return err
		}
		if _, err = db.Exec(ctx, "insert into artist_redirects(old_slug,artist_id)values(?,?) on conflict(old_slug) do nothing", p.Slug, primary); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, "insert into song_collaborators(song_id,artist_id,position) select id,?,1 from songs where artist_id=? on conflict(song_id,artist_id) do nothing", other, rows[0].ID); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, "update songs set artist_id=?,revision=revision+1,updated_at=? where artist_id=?", primary, now, rows[0].ID); err != nil {
			return err
		}
	}
	return nil
}
