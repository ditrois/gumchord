package commands

import (
	"app/actions"
	"context"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

type CreateAdmin struct{}

func (*CreateAdmin) Name() string { return "admin:create" }
func (*CreateAdmin) Description() string {
	return "Create an administrator using a hidden interactive password prompt"
}
func (*CreateAdmin) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "Administrator email", Required: true}}
}
func (*CreateAdmin) Run(ctx context.Context, c *console.Console) error {
	name, err := c.Ask(ctx, "Nama admin", console.Required())
	if err != nil {
		return err
	}
	password, err := c.Secret(ctx, "Password (minimal 12 karakter)", console.Required())
	if err != nil {
		return err
	}
	confirm, err := c.Secret(ctx, "Ulangi password", console.Required())
	if err != nil {
		return err
	}
	if password != confirm {
		return fmt.Errorf("password confirmation does not match")
	}
	_, err = actions.CreateAdmin(ctx, name, c.Args[0], password)
	if db.FailureOf(err) == db.UniqueViolation {
		return fmt.Errorf("an account already uses that email; it has not been changed")
	}
	if err != nil {
		return err
	}
	c.Success("Admin dibuat. Buka /admin/login untuk masuk.")
	return nil
}
