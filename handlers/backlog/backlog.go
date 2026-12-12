package backlog

import (
	"app/actions"
	"app/handlers/admin"
	"app/models"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strings"
	"time"
)

func Index(r *web.Request) *web.Response {
	q, _, page, ok := admin.Filters(r)
	if !ok {
		return web.Abort(400)
	}
	sort := r.URL.Query().Get("sort")
	order := "s.created_at desc,s.id desc"
	switch sort {
	case "", "recent":
	case "views":
		order = "coalesce(y.views,-1) desc,s.id desc"
	default:
		return web.Abort(400)
	}
	stage := r.URL.Query().Get("stage")
	where := "where s.in_backlog=1"
	switch stage {
	case "", "active":
		stage = "active"
		where += " and s.status in ('draft','ready')"
	case "pending":
		where += " and s.status='draft' and trim(s.chordpro)=''"
	case "working":
		where += " and s.status='draft' and trim(s.chordpro)<>''"
	case "ready":
		where += " and s.status='ready'"
	case "published":
		where += " and s.status='published'"
	case "all":
	default:
		return web.Abort(400)
	}
	chordReference := r.URL.Query().Get("chord_reference")
	switch chordReference {
	case "":
	case "with":
		where += " and trim(s.chord_reference_url, char(9,10,11,12,13,32))<>''"
	case "without":
		where += " and trim(s.chord_reference_url, char(9,10,11,12,13,32))=''"
	default:
		return web.Abort(400)
	}
	args := []any{}
	if q != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		where += ` and (s.title like ? escape '\' or ` + models.ArtistNames + ` like ? escape '\')`
		args = append(args, pattern, pattern)
	}
	from := " from songs s join artists a on a.id=s.artist_id "
	total, err := db.SelectOne[int](r, "select count(*)"+from+where, args...)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[admin.SongRow](r, "select s.id,s.title,s.status,s.slug,s.youtube_url,s.chordpro,s.chord_reference_url,"+models.ArtistNames+" as artist_name,coalesce(y.views,0) as youtube_views,coalesce(y.views_display,'') as youtube_views_display,coalesce(y.approximate,0) as youtube_approximate,coalesce(y.captured_on,'') as youtube_captured_on,coalesce(y.published_on,'') as youtube_published_on,coalesce(y.published_age,'') as youtube_published_age"+from+" left join youtube_snapshots y on y.id=(select z.id from youtube_snapshots z where z.song_id=s.id and z.youtube_url=s.youtube_url order by z.captured_on desc,z.id desc limit 1) "+where+" order by "+order+" limit ? offset ?", append(args, 24, (page-1)*24)...)
	if err != nil {
		return web.Fail(err)
	}
	for i := range rows {
		rows[i].YouTubeAgeDays = actions.VideoAgeDays(rows[i].YouTubePublishedOn, rows[i].YouTubeCapturedOn)
		rows[i].BacklogStage = "Belum ada chord"
		if rows[i].Status == "published" {
			rows[i].BacklogStage = "Terbit"
		} else if rows[i].Status == "ready" {
			rows[i].BacklogStage = "Ready to Publish"
		} else if strings.TrimSpace(rows[i].Chordpro) != "" {
			rows[i].BacklogStage = "Dikerjakan"
		}
	}
	artists, err := db.Select[admin.ArtistRow](r, "select a.id,a.name from artists a where not exists(select 1 from artist_redirects r where r.old_slug=a.slug) order by a.name collate nocase,a.id")
	if err != nil {
		return web.Fail(err)
	}
	p := admin.Page{Title: "Antrean lagu — GumChord", Active: "backlog", Query: q, Stage: stage, Songs: rows, Artists: artists, Total: total, Sort: sort, ChordReference: chordReference, Today: date.Now(r).In(time.FixedZone("WITA", 8*60*60)).Format(time.DateOnly)}
	admin.PageLinks(&p, "/admin/backlog", page)
	return admin.Render("backlog", p)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[actions.BacklogInput]()
	if err != nil {
		return web.Fail(err)
	}
	id, added, err := actions.AddBacklogSong(r, f)
	if err != nil {
		return admin.SaveError(err)
	}
	if !added {
		return web.Redirect(fmt.Sprintf("/admin/songs/%d/edit", id)).With("status", "Lagu ini sudah ada. Isian yang tersimpan tidak diubah; lanjutkan melalui editor ini.")
	}
	return web.Redirect("/admin/backlog").With("status", "Lagu masuk antrean. Chord dan detail bisa dilengkapi nanti.")
}
