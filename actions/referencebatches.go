package actions

import (
	"app/services"
	"app/support/chordsource"
	"context"
	"crypto/sha256"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
)

const MaxDirectReferenceBatch = 10
const MaxDirectReferenceManifest = 5 << 20

type DirectReferenceDraft struct {
	ID, RawID          int64
	Revision           int
	Title, Artist, URL string
	Hash               string
}

type DirectReferenceBatch struct {
	Rows         []DirectReferenceDraft
	Digest       string
	ManifestHash string
}

type DirectReferenceManifestEntry struct {
	SongID      int64  `json:"song_id"`
	SourceURL   string `json:"source_url"`
	SourceTitle string `json:"source_title"`
	Chart       string `json:"chart"`
}

type directReferenceChart struct {
	DirectReferenceDraft
	body        string
	fingerprint [32]byte
}

var ErrDirectReferenceBatch = errors.New("reference batch held")

func DirectReferenceIDs(input string) ([]int64, error) {
	parts := strings.FieldsFunc(input, func(r rune) bool { return strings.ContainsRune(", \r\n\t", r) })
	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || part != strconv.FormatInt(id, 10) {
			return nil, holdReferenceBatch("Masukkan hanya ID lagu berupa angka, dipisahkan koma atau baris.")
		}
		ids = append(ids, id)
	}
	return ids, checkDirectReferenceIDs(ids)
}

func PreviewDirectReferences(ctx context.Context, ids []int64, manifest io.Reader) (DirectReferenceBatch, error) {
	batch, charts, err := prepareDirectReferenceBatch(ctx, ids, manifest)
	if err != nil {
		return DirectReferenceBatch{}, err
	}
	if err := db.Transaction(ctx, func(ctx context.Context) error { return checkDirectReferenceBatch(ctx, charts) }); err != nil {
		return DirectReferenceBatch{}, err
	}
	return batch, nil
}

func SaveDirectReferences(ctx context.Context, ids []int64, manifest io.Reader, digest, permission string, userID int64) (DirectReferenceBatch, error) {
	permission = strings.TrimSpace(permission)
	if userID < 1 || permission == "" || utf8.RuneCountInString(permission) > 500 || len(digest) != 64 {
		return DirectReferenceBatch{}, holdReferenceBatch("Pratinjau dan catatan izin sumber diperlukan.")
	}
	batch, charts, err := prepareDirectReferenceBatch(ctx, ids, manifest)
	if err != nil {
		return DirectReferenceBatch{}, err
	}
	if batch.Digest != digest {
		return DirectReferenceBatch{}, holdReferenceBatch("Data lagu atau isi bagan berubah sejak pratinjau. Buat pratinjau baru.")
	}
	if batch.ManifestHash != "" {
		permission += "\nOperator-verified manifest SHA-256: " + batch.ManifestHash
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (DirectReferenceBatch, error) {
		if _, err := db.Exec(ctx, "update chord_workflow_lock set id=id where id=1"); err != nil {
			return DirectReferenceBatch{}, err
		}
		if err := checkDirectReferenceBatch(ctx, charts); err != nil {
			return DirectReferenceBatch{}, err
		}
		for i, chart := range charts {
			id, err := insertRawChord(ctx, chart.ID, chart.Revision, "reference", chart.body, chart.URL, permission, &userID)
			if err != nil {
				return DirectReferenceBatch{}, err
			}
			batch.Rows[i].RawID = id
		}
		return batch, nil
	})
}

