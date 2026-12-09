package adminartists

import (
	"app/actions"
	"app/handlers/admin"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strings"
)

func Index(r *web.Request) *web.Response {
	q, _, page, ok := admin.Filters(r)
	if !ok {
		return web.Abort(400)
	}
	where := "where not exists(select 1 from artist_redirects r where r.old_slug=a.slug)"
	args := []any{}
	if q != "" {
		where += ` and a.name like ? escape '\'`
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q)+"%")
	}
	total, err := db.SelectOne[int](r, "select count(*) from artists a "+where, args...)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[admin.ArtistRow](r, "select a.id,a.name,a.slug,a.revision,(select count(*) from song_artist_credits ac where ac.artist_id=a.id) as song_count from artists a "+where+" order by a.name collate nocase,a.id limit ? offset ?", append(args, 24, (page-1)*24)...)
	if err != nil {
		return web.Fail(err)
	}
	p := admin.Page{Title: "Kelola artis — GumChord", Active: "artists", Artists: rows, Query: q, Total: total}
	admin.PageLinks(&p, "/admin/artists", page)
	return admin.Render("artists", p)
}
func Create(r *web.Request) *web.Response {
	return admin.Render("artistform", admin.Page{Title: "Tambah artis — GumChord", Heading: "Tambah artis", Active: "artists", FormAction: "/admin/artists"})
}
func Edit(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "artist")
	if err != nil {
		return web.Fail(err)
	}
	artist, err := db.SelectOne[admin.ArtistRow](r, "select a.* from artists a where a.id=? and not exists(select 1 from artist_redirects r where r.old_slug=a.slug)", id)
	if err != nil {
		return web.Fail(err)
	}
	return admin.Render("artistform", admin.Page{Title: "Edit artis — GumChord", Heading: "Edit artis", Active: "artists", Artist: artist, FormAction: fmt.Sprintf("/admin/artists/%d", id), Editing: true})
}
func Store(r *web.Request) *web.Response { return save(r, 0) }
func Update(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "artist")
	if err != nil {
		return web.Fail(err)
	}
	if _, err = db.SelectOne[int64](r, "select id from artists where id=?", id); err != nil {
		return web.Fail(err)
	}
	return save(r, id)
}
func save(r *web.Request, id int64) *web.Response {
	f, err := r.Validate[actions.ArtistChanges]()
	if err != nil {
		return web.Fail(err)
	}
	id, err = actions.SaveArtist(r, id, f)
	if err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect(fmt.Sprintf("/admin/artists/%d/edit", id)).With("status", "Artis disimpan.")
}
