package migrations

import (
	"app/models"
	"context"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addSongGuidance(ctx context.Context) error {
	if err := schema.Alter(ctx, "songs", func(t *schema.Blueprint) {
		t.Integer("alternate_capo").Nullable()
		t.Text("arrangement_note").Default("")
		t.Text("listening_url").Default("")
		t.Integer("listening_start").Nullable()
		t.Text("listening_note").Default("")
	}); err != nil {
		return err
	}
	const video = "https://www.youtube.com/watch?v=SydRcrZ166A"
	ids, err := db.Select[int64](ctx, "select id from songs where (slug=? and musical_key='E' and capo=0) or (slug=? and source_url=?)",
		"bagus-wirata-batur-kintamani", "mahalini-buru-buru", video)
	if err != nil {
		return err
	}
	before, err := models.SongContentHashes(ctx, ids)
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "update songs set alternate_capo=4, arrangement_note=? where slug=? and musical_key='E' and capo=0",
		"Bentuk Em dan Dm dapat memudahkan perpindahan akor.", "bagus-wirata-batur-kintamani"); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "update songs set listening_url=?, listening_start=169, listening_note=? where slug=? and source_url=?",
		video, "Menjelang reff terakhir. Sekitar 2:51, dengarkan reff naik setengah nada dari E ke F.", "mahalini-buru-buru", video); err != nil {
		return err
	}
	after, err := models.SongContentHashes(ctx, ids)
	if err != nil {
		return err
	}
	for id, hash := range after {
		if _, err := db.Exec(ctx, "update song_content_dates set content_hash=? where song_id=? and content_hash=?", hash.Exact, id, before[id].Exact); err != nil {
			return err
		}
	}
	return nil
}
