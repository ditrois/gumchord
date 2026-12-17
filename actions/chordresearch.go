package actions

import (
	"app/models"
	"app/support/chordsource"
	"app/support/references"
	"context"
	"crypto/sha256"
	"fmt"
	"go.laravel.com/db"
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type ResearchChord struct {
	SongID          int64  `json:"song_id"`
	Revision        int    `json:"revision"`
	SourceURL       string `json:"source_url"`
	SourceTitle     string `json:"source_title"`
	VersionEvidence string `json:"version_evidence"`
	Complete        bool   `json:"complete"`
	Chart           string `json:"chart"`
}

type ResearchChordResult struct {
	SongID int64  `json:"song_id"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	RawID  int64  `json:"raw_id,omitempty"`
}

type ChordResearchCandidate struct {
	ID            int64    `json:"song_id"`
	Revision      int      `json:"revision"`
	Title         string   `json:"title"`
	Artist        string   `json:"artist"`
	Views         int64    `json:"views"`
	Bucket        string   `json:"bucket"`
	ReferenceURLs []string `json:"reference_urls"`
}

type ChordResearchSurvey struct {
	Counts     map[string]int           `json:"counts"`
	Candidates []ChordResearchCandidate `json:"candidates"`
}

func SurveyChordResearch(ctx context.Context, bucket string, offset, limit int) (ChordResearchSurvey, error) {
	survey := ChordResearchSurvey{Counts: map[string]int{"text_candidate": 0, "other_links": 0, "no_reference": 0}, Candidates: []ChordResearchCandidate{}}
	if _, ok := survey.Counts[bucket]; (bucket != "" && !ok) || offset < 0 || limit < 1 || limit > 200 {
		return survey, fmt.Errorf("invalid bucket, offset or limit (1–200)")
	}
	rows, err := db.Select[struct {
		ID                           int64
		Views                        int64
		Revision                     int
		Title, Artist, ResearchNotes string
	}](ctx, `select s.id,s.revision,s.title,`+models.ArtistNames+` as artist,s.research_notes,`+latestVideoViews+` as views from songs s join artists a on a.id=s.artist_id where `+manualChordQueue+` order by views desc,s.id`)
	if err != nil {
		return survey, err
	}
	matched := 0
	for _, row := range rows {
		item := ChordResearchCandidate{ID: row.ID, Revision: row.Revision, Title: row.Title, Artist: row.Artist, Views: row.Views, Bucket: "no_reference", ReferenceURLs: []string{}}
		seen := map[string]bool{}
		for _, part := range references.Parse(row.ResearchNotes) {
			if part.URL == "" || seen[part.URL] {
				continue
			}
			seen[part.URL] = true
			if item.Bucket == "no_reference" {
				item.Bucket = "other_links"
			}
			if researchURL(part.URL) {
				item.Bucket = "text_candidate"
				item.ReferenceURLs = append(item.ReferenceURLs, part.URL)
			}
		}
		survey.Counts[item.Bucket]++
		if bucket == "" || bucket == item.Bucket {
			if matched >= offset && len(survey.Candidates) < limit {
				survey.Candidates = append(survey.Candidates, item)
			}
			matched++
		}
	}
	return survey, nil
}

type researchSong struct {
	ID                                                                int64
	Revision                                                          int
	Title, Artist, Status, Chordpro, ChordReferenceURL, ResearchNotes string
	InBacklog                                                         bool
}

func StageResearchChords(ctx context.Context, entries []ResearchChord, permission string, apply bool) ([]ResearchChordResult, error) {
	permission = strings.TrimSpace(permission)
	if len(entries) < 1 || len(entries) > 200 || len(permission) > 2000 || apply && permission == "" {
		return nil, fmt.Errorf("expected 1–200 entries and a bounded owner permission note for apply")
	}
	return db.TransactionValue(ctx, func(ctx context.Context) ([]ResearchChordResult, error) {
		if apply {
			if _, err := db.Exec(ctx, "update chord_workflow_lock set id=id where id=1"); err != nil {
				return nil, err
			}
		}
		var results []ResearchChordResult
		saved, err := db.Select[struct {
			SongID int64
			Body   string
		}](ctx, "select song_id,body from raw_chords union all select id as song_id,chordpro as body from songs where trim(chordpro)<>''")
		if err != nil {
			return nil, err
		}
		fingerprints := map[[32]byte]map[int64]bool{}
		remember := func(id int64, body string) {
			if key, ok := researchFingerprint(body); ok {
				if fingerprints[key] == nil {
					fingerprints[key] = map[int64]bool{}
				}
				fingerprints[key][id] = true
			}
		}
		for _, row := range saved {
			remember(row.SongID, row.Body)
		}
		counts := map[int64]int{}
		for _, entry := range entries {
			counts[entry.SongID]++
			remember(entry.SongID, entry.Chart)
		}
		held := false
		for _, entry := range entries {
			result, err := checkResearchChord(ctx, entry, counts[entry.SongID], fingerprints)
			if err != nil {
				return nil, err
			}
			held = held || result.Status == "held"
			results = append(results, result)
		}
		if !apply || held {
			return results, nil
		}
		for i, entry := range entries {
			if results[i].Status == "already_saved" {
				continue
			}
			receipt := permission + "\nSource page: " + strings.TrimSpace(entry.SourceTitle) + "\nVersion evidence: " + strings.TrimSpace(entry.VersionEvidence)
			id, err := insertRawChord(ctx, entry.SongID, entry.Revision, "manual", entry.Chart, entry.SourceURL, receipt, nil)
			if err != nil {
				return nil, err
			}
			results[i] = ResearchChordResult{SongID: entry.SongID, Status: "saved", RawID: id}
		}
		return results, nil
	})
}

func checkResearchChord(ctx context.Context, entry ResearchChord, count int, fingerprints map[[32]byte]map[int64]bool) (ResearchChordResult, error) {
	hold := func(reason string) (ResearchChordResult, error) {
		return ResearchChordResult{SongID: entry.SongID, Status: "held", Reason: reason}, nil
	}
	if entry.SongID < 1 || entry.Revision < 1 || count != 1 {
		return hold("invalid_identity_or_repeated_song_id")
	}
	if !entry.Complete || strings.TrimSpace(entry.VersionEvidence) == "" || len(entry.VersionEvidence) > 1000 || len(entry.SourceTitle) > 500 {
		return hold("completion_or_version_evidence_missing")
	}
	if !researchURL(entry.SourceURL) {
		return hold("unsupported_or_automated_reference")
	}
	if len(entry.Chart) > 400000 || utf8.RuneCountInString(entry.Chart) > 100000 || !utf8.ValidString(entry.Chart) || chartExcerpt.MatchString(entry.Chart) {
		return hold("incomplete_or_invalid_chart")
	}
	key, ok := researchFingerprint(entry.Chart)
	if !ok {
		return hold("insufficient_lyrics_or_chords")
	}
	song, err := db.SelectOne[researchSong](ctx, `select s.id,s.title,a.name as artist,s.revision,s.status,s.in_backlog,s.chordpro,s.chord_reference_url,s.research_notes from songs s join artists a on a.id=s.artist_id where s.id=?`, entry.SongID)
	if err != nil {
		return ResearchChordResult{}, err
	}
	if song.ID == 0 || song.Status != "draft" || !song.InBacklog || strings.TrimSpace(song.Chordpro) != "" || strings.TrimSpace(song.ChordReferenceURL) != "" {
		return hold("song_not_in_manual_draft_queue")
	}
	if !chordsource.MatchesIdentity(entry.SourceTitle, song.Title, song.Artist) {
		return hold("source_title_or_artist_mismatch")
	}
	linked := false
	for _, part := range references.Parse(song.ResearchNotes) {
		linked = linked || part.URL == entry.SourceURL
	}
	if !linked {
		return hold("exact_source_not_saved_in_research_notes")
	}
	raw, err := LatestRawChord(ctx, entry.SongID)
	if err != nil {
		return ResearchChordResult{}, err
	}
	if raw.ID != 0 {
		if raw.Origin == "manual" && raw.SourceURL == entry.SourceURL && raw.Body == entry.Chart {
			return ResearchChordResult{SongID: entry.SongID, Status: "already_saved", RawID: raw.ID}, nil
		}
		return hold("existing_raw_history_preserved")
	}
	if song.Revision != entry.Revision {
		return hold("song_revision_changed")
	}
	for id := range fingerprints[key] {
		if id != entry.SongID {
			return hold("same_lyrics_used_on_another_song")
		}
	}
	return ResearchChordResult{SongID: entry.SongID, Status: "ready_to_save_draft"}, nil
}

func researchURL(raw string) bool {
	if len(raw) > 2048 || strings.ContainsAny(raw, "\\<>\"`") || strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Port() != "" || u.Path == "" || u.Path == "/" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") {
		return false
	}
	for _, automated := range []string{"chordify.net", "chordu.com"} {
		if host == automated || strings.HasSuffix(host, "."+automated) {
			return false
		}
	}
	return true
}

