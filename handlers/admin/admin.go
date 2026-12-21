package admin

import (
	"app/actions"
	"app/models"
	"app/support/references"
	"errors"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Page struct {
	EditorialFields                                       map[string]actions.EditorialField
	PracticeChoices                                       []models.PracticeSongChoice
	PracticeSlots                                         [2]models.SongPracticeLink
	ResearchReferences                                    []references.Part
	Reports                                               []models.Report
	Report                                                models.Report
	Title, Active, Heading, Query, Status, Previous, Next string
	Songs                                                 []SongRow
	Artists                                               []ArtistRow
	Song                                                  SongRow
	Artist                                                ArtistRow
	Total                                                 int
	FormAction                                            string
	Editing                                               bool
	Stage                                                 string
	Sort                                                  string
	ChordReference                                        string
	Today                                                 string
}
type SongRow struct {
	models.SongGuidance
	ResearchNotes                                                                        string
	ChordReferenceURL                                                                    string
	CollaboratorIDs                                                                      []int64 `db:"-"`
	Language                                                                             string
	ID, ArtistID                                                                         int64
	Title, Slug, MusicalKey, Genre, Difficulty, Chordpro, RightsNote, Status, ArtistName string
	Featured                                                                             bool
	Revision                                                                             int
	Summary                                                                              string
	Background                                                                           string
	PlayingNotes                                                                         string
	Credits                                                                              string
	SourceURL                                                                            string
	YouTubeURL                                                                           string `db:"youtube_url"`
	InBacklog                                                                            bool
	BacklogStage                                                                         string `db:"-"`
	YouTubeViews                                                                         int64  `db:"youtube_views"`
	YouTubeViewsDisplay                                                                  string `db:"youtube_views_display"`
	YouTubeCapturedOn                                                                    string `db:"youtube_captured_on"`
	YouTubePublishedOn                                                                   string `db:"youtube_published_on"`
	YouTubePublishedAge                                                                  string `db:"youtube_published_age"`
	YouTubeApproximate                                                                   bool   `db:"youtube_approximate"`
	YouTubeAgeDays                                                                       string `db:"-"`
	DemoURL                                                                              string
	Reviewer                                                                             string
	ReviewedOn                                                                           string
	ReleaseYear                                                                          int
	BPM                                                                                  int
	Capo                                                                                 int
}
type ArtistRow struct {
	SingleIdentity      bool
	ID                  int64
	Name, Slug          string
	Revision, SongCount int
	Summary             string
	Biography           string
	Influences          string
	Discography         string
	OfficialURL         string
	SourceNotes         string
	Aliases             string
}

func Render(name string, p Page) *web.Response { return web.View("admin."+name, p) }
func Index(r *web.Request) *web.Response       { return web.Redirect("/admin/songs") }
func Filters(r *web.Request) (string, string, int, bool) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := r.URL.Query().Get("status")
	page := 1
	if len([]rune(q)) > 120 || status != "" && !models.ValidSongStatus(status) {
		return "", "", 0, false
	}
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			return "", "", 0, false
		}
		page = n
	}
	return q, status, page, true
}
func PageLinks(p *Page, path string, page int) {
	link := func(n int) string {
		v := url.Values{}
		if p.Query != "" {
			v.Set("q", p.Query)
		}
		if p.Status != "" {
			v.Set("status", p.Status)
		}
		if p.Stage != "" {
			v.Set("stage", p.Stage)
		}
		if p.Sort != "" {
			v.Set("sort", p.Sort)
		}
		if p.ChordReference != "" {
			v.Set("chord_reference", p.ChordReference)
		}
		v.Set("page", strconv.Itoa(n))
		return path + "?" + v.Encode()
	}
	if page > 1 {
		p.Previous = link(page - 1)
	}
	if page*24 < p.Total {
		p.Next = link(page + 1)
	}
}
func SaveError(err error) *web.Response {
	var invalid *actions.EditorValidationError
	if errors.As(err, &invalid) {
		return web.InvalidErrors(invalid.Fields)
	}
	if errors.Is(err, actions.ErrEditConflict) {
		return web.Invalid("revision", "Data ini sudah diubah di tempat lain. Salin perubahanmu sebelum memuat ulang halaman.")
	}
	if db.FailureOf(err) == db.UniqueViolation {
		var query *db.QueryError
		if errors.As(err, &query) && strings.Contains(query.Unwrap().Error(), "songs.youtube_url") {
			return web.Invalid("youtube_url", "Lagu dengan artis dan video ini sudah ada di antrean.")
		}
		return web.Invalid("slug", "Slug sudah digunakan. Pilih slug lain.")
	}
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("artist_id", "Artis tidak tersedia. Pilih artis yang masih ada.")
	}
	return web.Fail(err)
}
func PathID(r *web.Request, name string) (int64, error) {
	id, err := r.PathInt(name)
	if err != nil || id <= 0 {
		return 0, &db.NotFoundError{}
	}
	return id, nil
}
func NotFound(*web.Request) *web.Response { return web.Abort(http.StatusNotFound) }
