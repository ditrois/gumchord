package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createReports(ctx context.Context) error {
	return schema.Create(ctx, "reports", func(t *schema.Blueprint) {
		t.ID()
		t.String("category")
		t.String("name")
		t.String("email")
		t.Text("page_url").Default("")
		t.Text("message")
		t.String("status").Default("new")
		t.Integer("revision").Default(1)
		t.Timestamps()
		t.Index("status", "id")
	})
}