var (
	chartChord   = regexp.MustCompile(`^[A-G](?:#|b|♯|♭)?(?:(?:m|maj|min|dim|aug|sus|add|M|\+|°|ø|\d)+)?(?:/[A-G](?:#|b|♯|♭)?)?$`)
	inlineChord  = regexp.MustCompile(`\[([^\[\]\r\n]+)\]`)
	sectionLine  = regexp.MustCompile(`(?i)^(?:intro|outro|verse|chorus|reff|bridge|interlude|melod[yi]|instrumental|capo|bait|repeat|back to|kembali ke)(?:$|[\s:.,(0-9])`)
	chartExcerpt = regexp.MustCompile(`(?i)(?:preview ends|read full lyrics|selengkapnya buka di|lirik selengkapnya|sign in to (?:view|read)|subscribe to (?:view|read)|captcha|\[truncated\])`)
)

func researchFingerprint(body string) ([32]byte, bool) {
	var lyricLines []string
	chords := 0
	words := 0
	for l := range strings.SplitSeq(body, "\n") {
		l = strings.TrimSpace(l)
		lower := strings.ToLower(l)
		if l == "" || strings.HasPrefix(l, "{") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
			continue
		}
		skip := false
		for _, prefix := range []string{"judul / artis:", "sumber referensi:", "catatan sumber:", "tautan asal ", "salinan mentah ", "baca juga:", "source:", "title:", "artist:"} {
			skip = skip || strings.HasPrefix(lower, prefix)
		}
		if skip {
			continue
		}
		l = inlineChord.ReplaceAllStringFunc(l, func(token string) string {
			if chartChord.MatchString(token[1 : len(token)-1]) {
				chords++
				return ""
			}
			return token
		})
		if sectionLine.MatchString(strings.TrimLeft(l, "[(")) {
			continue
		}
		fields := strings.Fields(l)
		if len(fields) == 0 {
			continue
		}
		allChords := true
		for _, token := range fields {
			if !chartChord.MatchString(strings.Trim(token, "|,.")) {
				allChords = false
				break
			}
		}
		if allChords {
			chords += len(fields)
			continue
		}
		lyric := strings.Join(strings.FieldsFunc(strings.ToLower(l), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
		if lyric != "" {
			lyricLines = append(lyricLines, lyric)
			words += len(strings.Fields(lyric))
		}
	}
	return sha256.Sum256([]byte(strings.Join(lyricLines, " "))), len(lyricLines) >= 3 && words >= 10 && chords >= 2
}
