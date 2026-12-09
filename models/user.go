package models

import (
	"context"
	"go.laravel.com/auth"
	"time"
)

type User struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Email           string    `json:"email"`
	Password        string    `json:"-"`
	IsAdmin         bool      `json:"is_admin"`
	CanSubmitChords bool      `json:"-"`
	RememberToken   *string   `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func CurrentUser(ctx context.Context) *User { return auth.User[User](ctx) }
func ManageCatalogue() auth.Ability[User] {
	return func(_ context.Context, u *User) error { return auth.Allow(u != nil && u.IsAdmin) }
}

func SubmitChords() auth.Ability[User] {
	return func(_ context.Context, u *User) error {
		return auth.Allow(u != nil && (u.IsAdmin || u.CanSubmitChords))
	}
}
