package actions

import (
	"app/models"
	"app/services"
	"context"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"regexp"
	"strings"
	"unicode/utf8"
)

type SongInput struct {
	Collaborators        []ArtistInput `json:"collaborators"`
	ArtistSingleIdentity bool          `json:"artist_single_identity"`
	Language             string        `json:"language"`
	Title                string        `json:"title"`
	Slug                 string        `json:"slug"`
	Artist               string        `json:"artist"`
	ArtistSlug           string        `json:"artist_slug"`
	Key                  string        `json:"key"`
	Genre                string        `json:"genre"`
	Difficulty           string        `json:"difficulty"`
	Chordpro             string        `json:"chordpro"`
	RightsNote           string        `json:"rights_note"`
	Status               string        `json:"status"`
	Featured             bool          `json:"featured"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var keyPattern = regexp.MustCompile(`^[A-G](?:#|b)?m?$`)

func ImportSongs(ctx context.Context, songs []SongInput) error {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = guarded

	if len(songs) == 0 || len(songs) > 1000 {
		return fmt.Errorf("provide 1–1000 songs per import")
	}
	seen := map[string]bool{}
	for i, s := range songs {
		if !slugPattern.MatchString(s.Slug) || !slugPattern.MatchString(s.ArtistSlug) || len(s.Slug) > 150 || len(s.ArtistSlug) > 150 {
			return fmt.Errorf("song %d: invalid song or artist slug", i+1)
		}
		if seen[s.Slug] {
			return fmt.Errorf("duplicate song slug: %s", s.Slug)
		}
		seen[s.Slug] = true
		if strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.Artist) == "" || strings.TrimSpace(s.Chordpro) == "" || strings.TrimSpace(s.RightsNote) == "" {
			return fmt.Errorf("song %d: title, artist, chordpro and rights_note are required", i+1)
		}
		if utf8.RuneCountInString(s.Title) > 200 || utf8.RuneCountInString(s.Artist) > 160 || len(s.Chordpro) > 100000 || len(s.RightsNote) > 2000 {
			return fmt.Errorf("song %d: content exceeds allowed length", i+1)
		}
		if !keyPattern.MatchString(s.Key) {
			return fmt.Errorf("song %d: invalid musical key", i+1)
		}
		if !models.ValidLanguage(s.Language) {
			return fmt.Errorf("song %d: language is required and must be a supported language", i+1)
		}
		if !models.SingleArtistName(s.Artist, s.ArtistSingleIdentity) || len(s.Collaborators) > 9 {
			return fmt.Errorf("song %d: use one artist per profile and at most nine collaborators", i+1)
		}
		if s.Status != "draft" && s.Status != "published" {
			return fmt.Errorf("song %d: status must be draft or published", i+1)
		}
		if s.Genre != "" && s.Genre != "Pop" && s.Genre != "Akustik" && s.Genre != "Folk" {
			return fmt.Errorf("song %d: invalid legacy genre", i+1)
		}
		if s.Difficulty != "Pemula" && s.Difficulty != "Menengah" {
			return fmt.Errorf("song %d: difficulty must be Pemula or Menengah", i+1)
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
		for _, s := range songs {
			artistID, err := importArtist(ctx, ArtistInput{Name: s.Artist, Slug: s.ArtistSlug, SingleIdentity: s.ArtistSingleIdentity}, now)
			if err != nil {
				return err
			}
			collaborators := []int64{}
			for _, a := range s.Collaborators {
				id, err := importArtist(ctx, a, now)
				if err != nil {
					return err
				}
				collaborators = append(collaborators, id)
			}
			if err := validateArtistCredits(ctx, artistID, collaborators); err != nil {
				return err
			}
			existingIDs, err := db.Select[int64](ctx, "select id from songs where slug=?", s.Slug)
			if err != nil {
				return err
			}
			before, err := models.SongContentHashes(ctx, existingIDs)
			if err != nil {
				return err
			}
			_, err = db.Exec(ctx, `insert into songs(language,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,featured,created_at,updated_at) values(?,?,?,?,?,?,?,?,?,?,?,?,?) on conflict(slug) do update set language=excluded.language,artist_id=excluded.artist_id,title=excluded.title,musical_key=excluded.musical_key,genre=excluded.genre,difficulty=excluded.difficulty,chordpro=excluded.chordpro,rights_note=excluded.rights_note,status=excluded.status,featured=excluded.featured,revision=songs.revision+1,updated_at=excluded.updated_at`, s.Language, artistID, s.Title, s.Slug, s.Key, s.Genre, s.Difficulty, s.Chordpro, s.RightsNote, s.Status, s.Featured, now, now)
			if err != nil {
				return err
			}
			songID, err := db.SelectOne[int64](ctx, "select id from songs where slug=?", s.Slug)
			if err != nil {
				return err
			}
			if err := setCollaborators(ctx, songID, collaborators); err != nil {
				return err
			}
			if err := recordSongContentChanges(ctx, before, existingIDs); err != nil {
				return err
			}
		}
		return nil
	})
}
