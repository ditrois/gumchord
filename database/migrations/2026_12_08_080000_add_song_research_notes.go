package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func addSongResearchNotes(ctx context.Context) error {
	return schema.Alter(ctx, "songs", func(t *schema.Blueprint) { t.Text("research_notes").Default("") })
}
