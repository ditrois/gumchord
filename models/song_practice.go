package models

import (
	"context"

	"go.laravel.com/db"
)

type SongPracticeLink struct {
	TargetSongID                    int64
	Position                        int
	Title, Slug, ArtistName, Reason string
	Status                          string
}

func SongPracticeLinks(ctx context.Context, songID int64, publishedOnly bool) ([]SongPracticeLink, error) {
	return db.Select[SongPracticeLink](ctx, `select p.target_song_id,p.position,p.reason,s.title,s.slug,s.status,
		coalesce(`+ArtistNames+`,a.name) as artist_name
		from song_practice_links p join songs s on s.id=p.target_song_id join artists a on a.id=s.artist_id
		where p.song_id=? and (not ? or s.status='published') order by p.position`, songID, publishedOnly)
}

type PracticeSongChoice struct {
	ID                int64
	Title, ArtistName string
}

func PracticeSongChoices(ctx context.Context, editingID int64) ([]PracticeSongChoice, error) {
	return db.Select[PracticeSongChoice](ctx, `select s.id,s.title,coalesce(`+ArtistNames+`,a.name) as artist_name
		from songs s join artists a on a.id=s.artist_id
		where s.status='published' and s.id<>? order by s.title collate nocase,a.name collate nocase,s.id`, editingID)
}
