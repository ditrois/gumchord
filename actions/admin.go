package actions

import (
	"app/models"
	"context"
	"fmt"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"net/mail"
	"strings"
	"unicode/utf8"
)

func CreateAdmin(ctx context.Context, name, email, password string) (models.User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return models.User{}, fmt.Errorf("enter a valid email address")
	}
	if name == "" || utf8.RuneCountInString(name) > 160 {
		return models.User{}, fmt.Errorf("name must contain 1–160 characters")
	}
	if utf8.RuneCountInString(password) < 12 || len(password) > 72 {
		return models.User{}, fmt.Errorf("password must be at least 12 characters and no more than 72 bytes")
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return models.User{}, err
	}
	user := models.User{Name: name, Email: email, Password: hashed, IsAdmin: true}
	if err = model.Create(ctx, &user); err != nil {
		return models.User{}, err
	}
	return user, nil
}
