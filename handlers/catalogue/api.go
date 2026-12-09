package catalogue

import (
	"app/models"
	"app/support/chords"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type APIArtistCard struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	SongCount int    `json:"song_count"`
}

type APIArtistRef struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type APISongCard struct {
	Language   string         `json:"language"`
	ID         int64          `json:"id"`
	Title      string         `json:"title"`
	Slug       string         `json:"slug"`
	MusicalKey string         `json:"musical_key"`
	Genre      string         `json:"genre"`
	Difficulty string         `json:"difficulty"`
	Featured   bool           `json:"featured"`
	Artist     APIArtistRef   `json:"artist"`
	Artists    []APIArtistRef `json:"artists"`
	URL        string         `json:"url"`
}

type APISegment struct {
	Chord string `json:"chord"`
	Text  string `json:"text"`
}

type APILine struct {
	Label        string       `json:"label"`
	Instrumental bool         `json:"instrumental"`
	Segments     []APISegment `json:"segments"`
}

type APISongDetail struct {
	APISongCard
	Lines        []APILine `json:"lines"`
	Summary      string    `json:"summary"`
	Background   string    `json:"background"`
	PlayingNotes string    `json:"playing_notes"`
	Credits      string    `json:"credits"`
	RightsNote   string    `json:"rights_note"`
	SourceURL    string    `json:"source_url"`
	DemoURL      string    `json:"demo_url"`
	Reviewer     string    `json:"reviewer"`
	ReviewedOn   string    `json:"reviewed_on"`
	ReleaseYear  int       `json:"release_year"`
	BPM          int       `json:"bpm"`
	Capo         int       `json:"capo"`
}

type apiMeta struct {
	Page     int  `json:"page"`
	PerPage  int  `json:"per_page"`
	Total    int  `json:"total"`
	LastPage int  `json:"last_page"`
	HasMore  bool `json:"has_more"`
}

var apiSlug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func apiQuery(r *web.Request) (models.Filters, bool) {
	v := r.URL.Query()
	f := models.Filters{Query: strings.TrimSpace(v.Get("q")), Genre: v.Get("genre"), Language: v.Get("language"), Artist: v.Get("artist"), Page: 1}
	if raw := v.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			return f, false
		}
		f.Page = n
	}
	valid := (f.Language == "" || models.ValidLanguage(f.Language)) && utf8.ValidString(f.Query) && utf8.RuneCountInString(f.Query) <= 120 &&
		(f.Genre == "" || f.Genre == "Pop" || f.Genre == "Akustik" || f.Genre == "Folk") &&
		(f.Artist == "" || (len(f.Artist) <= 180 && apiSlug.MatchString(f.Artist)))
	for key, values := range v {
		if len(values) != 1 || (key != "language" && key != "q" && key != "genre" && key != "artist" && key != "page") {
			valid = false
		}
	}
	return f, valid
}

func apiPage(page, total int) apiMeta {
	return apiMeta{Page: page, PerPage: 24, Total: total, LastPage: max(1, (total+23)/24), HasMore: page*24 < total}
}

func apiCard(r *web.Request, s models.SongCard) APISongCard {
	artists := []APIArtistRef{}
	for _, a := range s.Artists {
		artists = append(artists, APIArtistRef{Name: a.Name, Slug: a.Slug})
	}
	primary := APIArtistRef{Name: s.ArtistName, Slug: s.ArtistSlug}
	if len(artists) > 0 {
		primary = artists[0]
	}
	return APISongCard{Language: s.Language, ID: s.ID, Title: s.Title, Slug: s.Slug, MusicalKey: s.MusicalKey, Genre: s.Genre, Difficulty: s.Difficulty, Featured: s.Featured,
		Artist: primary, Artists: artists, URL: strings.TrimRight(config.From(r).App.URL, "/") + "/chord/" + url.PathEscape(s.Slug)}
}

