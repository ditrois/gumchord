package actions

import (
	"app/models"
	"context"
	"crypto/sha256"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"strings"
)

type RawChord struct {
	ID, SongID, CapturedAt                               int64
	SongRevision                                         int
	Origin, Body, SourceURL, ContentHash, PermissionNote string
	Reviewed                                             bool
}

type RawChordInput struct {
	Revision int    `json:"revision"`
	Body     string `json:"raw_chords"`
	TaskID   int64  `json:"task_id"`
}

type ChordTaskInput struct {
	Revision     int    `json:"revision"`
	Body         string `json:"raw_chords"`
	ReferenceURL string `json:"reference_url"`
	TaskID       int64  `json:"task_id"`
}

func (f *ChordTaskInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TaskID, rule.Min(0)),
		rule.Field(&f.Revision, rule.Min(1)),
		rule.Field(&f.Body, rule.Max(100000), rule.Func(func(_ context.Context, field validation.Field) error {
			if strings.TrimSpace(field.String()) == "" && strings.TrimSpace(f.ReferenceURL) == "" {
				return field.Fail("Isi URL referensi chord atau chord dan lirik mentah.")
			}
			return nil
		})),
		rule.Field(&f.ReferenceURL, rule.Max(2048), rule.When(f.ReferenceURL != "", rule.URLSchemes("https"))),
	)
}

func SubmitChordTask(ctx context.Context, songID int64, f ChordTaskInput) (int64, error) {
	if f.ReferenceURL == "" {
		return SubmitRawChord(ctx, songID, RawChordInput{Revision: f.Revision, Body: f.Body, TaskID: f.TaskID})
	}
	if err := auth.Authorize(ctx, models.SubmitChords()); err != nil {
		return 0, err
	}
	if err := validateChanges(ctx, &f); err != nil {
		return 0, err
	}
	u := models.CurrentUser(ctx)
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		if _, err := db.Exec(ctx, "update chord_workflow_lock set id=id where id=1"); err != nil {
			return 0, err
		}
		s, err := db.SelectOne[struct {
			Status, Chordpro, ChordReferenceURL string
			Revision                            int
			InBacklog, Dismissed                bool
		}](ctx, "select status,chordpro,chord_reference_url,revision,in_backlog,exists(select 1 from chord_task_dismissals d where d.song_id=songs.id and d.restored_at=0) as dismissed from songs where id=?", songID)
		if err != nil {
			return 0, err
		}
		if s.Revision != f.Revision || s.Status != "draft" || !s.InBacklog || s.Dismissed || strings.TrimSpace(s.Chordpro) != "" || strings.TrimSpace(s.ChordReferenceURL) != "" {
			return 0, ErrEditConflict
		}
		if f.TaskID > 0 {
			n, err := db.SelectOne[int](ctx, "select count(*) from chord_task_songs ts join chord_tasks t on t.id=ts.task_id where t.kind='prema' and ts.task_id=? and ts.song_id=?", f.TaskID, songID)
			if err != nil {
				return 0, err
			}
			if n != 1 {
				return 0, ErrEditConflict
			}
		}
		raw, err := LatestRawChord(ctx, songID)
		if err != nil {
			return 0, err
		}
		if raw.ID != 0 {
			return 0, ErrEditConflict
		}
		now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
		if strings.TrimSpace(f.Body) == "" {
			result, err := db.Exec(ctx, "update songs set chord_reference_url=?,revision=revision+1,updated_at=? where id=? and revision=?", strings.TrimSpace(f.ReferenceURL), now, songID, f.Revision)
			if err != nil {
				return 0, err
			}
			n, err := result.RowsAffected()
			if err != nil || n != 1 {
				return 0, ErrEditConflict
			}
			return 0, nil
		}
		rawID, err := insertRawChord(ctx, songID, f.Revision, "manual", f.Body, strings.TrimSpace(f.ReferenceURL), "Owner-authorized contributor submission", &u.ID)
		if err != nil {
			return 0, err
		}
		result, err := db.Exec(ctx, "update songs set chord_reference_url=? where id=? and revision=?", strings.TrimSpace(f.ReferenceURL), songID, f.Revision+1)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return 0, ErrEditConflict
		}
		return rawID, nil
	})
}