func prepareDirectReferenceBatch(ctx context.Context, ids []int64, manifest io.Reader) (DirectReferenceBatch, []directReferenceChart, error) {
	if err := checkDirectReferenceIDs(ids); err != nil {
		return DirectReferenceBatch{}, nil, err
	}
	var batch DirectReferenceBatch
	var charts []directReferenceChart
	var fileEntries []DirectReferenceManifestEntry
	if manifest != nil {
		content, err := io.ReadAll(io.LimitReader(manifest, MaxDirectReferenceManifest+1))
		if err != nil || len(content) > MaxDirectReferenceManifest || !utf8.Valid(content) || jsonv2.Unmarshal(content, &fileEntries, jsonv2.RejectUnknownMembers(true)) != nil {
			return DirectReferenceBatch{}, nil, holdReferenceBatch("Manifest harus berupa JSON valid (maksimum 5 MiB).")
		}
		if len(fileEntries) != len(ids) {
			return DirectReferenceBatch{}, nil, holdReferenceBatch("Jumlah lagu pada manifest tidak sama dengan daftar ID.")
		}
		batch.ManifestHash = fmt.Sprintf("%x", sha256.Sum256(content))
	}
	seenSources := map[string]bool{}
	for _, id := range ids {
		row, err := directReferenceDraft(ctx, id)
		if err != nil {
			return DirectReferenceBatch{}, nil, err
		}
		if seenSources[row.URL] {
			return DirectReferenceBatch{}, nil, holdReferenceBatch("Lagu #%d memakai URL yang sama dengan lagu lain di batch.", id)
		}
		seenSources[row.URL] = true
		batch.Rows = append(batch.Rows, row)
	}
	for i, row := range batch.Rows {
		var body string
		if manifest != nil {
			entry := fileEntries[i]
			if entry.SongID != row.ID || entry.SourceURL != row.URL || len(entry.SourceTitle) > 500 || !chordsource.MatchesIdentity(entry.SourceTitle, row.Title, row.Artist) {
				return DirectReferenceBatch{}, nil, holdReferenceBatch("Identitas atau URL lagu #%d tidak sama dengan manifest.", row.ID)
			}
			body = entry.Chart
		} else {
			var err error
			body, err = chordsource.Fetch(ctx, services.From(ctx).ChordHTTP, row.URL, row.Title, row.Artist)
			if err != nil {
				return DirectReferenceBatch{}, nil, holdReferenceBatch("Sumber lagu #%d tidak lulus pemeriksaan: %v", row.ID, err)
			}
		}
		key, ok := researchFingerprint(body)
		if !ok || len(body) > 400000 || !utf8.ValidString(body) || chartExcerpt.MatchString(body) {
			return DirectReferenceBatch{}, nil, holdReferenceBatch("Bagan lagu #%d tidak memenuhi pemeriksaan chord dan lirik mentah.", row.ID)
		}
		row.Hash = fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
		batch.Rows[i] = row
		charts = append(charts, directReferenceChart{row, body, key})
	}
	encoded, err := json.Marshal(batch.Rows)
	if err != nil {
		return DirectReferenceBatch{}, nil, err
	}
	batch.Digest = fmt.Sprintf("%x", sha256.Sum256(append(encoded, batch.ManifestHash...)))
	return batch, charts, nil
}

func checkDirectReferenceIDs(ids []int64) error {
	if len(ids) < 1 || len(ids) > MaxDirectReferenceBatch {
		return holdReferenceBatch("Pilih 1–%d ID lagu.", MaxDirectReferenceBatch)
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id < 1 || seen[id] {
			return holdReferenceBatch("Setiap ID lagu harus positif dan unik.")
		}
		seen[id] = true
	}
	return nil
}

func directReferenceDraft(ctx context.Context, id int64) (DirectReferenceDraft, error) {
	rows, err := db.Select[DirectReferenceDraft](ctx, `select s.id,s.revision,s.title,a.name as artist,s.chord_reference_url as url
		from songs s join artists a on a.id=s.artist_id where s.id=? and s.status='draft' and s.in_backlog=1
		and trim(s.chordpro)='' and not exists(select 1 from raw_chords rc where rc.song_id=s.id)`, id)
	if err != nil {
		return DirectReferenceDraft{}, err
	}
	if len(rows) != 1 || chordsource.ValidateURL(rows[0].URL) != nil {
		return DirectReferenceDraft{}, holdReferenceBatch("Lagu #%d bukan Draft kosong dengan URL sumber yang diizinkan, atau sudah mempunyai bahan mentah.", id)
	}
	return rows[0], nil
}

func checkDirectReferenceBatch(ctx context.Context, charts []directReferenceChart) error {
	seen := map[[32]byte]int64{}
	for _, chart := range charts {
		row, err := directReferenceDraft(ctx, chart.ID)
		if err != nil {
			return err
		}
		row.Hash = chart.Hash
		if row != chart.DirectReferenceDraft {
			return holdReferenceBatch("Data lagu #%d berubah. Buat pratinjau baru.", chart.ID)
		}
		if prior := seen[chart.fingerprint]; prior != 0 {
			return holdReferenceBatch("Lagu #%d dan #%d berisi lirik yang sama.", prior, chart.ID)
		}
		seen[chart.fingerprint] = chart.ID
	}
	saved, err := db.Select[struct {
		SongID    int64
		Body, URL string
	}](ctx, `select song_id,body,source_url as url from raw_chords
		union all select id as song_id,chordpro as body,chord_reference_url as url from songs where trim(chordpro)<>''`)
	if err != nil {
		return err
	}
	for _, row := range saved {
		if key, ok := researchFingerprint(row.Body); ok && seen[key] != 0 && seen[key] != row.SongID {
			return holdReferenceBatch("Lirik lagu #%d sudah tersimpan pada lagu lain.", seen[key])
		}
		for _, chart := range charts {
			if row.URL == chart.URL && row.SongID != chart.ID {
				return holdReferenceBatch("Sumber lagu #%d sudah dipakai pada lagu lain.", chart.ID)
			}
		}
	}
	return nil
}

func holdReferenceBatch(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrDirectReferenceBatch, fmt.Sprintf(format, args...))
}

const DirectReferencePreviewLifetime = 15 * time.Minute
