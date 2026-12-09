package middleware

import (
	"app/models"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type Commenter struct{}

func (Commenter) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	if _, err := db.SelectOne[int64](r, "select id from visitors where id=?", user.ID); err != nil {
		return web.Abort(401)
	}
	return next(r)
}
