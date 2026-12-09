package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func addChordReferenceURL(ctx context.Context) error {
	return schema.Alter(ctx, "songs", func(t *schema.Blueprint) { t.Text("chord_reference_url").Default("") })
}
