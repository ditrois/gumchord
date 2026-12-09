package actions

import (
	"app/services"
	"app/support/chordsource"
	"context"
	"fmt"
	"go.laravel.com/db"
	"strings"
)

type ChordImportCandidate struct {
	ID                                   int64
	Title, ArtistName, ChordReferenceURL string
	Revision                             int
}

func ChordImportCandidates(ctx context.Context, limit int) ([]ChordImportCandidate, error) {
	return db.Select[ChordImportCandidate](ctx, `select s.id,s.title,s.revision,s.chord_reference_url,a.name as artist_name from songs s join artists a on a.id=s.artist_id where s.status='draft' and trim(s.chordpro)='' and trim(s.chord_reference_url)<>'' and coalesce((select rc.source_url from raw_chords rc where rc.song_id=s.id order by rc.id desc limit 1),'')<>s.chord_reference_url order by `+latestVideoViews+` desc,s.id limit ?`, min(max(limit, 1), 200))
}

func ImportChordReference(ctx context.Context, candidate ChordImportCandidate, permission string) (int64, error) {
	if strings.TrimSpace(permission) == "" {
		return 0, fmt.Errorf("owner permission scope is required before fetching")
	}
	body, err := chordsource.Fetch(ctx, services.From(ctx).ChordHTTP, candidate.ChordReferenceURL, candidate.Title, candidate.ArtistName)
	if err != nil {
		return 0, err
	}
	return saveRawChord(ctx, candidate.ID, candidate.Revision, "reference", body, candidate.ChordReferenceURL, permission, nil)
}
