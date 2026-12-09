package actions

import (
	"app/models"
	"context"
	"errors"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type BacklogInput struct {
	ChordReferenceURL string  `json:"chord_reference_url"`
	CollaboratorIDs   []int64 `json:"collaborator_ids"`
	Language          string  `json:"language"`
	Title             string  `json:"title"`
	Artist            string  `json:"artist"`
	YouTubeURL        string  `json:"youtube_url"`
	ViewsDisplay      string  `json:"views_display"`
	CapturedOn        string  `json:"captured_on"`
	PublishedOn       string  `json:"published_on"`
	PublishedAge      string  `json:"published_age"`
}

func (f *BacklogInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Language, rule.Required, rule.In(models.Languages()...)),
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Artist, rule.Required, rule.Max(160)),
		rule.Field(&f.CollaboratorIDs, rule.Max(9), rule.Each(rule.Distinct, model.Exists[models.Artist]())),
		rule.Field(&f.YouTubeURL, rule.Required, rule.Max(2048), rule.Func(validYouTubeURL)),
		rule.Field(&f.ChordReferenceURL, rule.Max(2048), rule.URLSchemes("https")),
	)
}

func AddBacklogSong(ctx context.Context, f BacklogInput) (int64, bool, error) {
	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return 0, false, err
	}
	f.Title, f.Artist = str.Squish(f.Title), str.Squish(f.Artist)
	if err := validateChanges(ctx, &f); err != nil {
		return 0, false, err
	}
	videoURL, err := CanonicalYouTubeURL(f.YouTubeURL)
	if err != nil {
		return 0, false, err
	}
	snapshot := YouTubeSnapshotInput{YouTubeURL: videoURL, ViewsDisplay: f.ViewsDisplay, CapturedOn: f.CapturedOn, PublishedOn: f.PublishedOn, PublishedAge: f.PublishedAge}
	if snapshot.ViewsDisplay != "" {
		if snapshot.CapturedOn == "" {
			snapshot.CapturedOn = date.Now(ctx).In(time.FixedZone("WITA", 8*60*60)).Format(time.DateOnly)
		}
		if err := validateChanges(ctx, &snapshot); err != nil {
			return 0, false, err
		}
	}
	var songID int64
	var added bool
	saveSong := func(ctx context.Context) error {
		artistID, err := backlogArtist(ctx, f.Artist)
		if err != nil {
			return err
		}
		matches, err := db.Select[struct {
			ID        int64
			Title     string
			InBacklog bool
			Status    string
		}](ctx, "select id,title,in_backlog,status from songs where artist_id=? order by id", artistID)
		if err != nil {
			return err
		}
		for _, existing := range matches {
			if !strings.EqualFold(str.Squish(existing.Title), f.Title) {
				continue
			}
			songID = existing.ID
			if existing.InBacklog || existing.Status == models.SongPublished || existing.Status == models.SongReady {
				return nil
			}
			now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
			_, err = db.Exec(ctx, "update songs set in_backlog=1,youtube_url=?,revision=revision+1,updated_at=? where id=?", videoURL, now, songID)
			added = err == nil
			return err
		}
		slug, err := backlogSlug(ctx, "songs", f.Artist+" "+f.Title)
		if err != nil {
			return err
		}
		songID, err = SaveSong(ctx, 0, SongChanges{ChordReferenceURL: f.ChordReferenceURL, CollaboratorIDs: f.CollaboratorIDs, Language: f.Language, Title: f.Title, ArtistID: artistID, Slug: slug, Status: "draft", YouTubeURL: videoURL, SourceURL: videoURL})
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, "update songs set in_backlog=1 where id=?", songID)
		added = err == nil
		return err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := saveSong(ctx); err != nil {
			return err
		}
		if snapshot.ViewsDisplay != "" {
			return RecordYouTubeSnapshot(ctx, songID, snapshot)
		}
		return nil
	})
	return songID, added, err
}

func backlogArtist(ctx context.Context, name string) (int64, error) {
	base := str.Slug(str.ASCII(name))
	rows, err := db.Select[struct {
		ID   int64
		Name string
	}](ctx, "select a.id,a.name from artists a where (a.name=? collate nocase or a.slug=?) and not exists(select 1 from artist_redirects r where r.old_slug=a.slug) order by a.id", name, base)
	if err != nil {
		return 0, err
	}
	for _, artist := range rows {
		if strings.EqualFold(str.Squish(artist.Name), name) {
			return artist.ID, nil
		}
	}
	slug, err := backlogSlug(ctx, "artists", name)
	if err != nil {
		return 0, err
	}
	return SaveArtist(ctx, 0, ArtistChanges{Name: name, Slug: slug})
}

func backlogSlug(ctx context.Context, table, name string) (string, error) {
	base := str.Slug(str.ASCII(name))
	if len(base) > 130 {
		base = strings.TrimRight(base[:130], "-")
	}
	if base == "" {
		base = "lagu"
	}
	for i := 1; i <= 1000; i++ {
		slug := base
		if i > 1 {
			slug += "-" + strconv.Itoa(i)
		}
		exists, err := db.Table(table).WhereEq("slug", slug).Exists(ctx)
		if err != nil {
			return "", err
		}
		if !exists {
			return slug, nil
		}
	}
	return "", fmt.Errorf("cannot allocate an unused slug")
}

var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func CanonicalYouTubeURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Port() != "" {
		return "", errors.New("invalid YouTube video URL")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", errors.New("invalid YouTube query")
	}
	var id string
	path := strings.Trim(u.Path, "/")
	switch strings.ToLower(u.Host) {
	case "youtu.be", "www.youtu.be":
		id = path
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
		if path == "watch" && len(query["v"]) == 1 {
			id = query.Get("v")
		} else if parts := strings.Split(path, "/"); len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed") {
			id = parts[1]
		}
	}
	if !youtubeID.MatchString(id) {
		return "", errors.New("invalid YouTube video ID")
	}
	return "https://www.youtube.com/watch?v=" + id, nil
}

func validYouTubeURL(ctx context.Context, f validation.Field) error {
	if f.String() == "" {
		return nil
	}
	if _, err := CanonicalYouTubeURL(f.String()); err != nil {
		return f.Fail("Masukkan link video YouTube yang valid, bukan link playlist atau kanal.")
	}
	return nil
}
