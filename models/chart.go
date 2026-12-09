package models

import (
	"context"
	"go.laravel.com/db"
)

type ChartEntry struct {
	Rank                                            int
	Artist, Title, Track, UpdatedAt, Slug, PageSlug string
	URL                                             string `db:"-"`
}

const publishedChartSlug = `(select s.slug from songs s join artists a on s.artist_id=a.id where s.status='published' and lower(trim(s.title))=lower(trim(c.title)) and lower(trim(` + ArtistNames + `))=lower(trim(c.artist)) order by s.id limit 1)`

func Chart(ctx context.Context, limit int) ([]ChartEntry, error) {
	entries, err := db.Select[ChartEntry](ctx, `select c.*,coalesce(`+publishedChartSlug+`,'') as slug,p.slug as page_slug from chart_entries c join trending_songs p on p.track=c.track order by c.rank limit ?`, limit)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].URL = "/lagu/" + entries[i].PageSlug
		if entries[i].Slug != "" {
			entries[i].URL = "/chord/" + entries[i].Slug
		}
	}
	return entries, nil
}

type TrendingSong struct {
	Track, Slug, Artist, Title, FirstSeenAt, LastSeenAt, PublishedSlug string
	Rank                                                               int
}

func TrendingSongBySlug(ctx context.Context, slug string) (TrendingSong, error) {
	return db.SelectOne[TrendingSong](ctx, `select c.*,coalesce(`+publishedChartSlug+`,'') as published_slug,coalesce((select rank from chart_entries where track=c.track order by rank limit 1),0) as rank from trending_songs c where c.slug=?`, slug)
}
