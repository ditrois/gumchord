package models

import (
	"context"
	"go.laravel.com/db"
	"strings"
	"unicode/utf8"
)

type Artist struct {
	SingleIdentity bool   `json:"single_identity"`
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	SongCount      int    `json:"song_count" db:"-"`
	Initial        string `json:"initial" db:"-"`
	Summary        string `json:"summary"`
	Biography      string `json:"biography"`
	Influences     string `json:"influences"`
	Discography    string `json:"discography"`
	OfficialURL    string `json:"official_url"`
	SourceNotes    string `json:"source_notes"`
	Aliases        string `json:"aliases"`
}

type Song struct {
	Artists      []ArtistCredit `json:"artists" db:"-"`
	Language     string         `json:"language"`
	ID           int64          `json:"id"`
	ArtistID     int64          `json:"artist_id"`
	Title        string         `json:"title"`
	Slug         string         `json:"slug"`
	MusicalKey   string         `json:"musical_key"`
	Genre        string         `json:"genre"`
	Difficulty   string         `json:"difficulty"`
	Chordpro     string         `json:"chordpro"`
	RightsNote   string         `json:"rights_note"`
	Status       string         `json:"status"`
	Featured     bool           `json:"featured"`
	ArtistName   string         `json:"artist_name" db:"-"`
	ArtistSlug   string         `json:"artist_slug" db:"-"`
	Summary      string         `json:"summary"`
	Background   string         `json:"background"`
	PlayingNotes string         `json:"playing_notes"`
	Credits      string         `json:"credits"`
	SourceURL    string         `json:"source_url"`
	DemoURL      string         `json:"demo_url"`
	Reviewer     string         `json:"reviewer"`
	ReviewedOn   string         `json:"reviewed_on"`
	ReleaseYear  int            `json:"release_year"`
	BPM          int            `json:"bpm"`
	Capo         int            `json:"capo"`
	SongGuidance
}

type SongCard struct {
	Artists    []ArtistCredit `db:"-"`
	Language   string
	ID         int64
	Title      string
	Slug       string
	MusicalKey string
	Genre      string
	Difficulty string
	ArtistName string
	ArtistSlug string
	Featured   bool
}

type Filters struct {
	Query, Genre, Artist, Language string
	Page                           int
	FeaturedFirst                  bool
}

const cardColumns = "s.language,s.id,s.title,s.slug,s.musical_key,s.genre,s.difficulty,s.featured," + ArtistNames + " as artist_name,a.slug as artist_slug"

func Songs(ctx context.Context, f Filters) ([]SongCard, int, error) {
	cards, total, _, err := SearchSongs(ctx, f)
	return cards, total, err
}

func unrankedSongs(ctx context.Context, f Filters) ([]SongCard, int, error) {
	indexed := useTrigramSearch(f.Query)
	query, args := songListQuery(f, indexed)
	total, err := db.SelectOne[int](ctx, "select count(*)"+query, args...)
	if err != nil {
		return nil, 0, err
	}
	page := max(1, f.Page)
	listArgs := append(append([]any{}, args...), 24, (page-1)*24)
	order := "s.id desc"
	if f.FeaturedFirst {
		order = "s.featured desc,s.id desc"
	} else if indexed {
		order = "song_search.rowid desc"
	}
	rows, err := db.Select[SongCard](ctx, "select "+cardColumns+query+" order by "+order+" limit ? offset ?", listArgs...)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]int64, len(rows))
	for i, s := range rows {
		ids[i] = s.ID
	}
	credits, err := SongCredits(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range rows {
		rows[i].Artists = credits[rows[i].ID]
	}
	return rows, total, nil
}

func useTrigramSearch(query string) bool {
	return utf8.ValidString(query) && utf8.RuneCountInString(query) >= 3 && !strings.ContainsRune(query, 0)
}