func DismissChordTaskSong(ctx context.Context, songID, taskID int64, revision int) error {
	if err := auth.Authorize(ctx, models.SubmitChords()); err != nil {
		return err
	}
	u := models.CurrentUser(ctx)
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "update chord_workflow_lock set id=id where id=1"); err != nil {
			return err
		}
		s, err := db.SelectOne[struct {
			Status, Chordpro, ChordReferenceURL string
			Revision                            int
			InBacklog, Dismissed                bool
		}](ctx, "select status,chordpro,chord_reference_url,revision,in_backlog,exists(select 1 from chord_task_dismissals d where d.song_id=songs.id and d.restored_at=0) as dismissed from songs where id=?", songID)
		if err != nil {
			return err
		}
		if s.Revision != revision || s.Status != "draft" || !s.InBacklog || s.Dismissed || strings.TrimSpace(s.Chordpro) != "" || strings.TrimSpace(s.ChordReferenceURL) != "" {
			return ErrEditConflict
		}
		raw, err := LatestRawChord(ctx, songID)
		if err != nil {
			return err
		}
		if raw.ID != 0 {
			return ErrEditConflict
		}
		if taskID > 0 {
			n, err := db.SelectOne[int](ctx, "select count(*) from chord_task_songs ts join chord_tasks t on t.id=ts.task_id where t.kind='prema' and ts.task_id=? and ts.song_id=?", taskID, songID)
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrEditConflict
			}
		}
		_, err = db.Exec(ctx, "insert into chord_task_dismissals(song_id,task_id,dismissed_by,dismissed_at) values(?,?,?,?)", songID, nullableTaskID(taskID), u.ID, date.Now(ctx).Unix())
		return err
	})
}

func RestoreChordTaskSong(ctx context.Context, songID int64) error {
	if err := auth.Authorize(ctx, models.SubmitChords()); err != nil {
		return err
	}
	u := models.CurrentUser(ctx)
	result, err := db.Exec(ctx, "update chord_task_dismissals set restored_by=?,restored_at=? where id=(select max(id) from chord_task_dismissals where song_id=? and restored_at=0) and restored_at=0", u.ID, date.Now(ctx).Unix(), songID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrEditConflict
	}
	return nil
}

func nullableTaskID(taskID int64) any {
	if taskID == 0 {
		return nil
	}
	return taskID
}

func (f *RawChordInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.TaskID, rule.Min(0)), rule.Field(&f.Revision, rule.Min(1)), rule.Field(&f.Body, rule.Required, rule.Max(100000), rule.Func(func(_ context.Context, field validation.Field) error {
		if strings.TrimSpace(field.String()) == "" {
			return field.Fail("Isi chord dan lirik mentah sebelum menyerahkan.")
		}
		return nil
	})))
}

const latestRawID = `(select max(rc.id) from raw_chords rc where rc.song_id=s.id)`
const latestVideoViews = `coalesce((select y.views from youtube_snapshots y where y.song_id=s.id and y.youtube_url=s.youtube_url order by y.captured_on desc,y.id desc limit 1),-1)`
const manualChordQueue = `s.status='draft' and s.in_backlog=1 and trim(s.chordpro)='' and trim(s.chord_reference_url)='' and not exists(select 1 from raw_chords rc where rc.song_id=s.id) and not exists(select 1 from chord_task_dismissals d where d.song_id=s.id and d.restored_at=0)`

func LatestRawChord(ctx context.Context, songID int64) (RawChord, error) {
	rows, err := db.Select[RawChord](ctx, `select rc.*,exists(select 1 from raw_chord_reviews r where r.raw_id=rc.id) as reviewed from raw_chords rc where song_id=? order by id desc limit 1`, songID)
	if err != nil || len(rows) == 0 {
		return RawChord{}, err
	}
	return rows[0], nil
}

func SubmitRawChord(ctx context.Context, songID int64, f RawChordInput) (int64, error) {
	if err := auth.Authorize(ctx, models.SubmitChords()); err != nil {
		return 0, err
	}
	if err := validateChanges(ctx, &f); err != nil {
		return 0, err
	}
	if f.TaskID > 0 {
		n, err := db.SelectOne[int](ctx, "select count(*) from chord_task_songs ts join chord_tasks t on t.id=ts.task_id where t.kind='prema' and ts.task_id=? and ts.song_id=?", f.TaskID, songID)
		if err != nil {
			return 0, err
		}
		if n != 1 {
			return 0, ErrEditConflict
		}
	}
	u := models.CurrentUser(ctx)
	return saveRawChord(ctx, songID, f.Revision, "manual", f.Body, "", "Owner-authorized contributor submission", &u.ID)
}

