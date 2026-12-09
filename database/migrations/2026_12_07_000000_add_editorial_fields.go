package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func addEditorialFields(ctx context.Context) error {
	if err := schema.Alter(ctx, "artists", func(t *schema.Blueprint) {
		t.Text("summary").Default("")
		t.Text("biography").Default("")
		t.Text("influences").Default("")
		t.Text("discography").Default("")
		t.Text("official_url").Default("")
		t.Text("source_notes").Default("")
		t.Text("aliases").Default("")
	}); err != nil {
		return err
	}
	return schema.Alter(ctx, "songs", func(t *schema.Blueprint) {
		t.Text("summary").Default("")
		t.Text("background").Default("")
		t.Text("playing_notes").Default("")
		t.Text("credits").Default("")
		t.Text("source_url").Default("")
		t.Text("demo_url").Default("")
		t.Text("reviewer").Default("")
		t.Text("reviewed_on").Default("")
		t.Integer("release_year").Default(0)
		t.Integer("bpm").Default(0)
		t.Integer("capo").Default(0)
	})
}
