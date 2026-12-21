package models_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"app/database/migrations"
	"app/models"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
)

// Run with: go test ./models -run '^$' -bench '^BenchmarkSongSearch100k$' -benchtime=40x -v
func BenchmarkSongSearch100k(b *testing.B) {
	searchIndex := slices.IndexFunc(migrations.All, func(m db.Migration) bool {
		return m.Name == "2026_12_18_000000_create_song_search"
	})
	wordIndex := slices.IndexFunc(migrations.All, func(m db.Migration) bool {
		return m.Name == "2026_12_18_010000_create_song_search_words"
	})
	if searchIndex < 0 || wordIndex <= searchIndex {
		b.Fatal("search migrations missing or out of order")
	}
	before := migrations.All[:searchIndex]
	client := laraveltest.New(b, laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Migrations: before},
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite:" + b.TempDir() + "/catalogue.sqlite", "OTEL_SDK_DISABLED": "true"}))
	ctx := client.Context()
	migrator := db.Migrator{DB: db.From(ctx), Migrations: before}
	if _, err := migrator.Migrate(ctx); err != nil {
		b.Fatal(err)
	}
	seedSearchBenchmark(b, ctx)

	migrator.Migrations = migrations.All[:wordIndex]
	if _, err := migrator.Migrate(ctx); err != nil {
		b.Fatal(err)
	}
	cases := []struct{ name, query string }{
		{"common", "cinta"},
		{"rare", "dewangga"},
		{"artist", "raiutama"},
		{"alias", "langitlama"},
		{"exact_title", "komang"},
		{"title_and_artist", "raim laode komang"},
		{"typo_title", "komnag"},
		{"typo_common", "citna"},
		{"typo_artist", "mahailni"},
		{"miss", "zzzmissing"},
	}
	measure := func(name string, search func(context.Context, models.Filters) ([]models.SongCard, int, error)) {
		b.Run(name, func(b *testing.B) {
			for _, item := range cases {
				b.Run(item.name, func(b *testing.B) {
					f := models.Filters{Query: item.query}
					if _, _, err := search(ctx, f); err != nil {
						b.Fatal(err)
					}
					elapsed := make([]time.Duration, b.N)
					b.ResetTimer()
					for i := range elapsed {
						start := time.Now()
						if _, _, err := search(ctx, f); err != nil {
							b.Fatal(err)
						}
						elapsed[i] = time.Since(start)
					}
					b.StopTimer()
					slices.Sort(elapsed)
					median := (elapsed[(b.N-1)/2] + elapsed[b.N/2]) / 2
					p95 := elapsed[(95*b.N+99)/100-1]
					b.ReportMetric(float64(median)/float64(time.Millisecond), "median-ms")
					b.ReportMetric(float64(p95)/float64(time.Millisecond), "p95-ms")
				})
			}
			evaluateSearchBenchmark(b, ctx, search)
		})
	}
	measure("192", models.UnrankedSongsForBenchmark)
	start := time.Now()
	migrator.Migrations = migrations.All[:wordIndex+1]
	if _, err := migrator.Migrate(ctx); err != nil {
		b.Fatal(err)
	}
	pages, err := db.SelectOne[int64](ctx, "pragma page_count")
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("Word index backfill: %v. Database pages after migration: %d.", time.Since(start), pages)
	measure("193", models.Songs)
}

func seedSearchBenchmark(b *testing.B, ctx context.Context) {
	b.Helper()
	seed := []struct {
		sql  string
		args []any
	}{
		{`with recursive n(i) as (select 1 union all select i+1 from n where i<500)
			insert into artists(id,name,slug,aliases)
			select i,case i when 1 then 'Raim Laode' when 2 then 'Mahalini' when 29 then 'Raiutama'
				when 3 then 'K!S' when 4 then 'U2' else printf('Artist %04d',i) end,
				printf('artist-%04d',i),case when i=71 then 'Langitlama' else '' end from n`, nil},
		{`with recursive n(i) as (select 1 union all select i+1 from n where i<100000)
			insert into songs(id,artist_id,title,slug,musical_key,genre,difficulty,chordpro,rights_note,status,language,youtube_url)
			select i,case i when 1 then 1 when 2 then 2 when 5 then 3 when 6 then 4 else i%500+1 end,
				case i when 1 then 'Komang' when 2 then 'Melawan Restu' when 3 then 'Café' when 4 then 'Cafe'
					when 5 then 'Pagi Tiba' when 6 then 'New Year’s Day' when 7 then 'Komang' when 8 then 'Raiutama'
					when 9 then 'Dewangga' when 10 then 'Cinta' else
						case when i%123=0 then printf('Dewangga %05d',i)
							when i%3=0 then printf('Cinta akustik %05d',i) else printf('Lagu akustik %05d',i) end end,
				printf('song-%05d',i),'G','Pop','Pemula',?,'Synthetic','published','Indonesia',
				case when i%5<2 then 'video-current' else '' end
			from n`, []any{strings.Repeat("[G] Practice line\n", 100)}},
		{`insert into song_collaborators(song_id,artist_id,position) select id,(id+43)%500+1,1 from songs where id%20=0`, nil},
		{`update songs set title='Komang Tribute',artist_id=1 where id=99999`, nil},
		{`insert into youtube_snapshots(song_id,youtube_url,views,views_display,approximate,captured_on)
			select id,youtube_url,id*10000,id||'',0,date('now') from songs where youtube_url<>''`, nil},
		{`insert into chart_entries(rank,artist,title,track,updated_at)
			select i,a.name,s.title,'test-track-'||i,datetime('now') from songs s
			join artists a on a.id=s.artist_id join
			(select id,i from (select id,row_number() over(order by id) as i from songs limit 100)) r on r.id=s.id`, nil},
	}
	for _, statement := range seed {
		if _, err := db.Exec(ctx, statement.sql, statement.args...); err != nil {
			b.Fatal(err)
		}
	}
}

func evaluateSearchBenchmark(b *testing.B, ctx context.Context, search func(context.Context, models.Filters) ([]models.SongCard, int, error)) {
	b.Helper()
	labels := []struct {
		query string
		ids   []int64
	}{
		{"komang", []int64{1}},
		{"raim laode komang", []int64{1}},
		{"komang raim laode", []int64{1}},
		{"komnag", []int64{1}},
		{"mahailni", []int64{2}},
		{"melawan restu", []int64{2}},
		{"café", []int64{3}},
		{"cafe", []int64{4}},
		{"k!s pagi tiba", []int64{5}},
		{"new year’s day", []int64{6}},
		{"dewangga", []int64{9}},
		{"cinta", []int64{10}},
		{"citna", []int64{10}},
		{"langitlama", []int64{99570, 99070}},
		{"zzzmissing", nil},
		{"zxqvv", nil},
	}
	top1, top3, misses, noMatch := 0, 0, 0, 0
	for _, label := range labels {
		rows, _, err := search(ctx, models.Filters{Query: label.query})
		if err != nil {
			b.Fatal(err)
		}
		if label.ids == nil {
			noMatch++
			if len(rows) == 0 {
				misses++
			}
			continue
		}
		if len(rows) > 0 && slices.Contains(label.ids, rows[0].ID) {
			top1++
		}
		if slices.ContainsFunc(rows[:min(3, len(rows))], func(row models.SongCard) bool {
			return slices.Contains(label.ids, row.ID)
		}) {
			top3++
		}
	}
	b.Logf("Labeled queries: Top-1 %d/%d, Top-3 %d/%d, correct no-match %d/%d",
		top1, len(labels)-noMatch, top3, len(labels)-noMatch, misses, noMatch)
}
