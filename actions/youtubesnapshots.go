package actions

import (
	"app/models"
	"context"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type YouTubeSnapshotInput struct {
	YouTubeURL   string `json:"youtube_url"`
	ViewsDisplay string `json:"views_display"`
	CapturedOn   string `json:"captured_on"`
	PublishedOn  string `json:"published_on"`
	PublishedAge string `json:"published_age"`
}

func (f *YouTubeSnapshotInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.YouTubeURL, rule.Required, rule.Max(2048), rule.Func(validYouTubeURL)),
		rule.Field(&f.ViewsDisplay, rule.Required, rule.Max(32), rule.Func(func(_ context.Context, field validation.Field) error {
			if _, _, ok := ParseYouTubeViews(field.String()); !ok {
				return field.Fail("Masukkan jumlah views lengkap atau angka singkat seperti 1.3M.")
			}
			return nil
		})),
		rule.Field(&f.CapturedOn, rule.Required, rule.Max(10), rule.Func(validCaptureDate)),
		rule.Field(&f.PublishedOn, rule.Max(10), rule.Func(func(_ context.Context, field validation.Field) error {
			if field.String() == "" {
				return nil
			}
			p, err := time.Parse(time.DateOnly, field.String())
			c, captureErr := time.Parse(time.DateOnly, f.CapturedOn)
			if err != nil || captureErr == nil && p.After(c) {
				return field.Fail("Tanggal unggah harus valid dan tidak melewati tanggal pencatatan.")
			}
			return nil
		})),
		rule.Field(&f.PublishedAge, rule.Max(80)),
	)
}

var fullViews = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)$`)
var shortViews = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)([KMB])$`)

func ParseYouTubeViews(raw string) (int64, bool, bool) {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	if fullViews.MatchString(raw) {
		n, err := strconv.ParseInt(strings.ReplaceAll(raw, ",", ""), 10, 64)
		return n, false, err == nil && n >= 0 && n <= 1_000_000_000_000
	}
	m := shortViews.FindStringSubmatch(raw)
	if m == nil {
		return 0, false, false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	n *= map[string]float64{"K": 1e3, "M": 1e6, "B": 1e9}[m[2]]
	if err != nil || math.IsInf(n, 0) || n > 1_000_000_000_000 {
		return 0, false, false
	}
	return int64(math.Round(n)), true, true
}

func validCaptureDate(ctx context.Context, field validation.Field) error {
	d, err := time.Parse(time.DateOnly, field.String())
	wita := time.FixedZone("WITA", 8*60*60)
	if err != nil || d.Format(time.DateOnly) > date.Now(ctx).In(wita).Format(time.DateOnly) {
		return field.Fail("Tanggal pencatatan harus valid dan tidak melewati hari ini (WITA).")
	}
	return nil
}

func RecordYouTubeSnapshot(ctx context.Context, songID int64, f YouTubeSnapshotInput) error {
	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return err
	}
	f.ViewsDisplay = strings.ToUpper(strings.TrimSpace(f.ViewsDisplay))
	if err := validateChanges(ctx, &f); err != nil {
		return err
	}
	canonical, err := CanonicalYouTubeURL(f.YouTubeURL)
	if err != nil {
		return err
	}
	current, err := db.SelectOne[string](ctx, "select youtube_url from songs where id=?", songID)
	if err != nil {
		return err
	}
	if canonical != current {
		return ErrEditConflict
	}
	views, approximate, _ := ParseYouTubeViews(f.ViewsDisplay)
	_, err = db.Exec(ctx, `insert into youtube_snapshots(song_id,youtube_url,views,views_display,approximate,captured_on,published_on,published_age) values(?,?,?,?,?,?,?,?) on conflict(song_id,youtube_url,captured_on,views_display,published_on,published_age) do nothing`, songID, canonical, views, f.ViewsDisplay, approximate, f.CapturedOn, f.PublishedOn, f.PublishedAge)
	return err
}

func VideoAgeDays(publishedOn, capturedOn string) string {
	published, err := time.Parse(time.DateOnly, publishedOn)
	captured, captureErr := time.Parse(time.DateOnly, capturedOn)
	if err != nil || captureErr != nil || published.After(captured) {
		return ""
	}
	return strconv.Itoa(int(captured.Sub(published) / (24 * time.Hour)))
}
