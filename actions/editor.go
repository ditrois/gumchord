package actions

import (
	"app/models"
	"app/services"
	"app/support/chords"
	"app/support/references"
	"context"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"time"
)

type ArtistChanges struct {
	SingleIdentity bool   `json:"single_identity"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Revision       int    `json:"revision"`
	Summary        string `json:"summary"`
	Biography      string `json:"biography"`
	Influences     string `json:"influences"`
	Discography    string `json:"discography"`
	OfficialURL    string `json:"official_url"`
	SourceNotes    string `json:"source_notes"`
	Aliases        string `json:"aliases"`
}

func (f *ArtistChanges) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(160), rule.Func(singleArtistName(f.SingleIdentity))), rule.Field(&f.Slug, rule.Required, rule.Max(150), rule.Regex(slugPattern.String())), rule.Field(&f.Revision, rule.Min(0)),
		rule.Field(&f.Summary, rule.Max(320)),
		rule.Field(&f.Biography, rule.Max(20000)),
		rule.Field(&f.Influences, rule.Max(4000)),
		rule.Field(&f.Discography, rule.Max(8000)),
		rule.Field(&f.OfficialURL, rule.Max(2048), rule.URL, rule.Regex(`^https://[^\s]+$`)),
		rule.Field(&f.SourceNotes, rule.Max(8000)),
		rule.Field(&f.Aliases, rule.Max(500)),
	)
}

type SongChanges struct {
	ResearchNotes     string  `json:"research_notes,omitempty"`
	ChordReferenceURL string  `json:"chord_reference_url,omitempty"`
	CollaboratorIDs   []int64 `json:"collaborator_ids,omitempty" db:"-"`
	Language          string  `json:"language"`
	Title             string  `json:"title"`
	Slug              string  `json:"slug"`
	ArtistID          int64   `json:"artist_id"`
	MusicalKey        string  `json:"musical_key"`
	Genre             string  `json:"genre"`
	Difficulty        string  `json:"difficulty"`
	Chordpro          string  `json:"chordpro"`
	RightsNote        string  `json:"rights_note"`
	Status            string  `json:"status"`
	Featured          bool    `json:"featured"`
	Revision          int     `json:"revision"`
	Summary           string  `json:"summary"`
	Background        string  `json:"background"`
	PlayingNotes      string  `json:"playing_notes"`
	Credits           string  `json:"credits"`
	SourceURL         string  `json:"source_url"`
	YouTubeURL        string  `json:"youtube_url"`
	DemoURL           string  `json:"demo_url"`
	Reviewer          string  `json:"reviewer"`
	ReviewedOn        string  `json:"reviewed_on"`
	ReleaseYear       int     `json:"release_year"`
	BPM               int     `json:"bpm"`
	Capo              int     `json:"capo"`
	models.SongGuidance
	SongPracticeChanges
	GuidancePresent bool `json:"guidance_present,omitempty" db:"-"`
}

func (f *SongChanges) Rules() validation.Rules { return f.rules(false) }

