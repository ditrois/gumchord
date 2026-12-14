package actions

import (
	"app/models"
	"context"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"math/rand/v2"
	"sort"
	"time"
)

func fillPublicationPlan(ctx context.Context, plan PublicationPlan) (PublicationPlan, error) {
	if plan.Target == 0 {
		return plan, nil
	}
	counts, active := publicationPoolCounts(plan.Slots)
	if active >= min(plan.Target, PublicationLimit) {
		return plan, nil
	}
	songs, _, err := publicationCandidates(ctx, false)
	if err != nil {
		return plan, err
	}
	orderPublicationCandidates(songs)
	selected := []publicationSong{}
	for active+len(selected) < min(plan.Target, PublicationLimit) {
		found := -1
		for i, song := range songs {
			pool := song.Pool
			other := "manual"
			if pool == "manual" {
				other = "reference"
			}
			if counts[pool] <= counts[other] {
				found = i
				break
			}
		}
		if found < 0 {
			break
		}
		selected = append(selected, songs[found])
		counts[songs[found].Pool]++
		songs = append(songs[:found], songs[found+1:]...)
	}
	times := availablePublicationTimes(date.Now(ctx), len(selected), plan.Slots)
	// Truncate selection in source order so a short day cannot unbalance its pools.
	selected = selected[:len(times)]
	orderPublicationCandidates(selected)
	for i, song := range selected {
		slot, err := insertPublicationSlot(ctx, plan.Day, song, times[i], 0)
		if err != nil {
			return plan, err
		}
		plan.Slots = append(plan.Slots, slot)
	}
	sort.Slice(plan.Slots, func(i, j int) bool {
		if plan.Slots[i].ScheduledAt == plan.Slots[j].ScheduledAt {
			return plan.Slots[i].ID < plan.Slots[j].ID
		}
		return plan.Slots[i].ScheduledAt < plan.Slots[j].ScheduledAt
	})
	return plan, nil
}

func publicationPoolCounts(slots []PublicationSlot) (map[string]int, int) {
	counts := map[string]int{}
	active := 0
	for _, slot := range slots {
		if slot.Status == "pending" || slot.Status == "published" {
			counts[slot.Pool]++
			active++
		}
	}
	return counts, active
}

func availablePublicationTimes(now time.Time, count int, slots []PublicationSlot) []int64 {
	if count <= 0 {
		return nil
	}
	local := now.In(PublicationZone)
	end := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, PublicationZone).Unix()
	start := now.Add(PublicationGap).Truncate(time.Minute).Add(time.Minute).Unix()
	choices := []int64{}
	for at := start; at < end; at += 60 {
		available := true
		for _, slot := range slots {
			occupied := slot.ScheduledAt
			if slot.Status == "published" {
				occupied = slot.PublishedAt
			} else if slot.Status != "pending" {
				continue
			}
			distance := at - occupied
			if distance > -600 && distance < 600 {
				available = false
				break
			}
		}
		if available {
			choices = append(choices, at)
			at += 9 * 60
		}
	}
	count = min(count, len(choices))
	result := make([]int64, count)
	for i, index := range rand.Perm(len(choices))[:count] {
		result[i] = choices[index]
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func insertPublicationSlot(ctx context.Context, day string, song publicationSong, at, retryOf int64) (PublicationSlot, error) {
	slot := PublicationSlot{Day: day, SongID: song.ID, Title: song.Title, ArtistName: song.ArtistName, Slug: song.Slug, Revision: song.Revision, ContentHash: publicationHash(song), Pool: song.Pool, ScheduledAt: at, Status: "pending"}
	result, err := db.Exec(ctx, "insert into publication_slots(day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,pool,retry_of)values(?,?,?,?,?,?,?,?,?,nullif(?,0))", day, slot.SongID, slot.Title, slot.ArtistName, slot.Slug, slot.Revision, slot.ContentHash, at, slot.Pool, retryOf)
	if err != nil {
		return slot, err
	}
	slot.ID, err = result.LastInsertId()
	return slot, err
}

func RetryPublication(ctx context.Context, slotID int64, revision int) error {
	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "update publication_settings set id=id where id=1"); err != nil {
			return err
		}
		original, err := db.SelectOne[PublicationSlot](ctx, "select id,coalesce(song_id,0) as song_id,status from publication_slots where id=?", slotID)
		if err != nil {
			return err
		}
		if original.SongID == 0 || (original.Status != "skipped" && original.Status != "expired") {
			return invalidArtist("publication", "Hanya lagu yang dilewati atau kedaluwarsa dapat dijadwalkan ulang.")
		}
		queued, err := db.SelectOne[int](ctx, "select count(*) from publication_slots where retry_of=? and status='pending'", slotID)
		if err != nil || queued > 0 {
			return err
		}
		song, err := db.SelectOne[publicationSong](ctx, "select s.*,"+models.ArtistNames+" as artist_name,coalesce((select rc.origin from raw_chords rc where rc.song_id=s.id order by rc.id desc limit 1),case when trim(s.chord_reference_url)<>'' then 'reference' else 'manual' end) as pool from songs s join artists a on a.id=s.artist_id where s.id=?", original.SongID)
		if err != nil {
			return err
		}
		if song.Revision != revision {
			return fmt.Errorf("retry publication: %w", ErrEditConflict)
		}
		song.CollaboratorIDs, err = models.CollaboratorIDs(ctx, song.ID)
		if err != nil {
			return err
		}
		reason, err := publicationReason(ctx, song)
		if err != nil {
			return err
		}
		if reason != "" {
			return invalidArtist("publication", reason)
		}
		active, err := db.SelectOne[int](ctx, "select count(*) from publication_slots where song_id=? and status in ('pending','published')", song.ID)
		if err != nil {
			return err
		}
		if active > 0 {
			return invalidArtist("publication", "Lagu sudah dijadwalkan atau diterbitkan.")
		}
		plan, err := publicationPlan(ctx, true)
		if err != nil {
			return err
		}
		for _, slot := range plan.Slots {
			if slot.SongID == song.ID && slot.Status == "pending" {
				return nil
			}
		}
		counts, total := publicationPoolCounts(plan.Slots)
		if plan.Target == 0 || total >= min(plan.Target, PublicationLimit) {
			return invalidArtist("publication", "Target hari ini sudah penuh atau berasal dari jadwal lama. Tunggu pemilihan hari berikutnya.")
		}
		other := "manual"
		if song.Pool == "manual" {
			other = "reference"
		}
		if counts[song.Pool] > counts[other] {
			return invalidArtist("publication", "Jadwalkan kelompok sumber lainnya dahulu agar jumlah tetap seimbang.")
		}
		times := availablePublicationTimes(date.Now(ctx), 1, plan.Slots)
		if len(times) == 0 {
			return invalidArtist("publication", "Waktu hari ini tidak cukup. Lagu Ready dapat dipilih pada hari berikutnya.")
		}
		_, err = insertPublicationSlot(ctx, plan.Day, song, times[0], original.ID)
		return err
	})
}
