package factories

import (
	"app/models"
	"go.laravel.com/factory"
)

var Report = factory.New(func(f *factory.Faker) models.Report {
	return models.Report{Category: "correction", Name: f.Name(), Email: f.Email(), Message: "Original test report about chord alignment.", Status: "new", Revision: 1}
})
