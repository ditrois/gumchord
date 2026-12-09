package sessions

import (
	"app/handlers/admin"
	"app/models"
	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)), rule.Field(&f.Password, rule.Required))
}
func Create(r *web.Request) *web.Response {
	return admin.Render("login", admin.Page{Title: "Masuk admin — GumChord"})
}
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}
	key := "admin-login:" + f.Email + "|" + r.IP()
	limit := rate.PerMinute(5)
	if _, err = rate.Check(r, key, limit); err != nil {
		return web.Fail(err)
	}
	user, err := auth.Validate[models.User](r, f.Email, f.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil || (!user.IsAdmin && !user.CanSubmitChords) {
		if err = rate.Hit(r, key, limit); err != nil {
			return web.Fail(err)
		}
		return web.Invalid("email", "Email atau password tidak cocok.")
	}
	if err = auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	if err = rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}
	if !user.IsAdmin {
		return web.Redirect("/tugas-buat-chord")
	}
	return web.Redirect("/admin")
}
func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/admin/login")
}
