package comments

import (
	"app/models"
	"app/services"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"strconv"
)

type Input struct {
	Body   string `json:"body"`
	Parent int64  `json:"parent"`
}

func (f *Input) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Min(2), rule.Max(2000)), rule.Field(&f.Parent, rule.Min(0)))
}

type Comment struct {
	ID, ParentID          int64
	Name, Body, CreatedAt string
	Replies               []Comment
}
type Page struct {
	LoginEnabled bool
	Studio       bool
	Song         models.Song
	Name         string
	Comments     []Comment
	More         bool
}

func Index(r *web.Request) *web.Response {
	song, err := models.SongBySlug(r, r.PathValue("song"))
	if err != nil {
		return web.Fail(err)
	}
	svc := services.From(r)
	p := Page{Song: song, LoginEnabled: svc.GoogleID != "" && svc.GoogleSecret != ""}
	if user := models.CurrentUser(r); user != nil {
		p.Studio = user.IsAdmin || user.CanSubmitChords
		p.Name, _ = db.SelectOne[string](r, "select u.name from users u join visitors v on v.id=u.id where u.id=?", user.ID)
	}
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			return web.Abort(400)
		}
	}
	rows, err := db.Select[Comment](r, `select c.id,coalesce(c.parent_id,0) as parent_id,c.body,c.created_at,v.name from comments c join users v on v.id=c.visitor_id where c.song_id=? and c.parent_id is null and (?=0 or c.id<?) order by c.id desc limit 21`, song.ID, before, before)
	if err != nil {
		return web.Fail(err)
	}
	p.More = len(rows) > 20
	if p.More {
		rows = rows[:20]
	}
	for i := range rows {
		rows[i].Replies, err = db.Select[Comment](r, `select c.id,coalesce(c.parent_id,0) as parent_id,c.body,c.created_at,v.name from comments c join users v on v.id=c.visitor_id where c.song_id=? and c.parent_id=? order by c.id limit 100`, song.ID, rows[i].ID)
		if err != nil {
			return web.Fail(err)
		}
	}
	p.Comments = rows
	return web.View("comments", p)
}
func Store(r *web.Request) *web.Response {
	id := models.CurrentUser(r).ID
	song, err := models.SongBySlug(r, r.PathValue("song"))
	if err != nil {
		return web.Fail(err)
	}
	f, err := r.Validate[Input]()
	if err != nil {
		return web.Fail(err)
	}
	var parent any
	if f.Parent != 0 {
		if _, err = db.SelectOne[int64](r, "select id from comments where id=? and song_id=? and parent_id is null", f.Parent, song.ID); err != nil {
			return web.Abort(422)
		}

		parent = f.Parent
	}
	result, err := db.Exec(r, "insert into comments(song_id,visitor_id,parent_id,body,created_at) select ?,?,?,?,? where ? is null or (select count(*) from comments where parent_id=?)<100", song.ID, id, parent, f.Body, date.Now(r).UTC().Format("2006-01-02 15:04:05"), parent, parent)
	if err != nil {
		return web.Fail(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return web.Fail(err)
	}
	if count == 0 {
		return web.Invalid("body", "Batas balasan tercapai. Buat komentar baru.")
	}
	return web.Redirect("/chord/" + song.Slug + "/komentar")
}
