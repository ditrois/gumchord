package models

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

type SongContentHash struct {
	Exact      string
	Comparable string
}

// SongContentHashes excludes workflow/private fields and secondary live widgets.
func SongContentHashes(ctx context.Context, ids []int64) (map[int64]SongContentHash, error) {
	out := map[int64]SongContentHash{}
	newlines := strings.NewReplacer("\r\n", "\n", "\r", "\n")
	for len(ids) > 0 {
		n := min(len(ids), 500)
		args := make([]any, n)
		for i, id := range ids[:n] {
			args[i] = id
		}
		songs, err := db.Select[Song](ctx, "select s.* from songs s where s.id in ("+strings.TrimRight(strings.Repeat("?,", n), ",")+")", args...)
		if err != nil {
			return nil, err
		}
		credits, err := SongCredits(ctx, ids[:n])
		if err != nil {
			return nil, err
		}
		for _, song := range songs {
			id := song.ID
			song.ID = 0
			song.ArtistID = 0
			song.Status = ""
			song.Featured = false
			song.Genre = ""
			song.Artists = credits[id]
			for i := range song.Artists {
				song.Artists[i].ID = 0
				song.Artists[i].SongID = 0
			}
			data, err := json.Marshal(song)
			if err != nil {
				return nil, err
			}
			exact := fmt.Sprintf("v1:%x", sha256.Sum256(data))
			changed := false
			for _, field := range []*string{&song.Chordpro, &song.Summary, &song.Background, &song.PlayingNotes, &song.Credits, &song.RightsNote, &song.ArrangementNote, &song.ListeningNote} {
				if normalized := newlines.Replace(*field); normalized != *field {
					*field = normalized
					changed = true
				}
			}
			comparable := exact
			if changed {
				normalized, err := json.Marshal(song)
				if err != nil {
					return nil, err
				}
				comparable = fmt.Sprintf("v1:%x", sha256.Sum256(normalized))
			}
			out[id] = SongContentHash{Exact: exact, Comparable: comparable}
		}
		ids = ids[n:]
	}
	return out, nil
}
