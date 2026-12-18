package actions

import (
	"app/models"
	"context"
	"fmt"
	"go.laravel.com/db"
)

type SpotifyChordResearchCandidate struct {
	ID                int64  `json:"song_id"`
	Revision          int    `json:"revision"`
	Title             string `json:"title"`
	Artist            string `json:"artist"`
	SpotifyStreams    int64  `json:"spotify_charted_streams"`
	SpotifyMatchCount int    `json:"spotify_match_count"`
	SpotifyTrackURL   string `json:"spotify_track_url,omitempty"`
	Views             int64  `json:"youtube_views"`
}

type SpotifyChordResearchSurvey struct {
	SnapshotAt string                          `json:"snapshot_at"`
	Matched    int                             `json:"matched_songs"`
	Unmatched  int                             `json:"unmatched_songs"`
	Candidates []SpotifyChordResearchCandidate `json:"candidates"`
}

func SurveySpotifyChordResearch(ctx context.Context, offset, limit int) (SpotifyChordResearchSurvey, error) {
	survey := SpotifyChordResearchSurvey{Candidates: []SpotifyChordResearchCandidate{}}
	if offset < 0 || limit < 1 || limit > 200 {
		return survey, fmt.Errorf("invalid offset or limit (1–200)")
	}
	latest, err := db.SelectOne[struct{ CapturedAt string }](ctx,
		`select coalesce(max(captured_at),'') as captured_at from spotify_chart_total_snapshots where country='id'`)
	if err != nil {
		return survey, err
	}
	if latest.CapturedAt == "" {
		return survey, fmt.Errorf("no Spotify Indonesia totals snapshot; sync Kworb totals first")
	}
	survey.SnapshotAt = latest.CapturedAt

	match := `c.country='id' and c.captured_at=? and lower(trim(c.title))=lower(trim(s.title)) and lower(trim(c.artist))=lower(trim(` + models.ArtistNames + `))`
	counts, err := db.SelectOne[struct{ Total, Matched int }](ctx,
		`select count(*) as total,coalesce(sum(case when exists(select 1 from spotify_chart_total_snapshots c where `+match+`) then 1 else 0 end),0) as matched from songs s join artists a on a.id=s.artist_id where `+manualChordQueue,
		latest.CapturedAt)
	if err != nil {
		return survey, err
	}
	survey.Matched = counts.Matched
	survey.Unmatched = counts.Total - counts.Matched

	rows, err := db.Select[SpotifyChordResearchCandidate](ctx,
		`select s.id,s.revision,s.title,`+models.ArtistNames+` as artist,
		coalesce((select max(c.total_charted_streams) from spotify_chart_total_snapshots c where `+match+`),0) as spotify_streams,
		(select count(*) from spotify_chart_total_snapshots c where `+match+`) as spotify_match_count,
		coalesce((select c.spotify_track_url from spotify_chart_total_snapshots c where `+match+` order by c.total_charted_streams desc,c.spotify_track_id limit 1),'') as spotify_track_url,
		`+latestVideoViews+` as views from songs s join artists a on a.id=s.artist_id
		where `+manualChordQueue+`
		order by spotify_match_count desc,spotify_streams desc,views desc,s.id limit ? offset ?`,
		latest.CapturedAt, latest.CapturedAt, latest.CapturedAt, latest.CapturedAt, limit, offset)
	if err != nil {
		return survey, err
	}
	survey.Candidates = rows
	return survey, nil
}