func APISongs(r *web.Request) *web.Response {
	f, valid := apiQuery(r)
	if !valid {
		return web.Abort(400)
	}
	if f.Artist != "" {
		target, err := models.ArtistRedirect(r, f.Artist)
		if err != nil {
			return web.Fail(err)
		}
		if target != "" {
			q := r.URL.Query()
			q.Set("artist", target)
			return web.Redirect("/api/v1/songs?" + q.Encode()).WithStatus(301)
		}
	}
	rows, total, err := models.Songs(r, f)
	if err != nil {
		return web.Fail(err)
	}
	items := make([]APISongCard, 0, len(rows))
	for _, s := range rows {
		items = append(items, apiCard(r, s))
	}
	return web.JSON(map[string]any{"data": items, "meta": apiPage(f.Page, total)})
}

func APISong(r *web.Request) *web.Response {
	slug := r.PathValue("song")
	if len(slug) > 180 || !apiSlug.MatchString(slug) {
		return web.Abort(404)
	}
	s, err := models.SongBySlug(r, slug)
	if err != nil {
		return web.Fail(err)
	}
	card := apiCard(r, models.SongCard{Artists: s.Artists, Language: s.Language, ID: s.ID, Title: s.Title, Slug: s.Slug, MusicalKey: s.MusicalKey, Genre: s.Genre, Difficulty: s.Difficulty, Featured: s.Featured, ArtistName: s.ArtistName, ArtistSlug: s.ArtistSlug})
	lines := []APILine{}
	for _, l := range chords.Parse(s.Chordpro) {
		segments := make([]APISegment, 0, len(l.Segments))
		for _, seg := range l.Segments {
			segments = append(segments, APISegment{Chord: seg.Chord, Text: seg.Text})
		}
		lines = append(lines, APILine{Label: l.Label, Instrumental: l.Instrumental, Segments: segments})
	}
	return web.JSON(map[string]any{"data": APISongDetail{APISongCard: card, Lines: lines, Summary: s.Summary, Background: s.Background, PlayingNotes: s.PlayingNotes, Credits: s.Credits, RightsNote: s.RightsNote, SourceURL: s.SourceURL, DemoURL: s.DemoURL, Reviewer: s.Reviewer, ReviewedOn: s.ReviewedOn, ReleaseYear: s.ReleaseYear, BPM: s.BPM, Capo: s.Capo}})
}

func APIArtists(r *web.Request) *web.Response {
	f, valid := apiQuery(r)
	if !valid || f.Genre != "" || f.Artist != "" || f.Language != "" {
		return web.Abort(400)
	}
	q := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Query) + "%"
	where := ` where ` + models.PublishedArtistExists + ` and (a.name like ? escape '\' or a.aliases like ? escape '\')`
	total, err := db.SelectOne[int](r, "select count(*) from artists a"+where, q, q)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[APIArtistCard](r, "select a.id,a.name,a.slug,"+models.PublishedArtistCount+" as song_count from artists a"+where+" order by a.name collate nocase,a.id limit ? offset ?", q, q, 24, (f.Page-1)*24)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []APIArtistCard{}
	}
	return web.JSON(map[string]any{"data": rows, "meta": apiPage(f.Page, total)})
}

func APIArtist(r *web.Request) *web.Response {
	slug := r.PathValue("artist")
	target, err := models.ArtistRedirect(r, slug)
	if err != nil {
		return web.Fail(err)
	}
	if target != "" {
		return web.Redirect("/api/v1/artists/" + target).WithStatus(301)
	}
	if len(slug) > 180 || !apiSlug.MatchString(slug) {
		return web.Abort(404)
	}
	type profile struct {
		APIArtistCard
		Summary     string `json:"summary"`
		Biography   string `json:"biography"`
		Influences  string `json:"influences"`
		Discography string `json:"discography"`
		OfficialURL string `json:"official_url"`
	}
	a, err := db.SelectOne[profile](r, "select a.id,a.name,a.slug,a.summary,a.biography,a.influences,a.discography,a.official_url,"+models.PublishedArtistCount+" as song_count from artists a where a.slug=? and "+models.PublishedArtistExists, slug)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": a})
}
