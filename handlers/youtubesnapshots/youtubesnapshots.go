package youtubesnapshots

import (
	"app/actions"
	"app/handlers/admin"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"time"
)

type Snapshot struct {
	ID                                                  int64
	YouTubeURL                                          string `db:"youtube_url"`
	ViewsDisplay, CapturedOn, PublishedOn, PublishedAge string
	Approximate                                         bool
	AgeDays                                             string `db:"-"`
}

type Page struct {
	admin.Page
	Snapshots []Snapshot
	Today     string
}

func Index(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Abort(404)
	}
	song, err := db.SelectOne[admin.SongRow](r, "select s.*,a.name as artist_name from songs s join artists a on a.id=s.artist_id where s.id=?", id)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[Snapshot](r, "select * from youtube_snapshots where song_id=? order by captured_on desc,id desc limit 100", id)
	if err != nil {
		return web.Fail(err)
	}
	for i := range rows {
		rows[i].AgeDays = actions.VideoAgeDays(rows[i].PublishedOn, rows[i].CapturedOn)
	}
	return web.View("admin.youtubesnapshots", Page{Page: admin.Page{Title: "Data YouTube — GumChord", Active: "backlog", Song: song}, Snapshots: rows, Today: date.Now(r).In(time.FixedZone("WITA", 8*60*60)).Format(time.DateOnly)})
}

func Store(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Abort(404)
	}
	f, err := r.Validate[actions.YouTubeSnapshotInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err = actions.RecordYouTubeSnapshot(r, id, f); err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect(fmt.Sprintf("/admin/songs/%d/youtube-snapshots", id)).With("status", "Data YouTube dicatat. Riwayat sebelumnya tetap tersimpan.")
}
