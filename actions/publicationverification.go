package actions

import (
	"app/services"
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func VerifyPublication(ctx context.Context) error {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = guarded

	now := date.Now(ctx).Unix()
	slots, err := publicationSlots(ctx, 1, "p.status='published' and p.verified_at=0 and p.verification_attempts<3 and p.published_at<=? and s.status='published'", now-6*60)
	if err != nil || len(slots) == 0 {
		return err
	}
	slot := slots[0]
	check, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	err = verifyPublishedPage(check, slot)
	if err == nil {
		_, err = db.Exec(ctx, "update publication_slots set verified_at=?,verification_error='' where id=? and verified_at=0", now, slot.ID)
		return err
	}
	message := "Public page verification failed: " + err.Error()
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "update publication_slots set verification_attempts=verification_attempts+1,verification_error=? where id=? and verified_at=0", message, slot.ID); err != nil {
			return err
		}
		attempts, err := db.SelectOne[int](ctx, "select verification_attempts from publication_slots where id=?", slot.ID)
		if err != nil {
			return err
		}
		if attempts >= 3 {
			_, err = db.Exec(ctx, "update publication_settings set enabled=false,last_error=? where id=1", fmt.Sprintf("Publishing paused after three failed checks for %s. %s", slot.Title, message))
		}
		return err
	})
}

func verifyPublishedPage(ctx context.Context, slot PublicationSlot) error {
	base := strings.TrimRight(config.From(ctx).App.URL, "/")
	checks := []struct{ Path, Contains string }{
		{"/chord/" + slot.Slug, `/chord/` + slot.Slug},
		{"/chord?q=" + url.QueryEscape(slot.Title), `/chord/` + slot.Slug},
		{"/sitemap.xml", `/chord/` + slot.Slug + `</loc>`},
		{"/api/v1/songs/" + slot.Slug, ""},
	}
	for _, check := range checks {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+check.Path, nil)
		if err != nil {
			return fmt.Errorf("invalid public URL")
		}
		req.Header.Set("User-Agent", "GumChord-Publication-Check/1.0")
		response, err := services.From(ctx).HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("request failed for %s", check.Path)
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
		response.Body.Close()
		if readErr != nil || len(body) > 4<<20 || response.StatusCode != http.StatusOK {
			return fmt.Errorf("%s returned %d or an invalid body", check.Path, response.StatusCode)
		}
		if check.Contains != "" {
			if !strings.Contains(string(body), check.Contains) {
				return fmt.Errorf("song is missing from %s", check.Path)
			}
		} else {
			var result struct {
				Data struct {
					Slug string `json:"slug"`
				} `json:"data"`
			}
			if json.Unmarshal(body, &result) != nil || result.Data.Slug != slot.Slug {
				return fmt.Errorf("API did not return the published song")
			}
		}
	}
	return nil
}
