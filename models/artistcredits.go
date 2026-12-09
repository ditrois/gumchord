package models

import (
	"context"
	"go.laravel.com/db"
	"strings"
)

type ArtistCredit struct {
	SongID int64  `json:"-"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
}

const ArtistNames = `(select group_concat(name, ', ') from (select ca.name from song_artist_credits ac join artists ca on ca.id=ac.artist_id where ac.song_id=s.id order by ac.position,ca.id))`
const PublishedArtistExists = `exists(select 1 from song_artist_credits ac join songs cs on cs.id=ac.song_id where ac.artist_id=a.id and cs.status='published')`
const PublishedArtistCount = `(select count(*) from song_artist_credits ac join songs cs on cs.id=ac.song_id where ac.artist_id=a.id and cs.status='published')`

func SongCredits(ctx context.Context, ids []int64) (map[int64][]ArtistCredit, error) {
	out := map[int64][]ArtistCredit{}
	for len(ids) > 0 {
		n := min(len(ids), 500)
		args := make([]any, n)
		for i, id := range ids[:n] {
			args[i] = id
		}
		rows, err := db.Select[ArtistCredit](ctx, "select ac.song_id,a.id,a.name,a.slug from song_artist_credits ac join artists a on a.id=ac.artist_id where ac.song_id in ("+strings.TrimRight(strings.Repeat("?,", n), ",")+") order by ac.song_id,ac.position,a.id", args...)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.SongID] = append(out[r.SongID], r)
		}
		ids = ids[n:]
	}
	return out, nil
}
func CollaboratorIDs(ctx context.Context, id int64) ([]int64, error) {
	return db.Select[int64](ctx, "select artist_id from song_collaborators where song_id=? order by position,artist_id", id)
}
func ArtistRedirect(ctx context.Context, slug string) (string, error) {
	rows, err := db.Select[string](ctx, "select a.slug from artist_redirects r join artists a on a.id=r.artist_id where r.old_slug=? and "+PublishedArtistExists, slug)
	if err != nil {
		return "", err
	}
	if len(rows) > 0 {
		return rows[0], nil
	}
	return "", nil
}
