package actions

import (
	"app/models"
	"app/services"
	"app/support/chords"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
	"unicode"
)

const PublicationLimit = 30
const PublicationMinimum = 10
const PublicationGap = 10 * time.Minute

var PublicationZone = time.FixedZone("WITA", 8*60*60)

type publicationSong struct {
	SongChanges
	ID          int64
	ArtistName  string
	ChartRank   int    `json:"-"`
	Views       int64  `json:"-"`
	Pool        string `json:"-"`
	MatchTitle  string `json:"-"`
	MatchArtist string `json:"-"`
}

type PublicationSettings struct {
	Enabled       bool
	LastCheckedAt int64
	LastError     string
}

type PublicationSlot struct {
	ID, SongID, ScheduledAt, PublishedAt, VerifiedAt int64
	Day, Title, ArtistName, Slug, Status, Reason     string
	Revision, ChartRank, CurrentRevision             int
	ContentHash, VerificationError                   string
	Pool                                             string
	VerificationAttempts                             int
	ScheduledDisplay, PublishedDisplay               string `db:"-"`
}

type PublicationBlock struct {
	SongID int64  `json:"song_id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type PublicationPlan struct {
	Day      string
	Eligible int
	Target   int
	Blocked  []PublicationBlock
	Slots    []PublicationSlot
}

func PublicationState(ctx context.Context) (PublicationSettings, error) {
	return db.SelectOne[PublicationSettings](ctx, "select * from publication_settings where id=1")
}

func SetPublicationsEnabled(ctx context.Context, enabled bool) error {
	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return err
	}
	return SetPublicationState(ctx, enabled)
}

// SetPublicationState is also used by the operator-only console command.
func SetPublicationState(ctx context.Context, enabled bool) error {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = guarded

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "update publication_settings set enabled=? where id=1", enabled); err != nil {
			return err
		}
		if enabled {
			if _, err := db.Exec(ctx, "update publication_settings set last_error='' where id=1"); err != nil {
				return err
			}
			_, err := db.Exec(ctx, "update publication_slots set verification_attempts=0 where status='published' and verified_at=0 and verification_attempts>=3")
			return err
		}
		return nil
	})
}

const publicationChartRank = `coalesce((select min(c.rank) from chart_entries c where c.rank between 1 and 100 and lower(trim(c.title))=lower(trim(s.title)) and lower(trim(c.artist))=lower(trim(` + models.ArtistNames + `))),0)`

const publicationCandidateWhere = " where s.status='ready' and not exists(select 1 from publication_slots p where p.song_id=s.id and (p.status='published' or p.day>? or (p.day=? and (p.status<>'pending' or ?))))"

func publicationCandidates(ctx context.Context, includePending bool) ([]publicationSong, []PublicationBlock, error) {
	return publicationCandidatePage(ctx, includePending, 0)
}

func publicationCandidatePage(ctx context.Context, includePending bool, page int) ([]publicationSong, []PublicationBlock, error) {
	day := date.Now(ctx).In(PublicationZone).Format(time.DateOnly)
	query := "select s.*," + models.ArtistNames + " as artist_name," + publicationChartRank + " as chart_rank," + latestVideoViews + " as views,lower(trim(s.title)) as match_title,lower(trim(" + models.ArtistNames + ")) as match_artist,coalesce((select rc.origin from raw_chords rc where rc.song_id=s.id order by rc.id desc limit 1),case when trim(s.chord_reference_url)<>'' then 'reference' else 'manual' end) as pool from songs s join artists a on a.id=s.artist_id" + publicationCandidateWhere + " order by s.id"
	args := []any{day, day, !includePending}
	if page > 0 {
		query += " limit ? offset ?"
		args = append(args, 24, (page-1)*24)
	}
	rows, err := db.Select[publicationSong](ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]int64, len(rows))
	for i, s := range rows {
		ids[i] = s.ID
	}
	credits, err := models.SongCredits(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	type identity struct{ Title, Artist string }
	identities, err := db.Select[identity](ctx, "select lower(trim(s.title)) as title,lower(trim("+models.ArtistNames+")) as artist from songs s join artists a on a.id=s.artist_id where s.status in ('ready','published')")
	if err != nil {
		return nil, nil, err
	}
	counts := map[identity]int{}
	for _, value := range identities {
		counts[value]++
	}
	reviews, err := db.Select[struct {
		SongID            int64
		Origin, SourceURL string
		Reviewed          bool
	}](ctx, "select rc.song_id,rc.origin,rc.source_url,exists(select 1 from raw_chord_reviews r where r.raw_id=rc.id) as reviewed from raw_chords rc join songs s on s.id=rc.song_id where s.status='ready' and rc.id=(select max(x.id) from raw_chords x where x.song_id=s.id)")
	if err != nil {
		return nil, nil, err
	}
	sources := map[int64]string{}
	for _, song := range rows {
		sources[song.ID] = song.ChordReferenceURL
	}
	reviewBlocked := map[int64]bool{}
	for _, raw := range reviews {
		reviewBlocked[raw.SongID] = !raw.Reviewed
		if raw.Origin == "reference" && sources[raw.SongID] != raw.SourceURL {
			reviewBlocked[raw.SongID] = true
		}
	}
	eligible := []publicationSong{}
	blocked := []PublicationBlock{}
	for _, s := range rows {
		for _, a := range credits[s.ID] {
			if a.ID != s.ArtistID {
				s.CollaboratorIDs = append(s.CollaboratorIDs, a.ID)
			}
		}
		reason := ""
		if reviewBlocked[s.ID] {
			reason = "Latest raw material needs review before publication."
		} else {
			reason, err = publicationContentReason(ctx, s, true)
			if err != nil {
				return nil, nil, err
			}
			if reason == "" && counts[identity{s.MatchTitle, s.MatchArtist}] > 1 {
				reason = "Another Ready or published entry has the same artist and title."
			}
		}
		if reason != "" {
			blocked = append(blocked, PublicationBlock{s.ID, s.Title, reason})
		} else {
			eligible = append(eligible, s)
		}
	}
	return eligible, blocked, nil
}

func publicationReason(ctx context.Context, s publicationSong) (string, error) {
	if s.Status != models.SongReady {
		return "Status is no longer Ready to Publish.", nil
	}
	if err := requireRawReview(ctx, s.ID, s.SongChanges); err != nil {
		var invalid *EditorValidationError
		if errors.As(err, &invalid) {
			return "Latest raw material needs review before publication.", nil
		}
		return "", err
	}
	reason, err := publicationContentReason(ctx, s, false)
	if err != nil || reason != "" {
		return reason, err
	}
	duplicates, err := db.SelectOne[int](ctx, "select count(*) from songs s join artists a on a.id=s.artist_id where s.id<>? and s.status in ('ready','published') and lower(trim(s.title))=lower(trim(?)) and lower(trim("+models.ArtistNames+"))=lower(trim(?))", s.ID, s.Title, s.ArtistName)
	if err != nil {
		return "", err
	}
	if duplicates > 0 {
		return "Another Ready or published entry has the same artist and title.", nil
	}
	return "", nil
}

func publicationContentReason(ctx context.Context, s publicationSong, knownArtists bool) (string, error) {
	validator := validation.Validator{Rules: s.SongChanges.rules(knownArtists)}
	fields, err := validator.Validate(ctx, validation.Input{Target: &s.SongChanges})
	if err != nil {
		return "", err
	}
	if len(fields) > 0 {
		return "Required Ready fields or chord notation need review.", nil
	}
	hasLyrics := false
	for _, line := range chords.Parse(s.Chordpro) {
		for _, segment := range line.Segments {
			if strings.ContainsFunc(segment.Text, unicode.IsLetter) {
				hasLyrics = true
			}
		}
	}
	if !hasLyrics {
		return "Chord-only sheet: full lyrics still need review.", nil
	}
	for _, field := range s.EditorialFields() {
		if field.Count < field.Minimum {
			return field.lengthMessage(), nil
		}
	}
	return "", nil
}

func publicationHash(s publicationSong) string {
	b, _ := json.Marshal(s)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func orderPublicationCandidates(songs []publicationSong) {
	sort.SliceStable(songs, func(i, j int) bool {
		if songs[i].Views == songs[j].Views {
			return songs[i].ID < songs[j].ID
		}
		return songs[i].Views > songs[j].Views
	})
}

func selectPublicationCandidates(songs []publicationSong, target int, day string, counts map[string]int) []publicationSong {
	manual, reference := []publicationSong{}, []publicationSong{}
	orderPublicationCandidates(songs)
	for _, s := range songs {
		if s.Pool == "reference" {
			reference = append(reference, s)
		} else {
			manual = append(manual, s)
		}
	}
	count := min(target, len(songs))
	manualCount, referenceCount := counts["manual"], counts["reference"]
	manualWinsTie := day[len(day)-1]%2 == 0
	selected := make([]publicationSong, 0, count)
	for range count {
		preferManual := manualCount < referenceCount || (manualCount == referenceCount && manualWinsTie)
		if len(reference) == 0 || (len(manual) > 0 && preferManual) {
			selected = append(selected, manual[0])
			manual = manual[1:]
			manualCount++
		} else {
			selected = append(selected, reference[0])
			reference = reference[1:]
			referenceCount++
		}
	}
	orderPublicationCandidates(selected)
	return selected
}

func publicationTimes(now time.Time, count int) []int64 {
	local := now.In(PublicationZone)
	end := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, PublicationZone).Unix()
	start := now.Add(PublicationGap).Truncate(time.Minute).Add(time.Minute).Unix()
	minutes := int((end - 1 - start) / 60)
	if start >= end || count == 0 {
		return nil
	}
	count = min(count, PublicationLimit, minutes/10+1)
	compressed := minutes + 1 - (count-1)*9
	choices := rand.Perm(compressed)[:count]
	sort.Ints(choices)
	result := make([]int64, count)
	for i, minute := range choices {
		result[i] = start + int64(minute+i*9)*60
	}
	return result
}

func PublicationPlanForToday(ctx context.Context, persist bool) (PublicationPlan, error) {
	if persist {
		guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
		if lockErr != nil {
			return PublicationPlan{}, lockErr
		}
		defer release()
		ctx = guarded
	}

	if !persist {
		return publicationPlan(ctx, false)
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (PublicationPlan, error) {
		if _, err := db.Exec(ctx, "update publication_settings set id=id where id=1"); err != nil {
			return PublicationPlan{}, err
		}
		return publicationPlan(ctx, true)
	})
}

func publicationPlan(ctx context.Context, persist bool) (PublicationPlan, error) {
	now := date.Now(ctx)
	day := now.In(PublicationZone).Format(time.DateOnly)
	plan := PublicationPlan{Day: day}
	if persist {
		if _, err := db.Exec(ctx, "update publication_slots set status='expired',reason='Day ended before publication; no burst catch-up.' where status='pending' and day<?", day); err != nil {
			return plan, err
		}
	}
	rows, err := db.Select[struct{ Eligible, Blocked, Target int }](ctx, "select eligible,blocked,target from publication_days where day=?", day)
	if err != nil {
		return plan, err
	}
	if len(rows) > 0 {
		plan.Eligible = rows[0].Eligible
		plan.Target = rows[0].Target
		plan.Slots, err = publicationSlots(ctx, 0, "p.day=?", day)
		return plan, err
	}
	candidates, blocked, err := publicationCandidates(ctx, false)
	if err != nil {
		return plan, err
	}
	plan.Eligible, plan.Blocked = len(candidates), blocked
	plan.Target = PublicationMinimum + rand.IntN(PublicationLimit-PublicationMinimum+1)
	times := publicationTimes(now, min(plan.Target, len(candidates)))
	candidates = selectPublicationCandidates(candidates, len(times), day, nil)
	for i, at := range times {
		s := candidates[i]
		plan.Slots = append(plan.Slots, PublicationSlot{Pool: s.Pool, Day: day, SongID: s.ID, Title: s.Title, ArtistName: s.ArtistName, Slug: s.Slug, Revision: s.Revision, ChartRank: s.ChartRank, ContentHash: publicationHash(s), ScheduledAt: at, Status: "pending"})
	}
	if persist {
		if _, err := db.Exec(ctx, "insert into publication_days(day,planned_at,eligible,blocked,target)values(?,?,?,?,?)", day, now.Unix(), plan.Eligible, len(blocked), plan.Target); err != nil {
			return plan, err
		}
		for i, slot := range plan.Slots {
			result, err := db.Exec(ctx, "insert into publication_slots(day,song_id,title,artist_name,slug,revision,content_hash,scheduled_at,pool)values(?,?,?,?,?,?,?,?,?)", day, slot.SongID, slot.Title, slot.ArtistName, slot.Slug, slot.Revision, slot.ContentHash, slot.ScheduledAt, slot.Pool)
			if err != nil {
				return plan, err
			}
			plan.Slots[i].ID, err = result.LastInsertId()
			if err != nil {
				return plan, err
			}
		}
	}
	return plan, nil
}

// PrioritizePublicationPlan is operator-only; the timer never silently reshuffles saved slots.
func PrioritizePublicationPlan(ctx context.Context, persist bool) (PublicationPlan, error) {
	if persist {
		guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
		if lockErr != nil {
			return PublicationPlan{}, lockErr
		}
		defer release()
		ctx = guarded
	}

	if !persist {
		return prioritizePublicationPlan(ctx, false)
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (PublicationPlan, error) {
		if _, err := db.Exec(ctx, "update publication_settings set id=id where id=1"); err != nil {
			return PublicationPlan{}, err
		}
		return prioritizePublicationPlan(ctx, true)
	})
}

func prioritizePublicationPlan(ctx context.Context, persist bool) (PublicationPlan, error) {
	plan, err := publicationPlan(ctx, false)
	if err != nil {
		return plan, err
	}
	if len(plan.Slots) == 0 || plan.Slots[0].ID == 0 {
		return publicationPlan(ctx, persist)
	}
	candidates, blocked, err := publicationCandidates(ctx, true)
	if err != nil {
		return plan, err
	}
	plan.Blocked = blocked
	available := map[int64]publicationSong{}
	for _, song := range candidates {
		available[song.ID] = song
	}
	indices := []int{}
	for i, slot := range plan.Slots {
		song, ok := available[slot.SongID]
		if slot.Status == "pending" && slot.ScheduledAt > date.Now(ctx).Unix() && ok && song.Revision == slot.Revision && publicationHash(song) == slot.ContentHash {
			indices = append(indices, i)
		} else {
			delete(available, slot.SongID)
		}
	}
	orderPublicationCandidates(candidates)
	ordered := []publicationSong{}
	for _, i := range indices {
		pool := plan.Slots[i].Pool
		if pool == "" || pool == "legacy" {
			for _, song := range candidates {
				if song.ID == plan.Slots[i].SongID {
					pool = song.Pool
					break
				}
			}
		}
		for _, song := range candidates {
			if _, ok := available[song.ID]; ok && song.Pool == pool {
				ordered = append(ordered, song)
				delete(available, song.ID)
				break
			}
		}
	}
	if len(ordered) != len(indices) {
		return plan, fmt.Errorf("cannot reprioritize without preserving source pools; original schedule retained")
	}
	if persist {
		for _, i := range indices {
			if _, err := db.Exec(ctx, "update publication_slots set song_id=null where id=? and status='pending'", plan.Slots[i].ID); err != nil {
				return plan, err
			}
		}
	}
	for n, i := range indices {
		song := ordered[n]
		slot := &plan.Slots[i]
		slot.SongID, slot.Title, slot.ArtistName, slot.Slug = song.ID, song.Title, song.ArtistName, song.Slug
		slot.Revision, slot.ContentHash, slot.ChartRank = song.Revision, publicationHash(song), song.ChartRank
		slot.Pool = song.Pool
		if persist {
			if _, err := db.Exec(ctx, "update publication_slots set song_id=?,title=?,artist_name=?,slug=?,revision=?,content_hash=?,pool=? where id=? and status='pending'", slot.SongID, slot.Title, slot.ArtistName, slot.Slug, slot.Revision, slot.ContentHash, slot.Pool, slot.ID); err != nil {
				return plan, err
			}
		}
	}
	return plan, nil
}

func publicationSlots(ctx context.Context, limit int, where string, args ...any) ([]PublicationSlot, error) {
	query := "select p.id,coalesce(s.revision,0) as current_revision,coalesce(p.song_id,0) as song_id,p.day,p.revision,p.content_hash,p.scheduled_at,p.status,p.published_at,p.reason,p.verified_at,p.verification_attempts,p.verification_error,p.pool," + publicationChartRank + " as chart_rank,coalesce(s.title,p.title) as title,coalesce(s.slug,p.slug) as slug,coalesce(" + models.ArtistNames + ",p.artist_name) as artist_name from publication_slots p left join songs s on s.id=p.song_id left join artists a on a.id=s.artist_id where " + where + " order by p.scheduled_at,p.id"
	if limit > 0 {
		query += " limit ?"
		args = append(args, limit)
	}
	rows, err := db.Select[PublicationSlot](ctx, query, args...)
	for i := range rows {
		rows[i].ScheduledDisplay = time.Unix(rows[i].ScheduledAt, 0).In(PublicationZone).Format("02 Jan 15:04 WITA")
		if rows[i].PublishedAt > 0 {
			rows[i].PublishedDisplay = time.Unix(rows[i].PublishedAt, 0).In(PublicationZone).Format("02 Jan 15:04 WITA")
		}
	}
	return rows, err
}

func PublicationHistory(ctx context.Context) ([]PublicationSlot, error) {
	return publicationSlots(ctx, 100, "p.id in (select id from publication_slots order by id desc limit 100)")
}

func PublicationBlocks(ctx context.Context) ([]PublicationBlock, error) {
	_, blocked, err := publicationCandidates(ctx, false)
	return blocked, err
}

func PublicationBlocksPage(ctx context.Context, page int) ([]PublicationBlock, int, error) {
	day := date.Now(ctx).In(PublicationZone).Format(time.DateOnly)
	total, err := db.SelectOne[int](ctx, "select count(*) from songs s join artists a on a.id=s.artist_id"+publicationCandidateWhere, day, day, true)
	if err != nil {
		return nil, 0, err
	}
	_, blocked, err := publicationCandidatePage(ctx, false, page)
	return blocked, total, err
}

func RunPublication(ctx context.Context) (*PublicationSlot, error) {
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return nil, lockErr
	}
	defer release()
	ctx = guarded

	return db.TransactionValue(ctx, func(ctx context.Context) (*PublicationSlot, error) {
		if _, err := db.Exec(ctx, "update publication_settings set last_checked_at=? where id=1", date.Now(ctx).Unix()); err != nil {
			return nil, err
		}
		state, err := PublicationState(ctx)
		if err != nil || !state.Enabled {
			return nil, err
		}
		now := date.Now(ctx)
		plan, err := publicationPlan(ctx, true)
		if err != nil {
			return nil, err
		}

		local := now.In(PublicationZone)
		start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, PublicationZone)
		count, err := db.SelectOne[int](ctx, "select count(*) from publication_slots where status='published' and published_at>=? and published_at<?", start.Unix(), start.AddDate(0, 0, 1).Unix())
		target := plan.Target
		if target == 0 {
			target = PublicationLimit
		}
		if err != nil || count >= min(target, PublicationLimit) {
			return nil, err
		}
		last, err := db.SelectOne[int64](ctx, "select coalesce(max(published_at),0) from publication_slots where status='published'")
		if err != nil || (last > 0 && now.Unix()-last < int64(PublicationGap/time.Second)) {
			return nil, err
		}
		plan, err = fillPublicationPlan(ctx, plan)
		if err != nil {
			return nil, err
		}
		for _, slot := range plan.Slots {
			if slot.Status != "pending" || slot.ScheduledAt > now.Unix() {
				continue
			}
			if slot.SongID == 0 {
				_, err := db.Exec(ctx, "update publication_slots set status='skipped',reason='Song was removed before publication.' where id=? and status='pending'", slot.ID)
				return nil, err
			}
			s, err := db.SelectOne[publicationSong](ctx, "select s.*,"+models.ArtistNames+" as artist_name from songs s join artists a on a.id=s.artist_id where s.id=?", slot.SongID)
			if err != nil {
				return nil, err
			}
			s.CollaboratorIDs, err = models.CollaboratorIDs(ctx, s.ID)
			if err != nil {
				return nil, err
			}
			reason, err := publicationReason(ctx, s)
			if err != nil {
				return nil, err
			}
			if s.Revision != slot.Revision || publicationHash(s) != slot.ContentHash {
				reason = "Song changed after scheduling; review before a future day's selection."
			}
			if reason != "" {
				_, err := db.Exec(ctx, "update publication_slots set status='skipped',reason=? where id=? and status='pending'", reason, slot.ID)
				return nil, err
			}
			result, err := db.Exec(ctx, "update songs set status='published',revision=revision+1,updated_at=? where id=? and status='ready' and revision=?", now.UTC().Format("2006-01-02 15:04:05"), s.ID, slot.Revision)
			if err != nil {
				return nil, err
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				return nil, fmt.Errorf("song changed while publishing: %w", ErrEditConflict)
			}
			if _, err := db.Exec(ctx, "update publication_slots set status='published',published_at=? where id=? and status='pending'", now.Unix(), slot.ID); err != nil {
				return nil, err
			}
			slot.Status, slot.PublishedAt = "published", now.Unix()
			return &slot, nil
		}
		return nil, nil
	})
}
