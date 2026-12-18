package actions

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/services"
	"app/support/charts"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

const kworbIndonesiaDailyTotalsURL = "https://kworb.net/spotify/country/id_daily_totals.html"

var spotifyTrackIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)
var commaFormattedIntegerPattern = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)$`)

type SpotifyChartTotalImport struct {
	CapturedAt  string
	SourceURL   string
	Rows        int
	Imported    int
	NeedsReview int
}

type kworbSpotifyTotal struct {
	trackID, artist, title, trackURL, artistURL string
	sourceRank, days, peakRank, chartedStreams  int64
	top10Days, peakStreams                      *int64
}

func ImportKworbIndonesiaSpotifyTotals(ctx context.Context, input io.Reader, capturedAt string) (SpotifyChartTotalImport, error) {
	captureTime, err := time.Parse(time.RFC3339, capturedAt)
	if err != nil {
		return SpotifyChartTotalImport{}, fmt.Errorf("capture time must be an RFC3339 UTC timestamp")
	}
	_, offset := captureTime.Zone()
	if offset != 0 {
		return SpotifyChartTotalImport{}, fmt.Errorf("capture time must be an RFC3339 UTC timestamp")
	}
	captureTime = captureTime.UTC()
	sourceURL, err := url.Parse(kworbIndonesiaDailyTotalsURL)
	if err != nil {
		return SpotifyChartTotalImport{}, err
	}

	reader := csv.NewReader(input)
	reader.FieldsPerRecord = 13
	reader.ReuseRecord = false
	header, err := reader.Read()
	if err != nil {
		return SpotifyChartTotalImport{}, fmt.Errorf("read chart import header: %w", err)
	}
	if len(header) != 13 {
		return SpotifyChartTotalImport{}, fmt.Errorf("unexpected chart import column count")
	}
	header[0] = strings.TrimPrefix(header[0], "\ufeff")
	expected := []string{"source_rank", "artist", "title", "spotify_track_id", "days", "top10_days", "peak_rank", "peak_streams", "total_charted_streams", "spotify_track_url", "artist_source_url", "validation", "validation_issues"}
	for i, name := range expected {
		if header[i] != name {
			return SpotifyChartTotalImport{}, fmt.Errorf("unexpected chart import column %d", i+1)
		}
	}

	rows := make([]kworbSpotifyTotal, 0, 5500)
	seen := make(map[string]bool, 5500)
	review := 0
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return SpotifyChartTotalImport{}, fmt.Errorf("read chart import row %d: %w", line, err)
		}
		row, titleMissing, err := parseKworbSpotifyTotal(record)
		if err != nil {
			return SpotifyChartTotalImport{}, fmt.Errorf("invalid chart import row %d: %w", line, err)
		}
		if seen[row.trackID] {
			return SpotifyChartTotalImport{}, fmt.Errorf("duplicate Spotify track ID in row %d", line)
		}
		seen[row.trackID] = true
		trackURL, err := url.Parse(row.trackURL)
		if err != nil || trackURL.Scheme != "https" || trackURL.Host != sourceURL.Host ||
			trackURL.Path != "/spotify/track/"+row.trackID+".html" {
			return SpotifyChartTotalImport{}, fmt.Errorf("invalid Kworb track URL in row %d", line)
		}
		artistURL, err := url.Parse(row.artistURL)
		if err != nil || artistURL.Scheme != "https" || artistURL.Host != sourceURL.Host ||
			!strings.HasPrefix(artistURL.Path, "/spotify/artist/") || !strings.HasSuffix(artistURL.Path, ".html") {
			return SpotifyChartTotalImport{}, fmt.Errorf("invalid Kworb artist URL in row %d", line)
		}
		if titleMissing {
			review++
			continue
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return SpotifyChartTotalImport{}, fmt.Errorf("chart import has no complete rows")
	}
	result, err := storeKworbSpotifyTotals(ctx, rows, captureTime)
	if err != nil {
		return SpotifyChartTotalImport{}, err
	}
	result.Rows += review
	result.NeedsReview = review
	return result, nil
}

func FetchKworbIndonesiaSpotifyTotals(ctx context.Context) (SpotifyChartTotalImport, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, charts.TotalsSource, nil)
	if err != nil {
		return SpotifyChartTotalImport{}, fmt.Errorf("create Kworb request: %w", err)
	}
	request.Header.Set("User-Agent", "GumChord/1.0 (+https://gumchord.com)")
	response, err := services.From(ctx).HTTP.Do(request)
	if err != nil {
		return SpotifyChartTotalImport{}, fmt.Errorf("fetch Kworb totals: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return SpotifyChartTotalImport{}, fmt.Errorf("Kworb returned %d", response.StatusCode)
	}
	const maxPage = 4 << 20
	content, err := io.ReadAll(io.LimitReader(response.Body, maxPage+1))
	if err != nil {
		return SpotifyChartTotalImport{}, fmt.Errorf("read Kworb totals: %w", err)
	}
	if len(content) > maxPage {
		return SpotifyChartTotalImport{}, fmt.Errorf("Kworb totals page exceeds 4 MiB")
	}
	parsed, err := charts.ParseTotals(bytes.NewReader(content))
	if err != nil {
		return SpotifyChartTotalImport{}, fmt.Errorf("validate Kworb totals: %w", err)
	}
	rows := make([]kworbSpotifyTotal, 0, len(parsed))
	for _, row := range parsed {
		rows = append(rows, kworbSpotifyTotal{
			trackID: row.TrackID, artist: row.Artist, title: row.Title, trackURL: row.TrackURL,
			artistURL: row.ArtistURL, sourceRank: row.Rank, days: row.Days, top10Days: row.Top10Days,
			peakRank: row.PeakRank, peakStreams: row.PeakStreams, chartedStreams: row.TotalStreams,
		})
	}
	return storeKworbSpotifyTotals(ctx, rows, date.Now(ctx).UTC())
}

func storeKworbSpotifyTotals(ctx context.Context, rows []kworbSpotifyTotal, captureTime time.Time) (SpotifyChartTotalImport, error) {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		for _, row := range rows {
			_, err := db.Exec(ctx, `insert into spotify_chart_total_snapshots
				(country,spotify_track_id,captured_at,source_url,source_rank,artist,title,days,top10_days,peak_rank,peak_streams,total_charted_streams,spotify_track_url,artist_source_url)
				values('id',?,?,?,?,?,?,?,?,?,?,?,?,?)
				on conflict(country,spotify_track_id,captured_at) do update set
					source_url=excluded.source_url,source_rank=excluded.source_rank,artist=excluded.artist,title=excluded.title,days=excluded.days,
					top10_days=excluded.top10_days,peak_rank=excluded.peak_rank,peak_streams=excluded.peak_streams,
					total_charted_streams=excluded.total_charted_streams,spotify_track_url=excluded.spotify_track_url,
					artist_source_url=excluded.artist_source_url`,
				row.trackID, captureTime.Format(time.RFC3339Nano), kworbIndonesiaDailyTotalsURL, row.sourceRank,
				row.artist, row.title, row.days, row.top10Days, row.peakRank, row.peakStreams,
				row.chartedStreams, row.trackURL, row.artistURL)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return SpotifyChartTotalImport{}, err
	}
	return SpotifyChartTotalImport{
		CapturedAt: captureTime.Format(time.RFC3339Nano),
		SourceURL:  kworbIndonesiaDailyTotalsURL,
		Rows:       len(rows),
		Imported:   len(rows),
	}, nil
}

func parseKworbSpotifyTotal(record []string) (kworbSpotifyTotal, bool, error) {
	if len(record) != 13 || record[11] != "valid" && record[11] != "review" {
		return kworbSpotifyTotal{}, false, fmt.Errorf("unexpected import row format")
	}
	rank, err := parsePositiveInteger(record[0])
	if err != nil {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid source rank")
	}
	if strings.TrimSpace(record[1]) == "" {
		return kworbSpotifyTotal{}, false, fmt.Errorf("artist is empty")
	}
	if !spotifyTrackIDPattern.MatchString(record[3]) {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid Spotify track ID")
	}
	days, err := parsePositiveInteger(record[4])
	if err != nil {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid chart days")
	}
	top10, err := parseOptionalNonnegativeInteger(record[5])
	if err != nil {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid Top 10 days")
	}
	peakRank, err := parsePositiveInteger(record[6])
	if err != nil {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid peak rank")
	}
	peakStreams, err := parseOptionalNonnegativeInteger(record[7])
	if err != nil {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid peak streams")
	}
	totalStreams, err := parseNonnegativeInteger(record[8])
	if err != nil {
		return kworbSpotifyTotal{}, false, fmt.Errorf("invalid charted total")
	}
	title := strings.TrimSpace(record[2])
	if record[11] == "valid" && (title == "" || record[12] != "") ||
		record[11] == "review" && (title != "" || record[12] != "missing_track_title") {
		return kworbSpotifyTotal{}, false, fmt.Errorf("validation flag does not match title")
	}
	return kworbSpotifyTotal{
		trackID: record[3], artist: strings.TrimSpace(record[1]), title: title,
		trackURL: record[9], artistURL: record[10], sourceRank: rank, days: days,
		top10Days: top10, peakRank: peakRank, peakStreams: peakStreams,
		chartedStreams: totalStreams,
	}, title == "", nil
}

func parsePositiveInteger(value string) (int64, error) {
	parsed, err := parseNonnegativeInteger(value)
	if err != nil || parsed == 0 {
		return 0, fmt.Errorf("expected a positive integer")
	}
	return parsed, nil
}

func parseOptionalNonnegativeInteger(value string) (*int64, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := parseNonnegativeInteger(value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func parseNonnegativeInteger(value string) (int64, error) {
	if !commaFormattedIntegerPattern.MatchString(value) {
		return 0, fmt.Errorf("expected a nonnegative integer")
	}
	value = strings.ReplaceAll(value, ",", "")
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("expected a nonnegative integer")
	}
	return parsed, nil
}