func songListQuery(f Filters, indexed bool) (string, []any) {
	from := " from songs s join artists a on a.id=s.artist_id"
	where := " where s.status='published'"
	args := []any{}
	if f.Query != "" {
		q := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Query) + "%"
		const matchesAlias = `(a.aliases like ? escape '\' or exists(select 1 from song_collaborators ac join artists ca on ca.id=ac.artist_id where ac.song_id=s.id and ca.aliases like ? escape '\'))`
		if indexed {
			from = " from song_search cross join songs s on s.id=song_search.rowid join artists a on a.id=s.artist_id"
			// A quoted phrase preserves literal input. LIKE keeps the original case and per-alias semantics.
			where += ` and song_search match ? and (song_search.title like ? escape '\' or song_search.artist_names like ? escape '\' or (song_search.aliases like ? escape '\' and ` + matchesAlias + `))`
			args = append(args, `"`+strings.ReplaceAll(f.Query, `"`, `""`)+`"`, q, q, q, q, q)
		} else {
			where += ` and (s.title like ? escape '\' or ` + ArtistNames + ` like ? escape '\' or ` + matchesAlias + `)`
			args = append(args, q, q, q, q)
		}
	}
	filters, filterArgs := songFilterConditions(f)
	return from + where + filters, append(args, filterArgs...)
}

func songFilterConditions(f Filters) (string, []any) {
	var where string
	var args []any
	if f.Genre != "" {
		where += " and s.genre=?"
		args = append(args, f.Genre)
	}
	if f.Language != "" {
		where += " and s.language=?"
		args = append(args, f.Language)
	}
	if f.Artist != "" {
		where += " and exists(select 1 from song_artist_credits ac join artists ca on ca.id=ac.artist_id where ac.song_id=s.id and ca.slug=?)"
		args = append(args, f.Artist)
	}
	return where, args
}

func SongBySlug(ctx context.Context, slug string) (Song, error) {
	type row struct {
		Language                                                                 string
		ID                                                                       int64
		ArtistID                                                                 int64
		Title, Slug, MusicalKey, Genre, Difficulty, Chordpro, RightsNote, Status string
		Featured                                                                 bool
		ArtistName, ArtistSlug                                                   string
		Summary                                                                  string
		Background                                                               string
		PlayingNotes                                                             string
		Credits                                                                  string
		SourceURL                                                                string
		DemoURL                                                                  string
		Reviewer                                                                 string
		ReviewedOn                                                               string
		ReleaseYear                                                              int
		BPM                                                                      int
		Capo                                                                     int
		SongGuidance
	}
	s, err := db.SelectOne[row](ctx, "select s.*,"+ArtistNames+" as artist_name,a.slug as artist_slug from songs s join artists a on a.id=s.artist_id where s.slug=? and s.status='published'", slug)
	if err != nil {
		return Song{}, err
	}
	credits, err := SongCredits(ctx, []int64{s.ID})
	if err != nil {
		return Song{}, err
	}
	return Song{Artists: credits[s.ID], Language: s.Language, ID: s.ID, ArtistID: s.ArtistID, Title: s.Title, Slug: s.Slug, MusicalKey: s.MusicalKey, Genre: s.Genre, Difficulty: s.Difficulty, Chordpro: s.Chordpro, RightsNote: s.RightsNote, Status: s.Status, Featured: s.Featured, ArtistName: s.ArtistName, ArtistSlug: s.ArtistSlug, Summary: s.Summary, Background: s.Background, PlayingNotes: s.PlayingNotes, Credits: s.Credits, SourceURL: s.SourceURL, DemoURL: s.DemoURL, Reviewer: s.Reviewer, ReviewedOn: s.ReviewedOn, ReleaseYear: s.ReleaseYear, BPM: s.BPM, Capo: s.Capo, SongGuidance: s.SongGuidance}, err
}

func Artists(ctx context.Context) ([]Artist, error) {
	type row struct {
		ID         int64
		Name, Slug string
		SongCount  int
	}
	rows, err := db.Select[row](ctx, "select a.id,a.name,a.slug,count(s.id) as song_count from artists a join song_artist_credits ac on ac.artist_id=a.id join songs s on s.id=ac.song_id and s.status='published' group by a.id,a.name,a.slug order by a.name collate nocase,a.id")
	if err != nil {
		return nil, err
	}
	out := make([]Artist, 0, len(rows))
	for _, r := range rows {
		initial := "♪"
		if rs := []rune(r.Name); len(rs) > 0 {
			initial = strings.ToUpper(string(rs[0]))
		}
		out = append(out, Artist{ID: r.ID, Name: r.Name, Slug: r.Slug, SongCount: r.SongCount, Initial: initial})
	}
	return out, nil
}
