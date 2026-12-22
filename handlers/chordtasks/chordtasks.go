package chordtasks

import (
	"app/actions"
	"app/handlers/admin"
	"app/models"
	"app/support/references"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"strconv"
)

type row struct {
	ID, RawID, Views              int64
	DismissedAt                   int64
	Dismissed                     bool
	Revision                      int
	Title, ArtistName, YouTubeURL string
	ResearchNotes                 string
	References                    []references.Part `db:"-"`
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.SubmitChords()); err != nil {
		return web.Fail(err)
	}
	_, _, page, ok := admin.Filters(r)
	if !ok {
		return web.Abort(400)
	}
	where := `where s.in_backlog=1 and s.status='draft' and trim(s.chordpro)='' and trim(s.chord_reference_url)=''`
	args := []any{}
	showDeleted := r.URL.Query().Get("show") == "deleted"
	if showDeleted {
		where = `where s.in_backlog=1 and exists(select 1 from chord_task_dismissals d where d.song_id=s.id and d.restored_at=0)`
	} else {
		where += ` and not exists(select 1 from chord_task_dismissals d where d.song_id=s.id and d.restored_at=0)`
	}
	var taskID int64
	if task := r.URL.Query().Get("task"); task != "" {
		id, err := strconv.ParseInt(task, 10, 64)
		if err != nil || id < 1 {
			return web.Abort(400)
		}
		where += " and exists(select 1 from chord_task_songs t join chord_tasks b on b.id=t.task_id where b.kind='prema' and b.id=? and t.song_id=s.id)"
		args = append(args, id)
		taskID = id
	} else {
		where += " and not exists(select 1 from raw_chords rc where rc.song_id=s.id)"
	}
	from := ` from songs s join artists a on a.id=s.artist_id `
	total, err := db.SelectOne[int](r, "select count(*)"+from+where, args...)
	if err != nil {
		return web.Fail(err)
	}
	views := `coalesce((select y.views from youtube_snapshots y where y.song_id=s.id and y.youtube_url=s.youtube_url order by y.captured_on desc,y.id desc limit 1),-1)`
	rows, err := db.Select[row](r, `select s.id,s.title,s.revision,s.youtube_url,s.research_notes,`+models.ArtistNames+` as artist_name,`+views+` as views,coalesce((select max(rc.id) from raw_chords rc where rc.song_id=s.id),0) as raw_id,exists(select 1 from chord_task_dismissals d where d.song_id=s.id and d.restored_at=0) as dismissed,coalesce((select max(d.dismissed_at) from chord_task_dismissals d where d.song_id=s.id and d.restored_at=0),0) as dismissed_at`+from+where+" order by views desc,s.id limit ? offset ?", append(args, 24, (page-1)*24)...)
	if err != nil {
		return web.Fail(err)
	}
	for i := range rows {
		rows[i].References = references.Parse(rows[i].ResearchNotes)
	}
	p := admin.Page{Title: "Tugas buat chord — GumChord", Active: "chordtasks", Total: total}
	admin.PageLinks(&p, "/tugas-buat-chord", page)
	if showDeleted {
		p.Previous = addQuery(p.Previous, "show", "deleted")
		p.Next = addQuery(p.Next, "show", "deleted")
		p.Title = "Lagu dikeluarkan dari tugas — GumChord"
	}
	if task := r.URL.Query().Get("task"); task != "" {
		p.Next = addQuery(p.Next, "task", task)
		p.Previous = addQuery(p.Previous, "task", task)
	}
	return web.View("admin.chordtasks", struct {
		admin.Page
		Queue       []row
		TaskID      int64
		ShowDeleted bool
	}{p, rows, taskID, showDeleted})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.SubmitChords()); err != nil {
		return web.Fail(err)
	}
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	f, err := r.Validate[actions.ChordTaskInput]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.SubmitChordTask(r, id, f); err != nil {
		return admin.SaveError(err)
	}
	path := "/tugas-buat-chord"
	if f.TaskID > 0 {
		path += fmt.Sprintf("?task=%d", f.TaskID)
	}
	status := "Chord dan lirik mentah tersimpan. Lagu tetap Draft dan masuk antrean review Jyo."
	if f.Body == "" {
		status = "Referensi chord tersimpan. Lagu tetap Draft dan tidak dihapus dari katalog."
	}
	return web.Redirect(path).With("status", status)
}

