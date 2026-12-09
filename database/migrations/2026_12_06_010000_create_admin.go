package migrations

import (
	"context"
	"go.laravel.com/cache"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

func createAdmin(ctx context.Context) error {
	if err := schema.Create(ctx, "users", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("email").Unique()
		t.String("password")
		t.Boolean("is_admin").Default(false)
		t.RememberToken()
		t.Timestamps()
	}); err != nil {
		return err
	}
	if err := session.CreateTable(ctx); err != nil {
		return err
	}
	if err := cache.CreateTables(ctx); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "songs", func(t *schema.Blueprint) { t.Integer("revision").Default(1) }); err != nil {
		return err
	}
	return schema.Alter(ctx, "artists", func(t *schema.Blueprint) { t.Integer("revision").Default(1) })
}