func saveRawChord(ctx context.Context, songID int64, revision int, origin, body, sourceURL, permission string, userID *int64) (int64, error) {
	if strings.TrimSpace(body) == "" || len(body) > 400000 || len([]rune(body)) > 100000 || strings.TrimSpace(permission) == "" {
		return 0, fmt.Errorf("raw chord content and permission are required within size limits")
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		if _, err := db.Exec(ctx, "update chord_workflow_lock set id=id where id=1"); err != nil {
			return 0, err
		}
		s, err := db.SelectOne[struct {
			Status, Chordpro, ChordReferenceURL string
			Revision                            int
			InBacklog, Dismissed                bool
		}](ctx, "select status,chordpro,chord_reference_url,revision,in_backlog,exists(select 1 from chord_task_dismissals d where d.song_id=songs.id and d.restored_at=0) as dismissed from songs where id=?", songID)
		if err != nil {
			return 0, err
		}
		if s.Revision != revision || s.Status != "draft" || strings.TrimSpace(s.Chordpro) != "" || s.Dismissed {
			return 0, ErrEditConflict
		}
		if origin == "manual" && (!s.InBacklog || strings.TrimSpace(s.ChordReferenceURL) != "") || origin == "reference" && s.ChordReferenceURL != sourceURL {
			return 0, ErrEditConflict
		}
		raw, err := LatestRawChord(ctx, songID)
		if err != nil {
			return 0, err
		}
		if raw.ID != 0 && (origin != "reference" || raw.SourceURL == sourceURL) {
			return 0, ErrEditConflict
		}
		return insertRawChord(ctx, songID, revision, origin, body, sourceURL, permission, userID)
	})
}

func insertRawChord(ctx context.Context, songID int64, revision int, origin, body, sourceURL, permission string, userID *int64) (int64, error) {
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
	result, err := db.Exec(ctx, `insert into raw_chords(song_id,origin,body,source_url,content_hash,permission_note,submitted_by,song_revision,captured_at)values(?,?,?,?,?,?,?,?,?)`, songID, origin, body, sourceURL, hash, permission, userID, revision+1, date.Now(ctx).Unix())
	if err != nil {
		return 0, err
	}
	updated, err := db.Exec(ctx, "update songs set revision=revision+1,updated_at=? where id=? and revision=?", date.Now(ctx).UTC().Format("2006-01-02 15:04:05"), songID, revision)
	if err != nil {
		return 0, err
	}
	n, err := updated.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, ErrEditConflict
	}
	return result.LastInsertId()
}

func ReviewRawChord(ctx context.Context, songID, rawID int64, revision int) error {
	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		s, err := db.SelectOne[struct {
			Chordpro, Status, ChordReferenceURL string
			Revision                            int
		}](ctx, "select chordpro,status,chord_reference_url,revision from songs where id=?", songID)
		if err != nil {
			return err
		}
		raw, err := LatestRawChord(ctx, songID)
		if err != nil {
			return err
		}
		if raw.ID == 0 || raw.ID != rawID || s.Revision != revision || strings.TrimSpace(s.Chordpro) == "" || s.Status != "draft" || raw.Origin == "reference" && raw.SourceURL != s.ChordReferenceURL {
			return ErrEditConflict
		}
		u := models.CurrentUser(ctx)
		_, err = db.Exec(ctx, "insert into raw_chord_reviews(raw_id,reviewed_by,reviewed_at,song_revision)values(?,?,?,?) on conflict(raw_id) do nothing", raw.ID, u.ID, date.Now(ctx).Unix(), revision)
		return err
	})
}

func requireRawReview(ctx context.Context, songID int64, f SongChanges) error {
	if f.Status == "draft" {
		return nil
	}
	raw, err := LatestRawChord(ctx, songID)
	if err != nil {
		return err
	}
	if raw.ID != 0 && (!raw.Reviewed || raw.Origin == "reference" && raw.SourceURL != f.ChordReferenceURL) {
		return invalidArtist("chordpro", "Bahan mentah terbaru belum direview. Selesaikan pemeriksaan di Tugas Review Chord sebelum Ready.")
	}
	return nil
}