func (f *SongChanges) rules(knownArtists bool) validation.Rules {
	complete := f.Status == models.SongReady || f.Status == models.SongPublished
	ready := f.Status == models.SongReady
	return validation.For(f,
		rule.Field(&f.Language, rule.Required, rule.In(models.Languages()...)),
		rule.Field(&f.Title, rule.Required, rule.Max(200)), rule.Field(&f.Slug, rule.Required, rule.Max(150), rule.Regex(slugPattern.String())),
		rule.Field(&f.ArtistID, rule.Required, rule.When(!knownArtists, model.Exists[models.Artist]())),
		rule.Field(&f.CollaboratorIDs, rule.Max(9), rule.Each(rule.Distinct, rule.When(!knownArtists, model.Exists[models.Artist]()))), rule.Field(&f.MusicalKey, rule.When(complete, rule.Required), rule.Regex(keyPattern.String())),
		rule.Field(&f.Genre, rule.In("", "Pop", "Akustik", "Folk")), rule.Field(&f.Difficulty, rule.When(complete, rule.Required), rule.In("Pemula", "Menengah")),
		rule.Field(&f.Chordpro, rule.When(complete, rule.Required, rule.Func(hasSongChord)), rule.Max(100000)), rule.Field(&f.RightsNote, rule.When(complete, rule.Required), rule.Max(2000)),
		rule.Field(&f.Status, rule.Required, rule.In(models.SongDraft, models.SongReady, models.SongPublished)), rule.Field(&f.Revision, rule.Min(0)),
		rule.Field(&f.Summary, rule.When(ready, rule.Required), rule.Max(320)),
		rule.Field(&f.Background, rule.When(ready, rule.Required), rule.Max(12000)),
		rule.Field(&f.PlayingNotes, rule.When(ready, rule.Required), rule.Max(12000)),
		rule.Field(&f.Credits, rule.When(ready, rule.Required), rule.Max(2000)),
		rule.Field(&f.SourceURL, rule.When(ready, rule.Required), rule.Max(2048), rule.URL, rule.Regex(`^https://[^\s]+$`)),
		rule.Field(&f.YouTubeURL, rule.Max(2048), rule.Func(validYouTubeURL)),
		rule.Field(&f.ChordReferenceURL, rule.Max(2048), rule.URLSchemes("https")),
		rule.Field(&f.ResearchNotes, rule.Max(20000), rule.Func(validResearchNotes)),
		rule.Field(&f.DemoURL, rule.Max(2048), rule.URL, rule.Regex(`^https://[^\s]+$`)),
		rule.Field(&f.Reviewer, rule.Max(160)),
		rule.Field(&f.ReviewedOn, rule.Max(10)),
		rule.Field(&f.ReleaseYear, rule.Min(0), rule.Max(2100), rule.When(f.ReleaseYear != 0, rule.Min(1800))),
		rule.Field(&f.BPM, rule.Min(0), rule.Max(300)),
		rule.Field(&f.Capo, rule.Min(0), rule.Max(12)),
		rule.Field(&f.ReviewedOn, rule.Date, rule.Func(reviewDateNotInFuture), rule.When(f.Reviewer != "", rule.Required)),
		rule.Field(&f.Reviewer, rule.When(f.ReviewedOn != "", rule.Required)),
	)
}

var ErrEditConflict = fmt.Errorf("record changed since the editor was opened")

func SaveArtist(ctx context.Context, id int64, f ArtistChanges) (int64, error) {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return 0, lockErr
	}
	defer release()
	ctx = guarded

	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return 0, err
	}
	if err := validateChanges(ctx, &f); err != nil {
		return 0, err
	}
	if id != 0 {
		n, err := db.SelectOne[int](ctx, "select count(*) from artists a join artist_redirects r on r.old_slug=a.slug where a.id=?", id)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return 0, invalidArtist("name", "Profil gabungan ini sudah dipisahkan. Gunakan profil artis masing-masing.")
		}
	}
	now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
	if id == 0 {
		result, err := db.Exec(ctx, "insert into artists(single_identity,name,slug,summary,biography,influences,discography,official_url,source_notes,aliases,revision,created_at,updated_at)values(?,?,?,?,?,?,?,?,?,?,1,?,?)", f.SingleIdentity, f.Name, f.Slug, f.Summary, f.Biography, f.Influences, f.Discography, f.OfficialURL, f.SourceNotes, f.Aliases, now, now)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		ids, err := db.Select[int64](ctx, "select song_id from song_artist_credits where artist_id=?", id)
		if err != nil {
			return err
		}
		before, err := models.SongContentHashes(ctx, ids)
		if err != nil {
			return err
		}
		result, err := db.Exec(ctx, "update artists set single_identity=?,name=?,slug=?,summary=?,biography=?,influences=?,discography=?,official_url=?,source_notes=?,aliases=?,revision=revision+1,updated_at=? where id=? and revision=?", f.SingleIdentity, f.Name, f.Slug, f.Summary, f.Biography, f.Influences, f.Discography, f.OfficialURL, f.SourceNotes, f.Aliases, now, id, f.Revision)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrEditConflict
		}
		return recordSongContentChanges(ctx, before, ids)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}
