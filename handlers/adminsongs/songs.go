package adminsongs

import (
	"app/actions"
	"app/handlers/admin"
	"app/models"
	"app/support/references"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strings"
)

func Index(r *web.Request) *web.Response {
	q, status, page, ok := admin.Filters(r)
	if !ok {
		return web.Abort(400)
	}
	where := "where 1=1"
	args := []any{}
	if q != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		where += ` and (s.title like ? escape '\' or ` + models.ArtistNames + ` like ? escape '\')`
		args = append(args, pattern, pattern)
	}
	if status != "" {
		where += " and s.status=?"
		args = append(args, status)
	}
	total, err := db.SelectOne[int](r, "select count(*) from songs s join artists a on a.id=s.artist_id "+where, args...)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[admin.SongRow](r, "select s.id,s.title,s.slug,s.status,s.musical_key,"+models.ArtistNames+" as artist_name from songs s join artists a on a.id=s.artist_id "+where+" order by s.updated_at desc,s.id desc limit ? offset ?", append(args, 24, (page-1)*24)...)
	if err != nil {
		return web.Fail(err)
	}
	p := admin.Page{Title: "Kelola lagu — GumChord", Active: "songs", Songs: rows, Query: q, Status: status, Total: total}
	admin.PageLinks(&p, "/admin/songs", page)
	return admin.Render("songs", p)
}
func Create(r *web.Request) *web.Response {
	return editor(r, admin.SongRow{MusicalKey: "C", Difficulty: "Pemula", Status: "draft"}, false)
}
func Edit(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	song, err := db.SelectOne[admin.SongRow](r, "select * from songs where id=?", id)
	if err != nil {
		return web.Fail(err)
	}
	return editor(r, song, true)
}
func editor(r *web.Request, song admin.SongRow, editing bool) *web.Response {
	artists, err := db.Select[admin.ArtistRow](r, "select a.id,a.name,a.slug from artists a where not exists(select 1 from artist_redirects r where r.old_slug=a.slug) order by a.name collate nocase,a.id")
	if err != nil {
		return web.Fail(err)
	}
	song.CollaboratorIDs, err = models.CollaboratorIDs(r, song.ID)
	if err != nil {
		return web.Fail(err)
	}
	choices, err := models.PracticeSongChoices(r, song.ID)
	if err != nil {
		return web.Fail(err)
	}
	links, err := models.SongPracticeLinks(r, song.ID, false)
	if err != nil {
		return web.Fail(err)
	}
	slots := [2]models.SongPracticeLink{{Position: 1}, {Position: 2}}
	for _, link := range links {
		slots[link.Position-1] = link
	}
	action := "/admin/songs"
	heading := "Tambah lagu"
	if editing {
		action = fmt.Sprintf("/admin/songs/%d", song.ID)
		heading = "Edit lagu"
	}
	changes := actions.SongChanges{Summary: song.Summary, Background: song.Background, PlayingNotes: song.PlayingNotes, Credits: song.Credits, RightsNote: song.RightsNote}
	fields := make(map[string]actions.EditorialField)
	for _, field := range changes.EditorialFields() {
		fields[field.Name] = field
	}
	return admin.Render("songform", admin.Page{Title: heading + " — GumChord", Heading: heading, Active: "songs", Song: song, Artists: artists, Editing: editing, FormAction: action, ResearchReferences: references.Parse(song.ResearchNotes), EditorialFields: fields, PracticeChoices: choices, PracticeSlots: slots})
}
func Store(r *web.Request) *web.Response { return save(r, 0) }
func Update(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	if _, err = db.SelectOne[int64](r, "select id from songs where id=?", id); err != nil {
		return web.Fail(err)
	}
	return save(r, id)
}
func save(r *web.Request, id int64) *web.Response {
	form, err := r.Validate[actions.SongChanges]()
	if err != nil {
		return web.Fail(err)
	}
	id, err = actions.SaveSong(r, id, form)
	if err != nil {
		return admin.SaveError(err)
	}
	message := "Draft disimpan."
	if form.Status == "published" {
		message = "Lagu diterbitkan."
	} else if form.Status == "ready" {
		message = "Ready to Publish disimpan. Lagu tetap privat sampai jadwal aktif atau tindakan manual menerbitkannya."
	}
	return web.Redirect(fmt.Sprintf("/admin/songs/%d/edit", id)).With("status", message)
}
