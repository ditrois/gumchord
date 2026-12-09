package publications

import (
	"app/actions"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strconv"
	"time"
)

func Index(r *web.Request) *web.Response {
	state, err := actions.PublicationState(r)
	if err != nil {
		return web.Fail(err)
	}
	history, err := actions.PublicationHistory(r)
	if err != nil {
		return web.Fail(err)
	}
	blocked, err := actions.PublicationBlocks(r)
	if err != nil {
		return web.Fail(err)
	}
	today := date.Now(r).In(actions.PublicationZone).Format("2006-01-02")
	checked := "Belum ada pemeriksaan server"
	if state.LastCheckedAt > 0 {
		checked = time.Unix(state.LastCheckedAt, 0).In(actions.PublicationZone).Format("02 Jan 15:04:05 WITA")
	}
	count := 0
	target, err := db.SelectOne[int](r, "select coalesce((select target from publication_days where day=?),0)", today)
	if err != nil {
		return web.Fail(err)
	}
	for _, slot := range history {
		if slot.Day == today && slot.Status == "published" {
			count++
		}
	}
	return web.View("admin.publications", struct {
		Title, Active, Today, Checked string
		State                         actions.PublicationSettings
		History                       []actions.PublicationSlot
		Blocked                       []actions.PublicationBlock
		Count                         int
		Target                        int
	}{"Jadwal terbit — GumChord", "publications", today, checked, state, history, blocked, count, target})
}

func Update(r *web.Request) *web.Response {
	f, err := r.Bind[struct {
		Enabled string `json:"enabled"`
	}]()
	if err != nil || (f.Enabled != "0" && f.Enabled != "1") {
		return web.Abort(400)
	}
	enabled, _ := strconv.ParseBool(f.Enabled)
	if err := actions.SetPublicationsEnabled(r, enabled); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/admin/publications").With("status", "Pengaturan jadwal terbit disimpan.")
}