func SaveSong(ctx context.Context, id int64, f SongChanges) (int64, error) {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return 0, lockErr
	}
	defer release()
	ctx = guarded

	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return 0, err
	}
	if err := validateChanges(ctx, &f); err != nil {
		return 0, err
	}
	if f.YouTubeURL != "" {
		canonical, err := CanonicalYouTubeURL(f.YouTubeURL)
		if err != nil {
			return 0, err
		}
		f.YouTubeURL = canonical
	}
	guidance, err := PrepareSongGuidance(f.SongGuidance, f.MusicalKey, f.Capo)
	if err != nil {
		return 0, err
	}
	var saved int64
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := requireRawReview(ctx, id, f); err != nil {
			return err
		}
		if err := requireEditorialLength(ctx, id, f); err != nil {
			return err
		}
		if err := validateArtistCredits(ctx, f.ArtistID, f.CollaboratorIDs); err != nil {
			return err
		}
		before, err := models.SongContentHashes(ctx, []int64{id})
		if err != nil {
			return err
		}
		now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
		if id == 0 {
			result, err := db.Exec(ctx, `insert into songs(language,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,featured,summary,background,playing_notes,credits,source_url,youtube_url,demo_url,reviewer,reviewed_on,release_year,bpm,capo,chord_reference_url,research_notes,revision,created_at,updated_at)values(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)`, f.Language, f.ArtistID, f.Title, f.Slug, f.MusicalKey, f.Genre, f.Difficulty, f.Chordpro, f.RightsNote, f.Status, f.Featured, f.Summary, f.Background, f.PlayingNotes, f.Credits, f.SourceURL, f.YouTubeURL, f.DemoURL, f.Reviewer, f.ReviewedOn, f.ReleaseYear, f.BPM, f.Capo, f.ChordReferenceURL, f.ResearchNotes, now, now)
			if err != nil {
				return err
			}
			id, err = result.LastInsertId()
			if err != nil {
				return err
			}
			saved = id
			if err := setCollaborators(ctx, id, f.CollaboratorIDs); err != nil {
				return err
			}
			if err := saveSongPracticeLinks(ctx, id, f.SongPracticeChanges); err != nil {
				return err
			}
			return saveSongGuidance(ctx, id, before, guidance, f.GuidancePresent || guidance.HasValues())
		}
		result, err := db.Exec(ctx, `update songs set language=?,artist_id=?,title=?,slug=?,musical_key=?,genre=?,difficulty=?,chordpro=?,rights_note=?,status=?,featured=?,summary=?,background=?,playing_notes=?,credits=?,source_url=?,youtube_url=?,demo_url=?,reviewer=?,reviewed_on=?,release_year=?,bpm=?,capo=?,chord_reference_url=?,research_notes=?,revision=revision+1,updated_at=? where id=? and revision=?`, f.Language, f.ArtistID, f.Title, f.Slug, f.MusicalKey, f.Genre, f.Difficulty, f.Chordpro, f.RightsNote, f.Status, f.Featured, f.Summary, f.Background, f.PlayingNotes, f.Credits, f.SourceURL, f.YouTubeURL, f.DemoURL, f.Reviewer, f.ReviewedOn, f.ReleaseYear, f.BPM, f.Capo, f.ChordReferenceURL, f.ResearchNotes, now, id, f.Revision)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrEditConflict
		}
		saved = id
		if err := setCollaborators(ctx, id, f.CollaboratorIDs); err != nil {
			return err
		}
		if err := saveSongPracticeLinks(ctx, id, f.SongPracticeChanges); err != nil {
			return err
		}
		return saveSongGuidance(ctx, id, before, guidance, f.GuidancePresent || guidance.HasValues())

	})
	if err != nil {
		return 0, err
	}
	return saved, nil
}

type EditorValidationError struct{ Fields validation.Errors }

func validResearchNotes(ctx context.Context, f validation.Field) error {
	links := map[string]bool{}
	for _, part := range references.Parse(f.String()) {
		if part.URL == "" {
			continue
		}
		if len(part.URL) > 2048 {
			return f.Fail("Setiap URL riset maksimal 2048 karakter.")
		}
		links[part.URL] = true
	}
	if len(links) > 5 {
		return f.Fail("Simpan maksimal 5 tautan riset per lagu.")
	}
	return nil
}

func hasSongChord(ctx context.Context, f validation.Field) error {
	for _, line := range chords.Parse(f.String()) {
		for _, segment := range line.Segments {
			if segment.Chord != "" {
				return nil
			}
		}
	}
	return f.Fail("Tambahkan setidaknya satu akor yang valid sebelum menerbitkan lagu.")
}

func (e *EditorValidationError) Error() string { return "editor input failed validation" }
func validateChanges[T any](ctx context.Context, input *T) error {
	fields, err := validation.Validate(ctx, input)
	if err != nil {
		return err
	}
	if len(fields) > 0 {
		return &EditorValidationError{Fields: fields}
	}
	return nil
}

func reviewDateNotInFuture(ctx context.Context, field validation.Field) error {
	if field.String() == "" {
		return nil
	}
	location, err := time.LoadLocation("Asia/Makassar")
	if err != nil {
		return err
	}
	if field.String() > date.Now(ctx).In(location).Format("2006-01-02") {
		return field.Fail("Tanggal peninjauan tidak boleh melebihi hari ini (WITA).")
	}
	return nil
}