type dismissInput struct {
	Revision int   `json:"revision"`
	TaskID   int64 `json:"task_id"`
}

func (f *dismissInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Revision, rule.Min(1)), rule.Field(&f.TaskID, rule.Min(0)))
}

func Dismiss(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.SubmitChords()); err != nil {
		return web.Fail(err)
	}
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	f, err := r.Validate[dismissInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.DismissChordTaskSong(r, id, f.TaskID, f.Revision); err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect("/tugas-buat-chord").With("status", "Lagu dikeluarkan dari antrean tugas. Data dan riwayat lagu tetap tersimpan.")
}

func Restore(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.SubmitChords()); err != nil {
		return web.Fail(err)
	}
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RestoreChordTaskSong(r, id); err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect("/tugas-buat-chord?show=deleted").With("status", "Pengeluaran tugas dibatalkan. Lagu dan seluruh riwayatnya tetap utuh.")
}

func addQuery(path, key, value string) string {
	if path == "" || value == "" {
		return path
	}
	separator := "?"
	for _, character := range path {
		if character == '?' {
			separator = "&"
			break
		}
	}
	return path + separator + key + "=" + value
}

func ReviewIndex(r *web.Request) *web.Response {
	_, _, page, ok := admin.Filters(r)
	if !ok {
		return web.Abort(400)
	}
	where := ` from songs s join artists a on a.id=s.artist_id join raw_chords rc on rc.id=(select max(x.id) from raw_chords x where x.song_id=s.id) where s.status='draft'`
	total, err := db.SelectOne[int](r, "select count(*)"+where)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[struct {
		ID, RawID         int64
		Title, ArtistName string
		Reviewed          bool
	}](r, `select s.id,s.title,`+models.ArtistNames+` as artist_name,rc.id as raw_id,exists(select 1 from raw_chord_reviews v where v.raw_id=rc.id) as reviewed`+where+` order by coalesce((select y.views from youtube_snapshots y where y.song_id=s.id and y.youtube_url=s.youtube_url order by y.captured_on desc,y.id desc limit 1),-1) desc,s.id limit ? offset ?`, 24, (page-1)*24)
	if err != nil {
		return web.Fail(err)
	}
	p := admin.Page{Title: "Tugas review chord — GumChord", Active: "chordreviews", Total: total}
	admin.PageLinks(&p, "/admin/chord-review", page)
	return web.View("admin.chordreviews", struct {
		admin.Page
		Queue any
	}{p, rows})
}

func ReviewShow(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	song, err := db.SelectOne[admin.SongRow](r, "select * from songs where id=?", id)
	if err != nil {
		return web.Fail(err)
	}
	raw, err := actions.LatestRawChord(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if raw.ID == 0 {
		return web.Abort(404)
	}
	return web.View("admin.rawchord", struct {
		admin.Page
		Raw actions.RawChord
	}{admin.Page{Title: "Review bahan mentah — GumChord", Active: "chordreviews", Song: song}, raw})
}

func ReviewStore(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "song")
	if err != nil {
		return web.Fail(err)
	}
	f, err := r.Bind[struct {
		RawID    int64 `json:"raw_id"`
		Revision int   `json:"revision"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ReviewRawChord(r, id, f.RawID, f.Revision); err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect(fmt.Sprintf("/admin/songs/%d/edit", id)).With("status", "Review bahan mentah dicatat. Lengkapi editorial dan sumber sebelum menandai Ready.")
}
