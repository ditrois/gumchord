package contact

import (
	"app/actions"
	"app/models"
	"errors"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"net/url"
	"strings"
)

type Page struct {
	Title, Description, Canonical, Active, PageURL string
	DefaultCategory, DefaultMessage                string
	Request                                        bool
}

func Create(r *web.Request) *web.Response {
	root := strings.TrimRight(config.From(r).App.URL, "/")
	p := Page{DefaultCategory: "correction", Title: "Kontak & koreksi — GumChord", Description: "Laporkan chord atau lirik yang keliru, sampaikan pertanyaan, atau ajukan laporan hak cipta kepada pengelola GumChord.", Canonical: root + "/kontak"}
	if slug := r.URL.Query().Get("lagu"); slug != "" && len(slug) <= 150 {
		found, err := db.SelectOne[string](r, "select slug from songs where slug=? and status='published'", slug)
		if err == nil {
			p.PageURL = root + "/chord/" + url.PathEscape(found)
		} else {
			var missing *db.NotFoundError
			if !errors.As(err, &missing) {
				return web.Fail(err)
			}
		}
	}
	if r.URL.Path == "/request-chord" {
		p.Request = true
		p.DefaultCategory = "request"
		p.Title = "Request chord — GumChord"
		p.Canonical = root + "/request-chord"
		if slug := r.URL.Query().Get("trending"); slug != "" && len(slug) <= 150 {
			song, err := models.TrendingSongBySlug(r, slug)
			if err != nil {
				return web.Fail(err)
			}
			p.PageURL = root + "/lagu/" + song.Slug
			p.DefaultMessage = "Saya ingin request chord lagu " + song.Title + " dari " + song.Artist + "."
		}
	}
	return web.View("contact", p)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[actions.ReportInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err = actions.SubmitReport(r, f); err != nil {
		return web.Fail(err)
	}
	target := "/kontak"
	if f.Category == "request" {
		target = "/request-chord"
	}
	return web.Redirect(target).With("report_status", "Pesan diterima. Pengelola akan meninjaunya dan dapat menghubungimu melalui email yang kamu isi.")
}
