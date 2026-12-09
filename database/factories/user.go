package factories

import (
	"app/models"
	"go.laravel.com/factory"
)

var User = factory.New(func(f *factory.Faker) models.User {
	return models.User{Name: f.Name(), Email: f.Unique().Email(), Password: f.Password()}
})

func Admin(_ *factory.Faker, user *models.User) { user.IsAdmin = true }
