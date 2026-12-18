package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createSpotifyChartTotalSnapshots(ctx context.Context) error {
	for _, statement := range []string{
		`create table spotify_chart_total_snapshots (
			country text not null check(country='id'),
			spotify_track_id text not null check(length(spotify_track_id)=22),
			captured_at text not null,
			source_url text not null,
			source_rank integer not null check(source_rank>0),
			artist text not null,
			title text not null default '',
			days integer not null check(days>0),
			top10_days integer check(top10_days is null or top10_days>=0),
			peak_rank integer not null check(peak_rank>0),
			peak_streams integer check(peak_streams is null or peak_streams>=0),
			total_charted_streams integer not null check(total_charted_streams>=0),
			spotify_track_url text not null,
			artist_source_url text not null default '',
			primary key(country,spotify_track_id,captured_at)
		)`,
		`create index spotify_chart_totals_ranked_snapshot
			on spotify_chart_total_snapshots(country,captured_at,total_charted_streams desc,spotify_track_id)`,
		`create index spotify_chart_totals_track_history
			on spotify_chart_total_snapshots(country,spotify_track_id,captured_at desc)`,
		`create index spotify_chart_totals_identity_snapshot
			on spotify_chart_total_snapshots(country,captured_at,lower(trim(title)),lower(trim(artist)))`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
