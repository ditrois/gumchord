package actions

import (
	"app/models"
	"context"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"strings"
)

type ArtistInput struct {
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	SingleIdentity bool   `json:"single_identity"`
}

func singleArtistName(group bool) func(context.Context, validation.Field) error {
	return func(_ context.Context, f validation.Field) error {
		if !models.SingleArtistName(f.String(), group) {
			return f.Fail("Pilih satu artis per profil. Tambahkan artis lain sebagai kolaborator lagu.")
		}
		return nil
	}
}
func validateArtistCredits(ctx context.Context, primary int64, ids []int64) error {
	all := append([]int64{primary}, ids...)
	seen := map[int64]bool{}
	for _, id := range all {
		if seen[id] {
			return invalidArtist("collaborator_ids", "Artis utama dan kolaborator harus berbeda dan tidak berulang.")
		}
		seen[id] = true
		n, err := db.SelectOne[int](ctx, "select count(*) from artists a where a.id=? and not exists(select 1 from artist_redirects r where r.old_slug=a.slug)", id)
		if err != nil {
			return err
		}
		if n != 1 {
			return invalidArtist("artist_id", "Pilih profil artis aktif; profil gabungan lama tidak dapat dipakai lagi.")
		}
	}
	return nil
}
func setCollaborators(ctx context.Context, songID int64, ids []int64) error {
	if _, err := db.Exec(ctx, "delete from song_collaborators where song_id=?", songID); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := db.Exec(ctx, "insert into song_collaborators(song_id,artist_id,position)values(?,?,?)", songID, id, i+1); err != nil {
			return err
		}
	}
	return nil
}
func importArtist(ctx context.Context, a ArtistInput, now string) (int64, error) {
	if !slugPattern.MatchString(a.Slug) || len(a.Slug) > 150 || strings.TrimSpace(a.Name) == "" || len([]rune(a.Name)) > 160 || !models.SingleArtistName(a.Name, a.SingleIdentity) {
		return 0, fmt.Errorf("invalid individual artist %q; use collaborators for multiple artists", a.Name)
	}
	if _, err := db.Exec(ctx, "insert into artists(name,slug,single_identity,created_at,updated_at)values(?,?,?,?,?) on conflict(slug) do nothing", a.Name, a.Slug, a.SingleIdentity, now, now); err != nil {
		return 0, err
	}
	row, err := db.SelectOne[struct {
		ID      int64
		Name    string
		Retired bool
	}](ctx, "select a.id,a.name,exists(select 1 from artist_redirects r where r.old_slug=a.slug) as retired from artists a where a.slug=?", a.Slug)
	if err != nil {
		return 0, err
	}
	if row.Name != a.Name || row.Retired {
		return 0, fmt.Errorf("artist slug %s is retired or belongs to another artist", a.Slug)
	}
	return row.ID, nil
}

func invalidArtist(field, message string) *EditorValidationError {
	var fields validation.Errors
	fields.Add(field, message)
	return &EditorValidationError{Fields: fields}
}
