package publications

import (
	"app/actions"
	"app/handlers/admin"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strconv"
	"time"
)

func Index(r *web.Request) *web.Response {
	_, _, page, ok := admin.Filters(r)
	if !ok {
		return web.Abort(400)
	}
	state, err := actions.PublicationState(r)
	if err != nil {
		return web.Fail(err)
	}
	history, err := actions.PublicationHistory(r)
	if err != nil {
		return web.Fail(err)
	}
	blocked, total, err := actions.PublicationBlocksPage(r, page)
	if err != nil {
		return web.Fail(err)
	}
	local := date.Now(r).In(actions.PublicationZone)
	today := local.Format(time.DateOnly)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, actions.PublicationZone)
	checked := "Belum ada pemeriksaan server"
	if state.LastCheckedAt > 0 {
		checked = time.Unix(state.LastCheckedAt, 0).In(actions.PublicationZone).Format("02 Jan 15:04:05 WITA")
	}
	stats, err := db.SelectOne[struct{ Count, Target, Scheduled int }](r, "select (select count(*) from publication_slots where status='published' and published_at>=? and published_at<?) as count,coalesce((select target from publication_days where day=?),0) as target,(select count(*) from publication_slots where day=? and status in ('pending','published')) as scheduled", start.Unix(), start.AddDate(0, 0, 1).Unix(), today, today)
	if err != nil {
		return web.Fail(err)
	}
	p := admin.Page{Title: "Jadwal terbit — GumChord", Active: "publications", Total: total}
	admin.PageLinks(&p, "/admin/publications", page)
	return web.View("admin.publications", struct {
		admin.Page
		Today, Checked string
		Examined       int
		State          actions.PublicationSettings
		History        []actions.PublicationSlot
		Blocked        []actions.PublicationBlock
		Count          int
		Target         int
		Scheduled      int
	}{p, today, checked, min(24, max(0, total-(page-1)*24)), state, history, blocked, stats.Count, stats.Target, stats.Scheduled})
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
