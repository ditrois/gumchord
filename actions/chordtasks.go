package actions

import (
	"app/models"
	"app/services"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type ChordTask struct {
	ID               int64
	Kind, Day, State string
	IssueNumber      int
}
type chordTaskSong struct {
	ID, RawID         int64
	Title, ArtistName string
}
type chordIssue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	PullRequest json.RawMessage `json:"pull_request"`
	Assignees   []struct {
		Login string `json:"login"`
	} `json:"assignees"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

func chordIssueAssignmentValid(kind string, issue chordIssue) bool {
	assigned := false
	for _, a := range issue.Assignees {
		assigned = assigned || a.Login == chordAssignee(kind)
	}
	if !assigned {
		return false
	}
	if kind != "jyo" {
		return true
	}
	for _, label := range issue.Labels {
		if label.Name == "AI task" {
			return true
		}
	}
	return false
}

func chordAssignee(kind string) string {
	if kind == "prema" {
		return "Premanandaa"
	}
	return "nyomanjyotisa"
}
func chordTaskMarker(kind string, id int64) string {
	return fmt.Sprintf("<!-- gumchord:chord-task:%s:%d -->", kind, id)
}

func chordTaskCandidates(ctx context.Context, kind string) ([]chordTaskSong, error) {
	if kind == "prema" {
		return db.Select[chordTaskSong](ctx, `select s.id,s.title,`+models.ArtistNames+` as artist_name from songs s join artists a on a.id=s.artist_id where `+manualChordQueue+` and not exists(select 1 from chord_task_songs ts join chord_tasks t on t.id=ts.task_id where t.kind='prema' and t.state<>'closed' and ts.song_id=s.id) order by `+latestVideoViews+` desc,s.id limit 5`)
	}
	return db.Select[chordTaskSong](ctx, `select s.id,s.title,`+models.ArtistNames+` as artist_name,rc.id as raw_id from songs s join artists a on a.id=s.artist_id join raw_chords rc on rc.id=`+latestRawID+` where s.status='draft' and not exists(select 1 from chord_task_songs ts join chord_tasks t on t.id=ts.task_id where t.kind='jyo' and ts.raw_id=rc.id) order by `+latestVideoViews+` desc,s.id limit 30`)
}

func prepareChordTask(ctx context.Context, kind string, persist bool) (ChordTask, []chordTaskSong, error) {
	today := date.Now(ctx).In(PublicationZone).Format(time.DateOnly)
	if kind != "prema" && kind != "jyo" {
		return ChordTask{}, nil, fmt.Errorf("unknown chord task kind")
	}
	prepare := func(ctx context.Context) (ChordTask, error) {
		if persist {
			if _, err := db.Exec(ctx, "update chord_workflow_lock set id=id where id=1"); err != nil {
				return ChordTask{}, err
			}
		}
		rows, err := db.Select[ChordTask](ctx, "select * from chord_tasks where kind=? and (state in ('prepared','posting','open') or day=?) order by id limit 1", kind, today)
		if err != nil {
			return ChordTask{}, err
		}
		if len(rows) > 0 {
			return rows[0], nil
		}
		songs, err := chordTaskCandidates(ctx, kind)
		if err != nil || len(songs) == 0 {
			return ChordTask{}, err
		}
		key := today
		if kind == "jyo" {
			key = fmt.Sprintf("%s-raw-%d", today, songs[0].RawID)
		}
		task := ChordTask{Kind: kind, Day: key, State: "prepared"}
		if !persist {
			return task, nil
		}
		result, err := db.Exec(ctx, "insert into chord_tasks(kind,day,created_at)values(?,?,?)", kind, key, date.Now(ctx).Unix())
		if err != nil {
			return ChordTask{}, err
		}
		task.ID, err = result.LastInsertId()
		if err != nil {
			return ChordTask{}, err
		}
		for _, s := range songs {
			var rawID *int64
			if s.RawID > 0 {
				rawID = &s.RawID
			}
			if _, err := db.Exec(ctx, "insert into chord_task_songs(task_id,song_id,raw_id)values(?,?,?)", task.ID, s.ID, rawID); err != nil {
				return ChordTask{}, err
			}
		}
		return task, nil
	}
	var task ChordTask
	var err error
	if persist {
		task, err = db.TransactionValue(ctx, prepare)
	} else {
		task, err = prepare(ctx)
	}
	if err != nil || task.State == "closed" {
		return task, nil, err
	}
	if task.ID == 0 {
		songs, err := chordTaskCandidates(ctx, kind)
		return task, songs, err
	}
	songs, err := db.Select[chordTaskSong](ctx, "select s.id,s.title,"+models.ArtistNames+" as artist_name,coalesce(ts.raw_id,0) as raw_id from chord_task_songs ts join songs s on s.id=ts.song_id join artists a on a.id=s.artist_id where ts.task_id=? order by "+latestVideoViews+" desc,s.id", task.ID)
	return task, songs, err
}

func chordTaskPayload(task ChordTask, songs []chordTaskSong) map[string]any {
	title := "[Buat Chord] Lima lagu untuk Prema — " + strings.Split(task.Day, "-raw-")[0]
	body := chordTaskMarker(task.Kind, task.ID) + "\n\n"
	if task.Kind == "prema" {
		body += fmt.Sprintf("Kerjakan maksimal lima lagu pada batch ini, mulai dari views tertinggi.\n\nhttps://gumchord.com/tugas-buat-chord?task=%d\n\nUntuk setiap lagu, isi URL referensi chord, chord dan lirik mentah, atau keduanya berdasarkan versi yang tepat. Jika lagu tidak layak dikerjakan, keluarkan dari antrean; ini soft delete dan tidak menghapus lagu maupun riwayatnya. Jangan ubah status publikasi atau mengarang sumber/hasil review. Simpan sekali dan verifikasi konfirmasi; setelah timeout, periksa hasil sebelum mengirim ulang. Lagu yang mendapat chord/referensi di tempat lain harus dilewati. Jyo menerima task review otomatis; tutup hanya sesudah semua item memiliki hasil atau hambatan faktual. Tidak ada batch Prema baru saat task sebelumnya masih terbuka.\n\n", task.ID)
	} else {
		title = "[Review Chord] Proses bahan mentah sampai Ready — " + task.Day
		body += "Antrean privat: https://gumchord.com/admin/chord-review\n\nProses bahan manual dan impor berizin berikut ke ChordPro; pertahankan arsip/sumber, urutan akor dan kata lirik, verifikasi identitas versi serta pratinjau. Lengkapi cerita, sedikitnya tiga latihan spesifik, kredit dan sumber sesuai EDITORIAL_RULES.md. Simpan Draft, catat review bahan mentah di halaman tugas, lalu Ready setelah semua pemeriksaan selesai. Jangan mengarang reviewer, tanggal, BPM, izin artis, atau hasil mendengarkan. Jangan publish manual: jadwal aktif memakai target acak 10–30/hari WITA, seimbang manual/referensi, views tertinggi per kelompok. Bahan mentah atau fetch berhasil bukan Ready. Pertahankan semua history. Verifikasi readback dan privatnya Draft/Ready, laporkan setiap hasil/hold sebelum menutup.\n\n"
	}
	for _, s := range songs {
		body += fmt.Sprintf("- [ ] #%d — %s — %s", s.ID, strings.ReplaceAll(s.Title, "\n", " "), strings.ReplaceAll(s.ArtistName, "\n", " "))
		if task.Kind == "jyo" {
			body += fmt.Sprintf(" — https://gumchord.com/admin/chord-review/%d (raw #%d)", s.ID, s.RawID)
		}
		body += "\n"
	}
	payload := map[string]any{"title": title, "body": body, "assignees": []string{chordAssignee(task.Kind)}}
	if task.Kind == "jyo" {
		payload["labels"] = []string{"AI task"}
	}
	return payload
}

const chordRepositoryAPI = "https://api.github.com/repositories/1485844407"

type chordRepository struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Private  *bool  `json:"private"`
	Archived *bool  `json:"archived"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
}

func (repo chordRepository) valid() bool {
	return repo.ID == 1485844407 && repo.Private != nil && *repo.Private &&
		repo.Archived != nil && !*repo.Archived && repo.Owner.Login == "ditrois" &&
		(repo.Name == "gumchord" || repo.Name == "gumchord-private") && repo.FullName == "ditrois/"+repo.Name
}

func chordGitHub(ctx context.Context, method, path string, payload any, result any) error {
	var repo chordRepository
	if err := chordGitHubRequest(ctx, "GET", "", nil, &repo); err != nil {
		return err
	}
	if !repo.valid() {
		return fmt.Errorf("private issue repository identity mismatch; no operation authorized")
	}
	return chordGitHubRequest(ctx, method, "/"+path, payload, result)
}

func chordGitHubRequest(ctx context.Context, method, path string, payload any, result any) error {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, chordRepositoryAPI+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+services.From(ctx).GitHubToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GumChordChordWorkflow/1.0")
	client := *services.From(ctx).HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return fmt.Errorf("GitHub redirect refused") }
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub request failed; reconcile before retry")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("GitHub returned HTTP %d", response.StatusCode)
	}
	if result == nil {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil {
		return err
	}
	if len(b) > 2<<20 {
		return fmt.Errorf("GitHub response exceeds safe bound")
	}
	return json.Unmarshal(b, result)
}

func chordIssues(ctx context.Context) ([]chordIssue, error) {
	all := []chordIssue{}
	for page := 1; page <= 100; page++ {
		rows := []chordIssue{}
		if err := chordGitHub(ctx, "GET", fmt.Sprintf("issues?state=all&per_page=100&page=%d", page), nil, &rows); err != nil {
			return nil, err
		}
		if rows == nil {
			return nil, fmt.Errorf("invalid GitHub issue list")
		}
		all = append(all, rows...)
		if len(rows) < 100 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("issue discovery exceeded safe page bound")
}

func SyncChordTask(ctx context.Context, kind string, apply bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if kind != "prema" && kind != "jyo" {
		return "", fmt.Errorf("unknown chord task kind")
	}
	if kind == "prema" && date.Now(ctx).In(PublicationZone).Hour() < 9 {
		return "not due before 09:00 WITA", nil
	}
	if !apply {
		task, songs, err := prepareChordTask(ctx, kind, false)
		if err != nil {
			return "", err
		}
		if len(songs) == 0 {
			return "no new actionable work", nil
		}
		b, _ := json.Marshal(chordTaskPayload(task, songs))
		return string(b), nil
	}
	if services.From(ctx).GitHubToken == "" {
		return "", fmt.Errorf("GUMCHORD_GITHUB_TOKEN is not configured")
	}
	issues, err := chordIssues(ctx)
	if err != nil {
		return "", err
	}
	seen := map[string]int{}
	markers := regexp.MustCompile(`<!-- gumchord:chord-task:` + kind + `:[0-9]+ -->`)
	for _, issue := range issues {
		if issue.PullRequest != nil {
			continue
		}
		for _, marker := range markers.FindAllString(issue.Body, -1) {
			if previous, ok := seen[marker]; ok && previous != issue.Number {
				return "", fmt.Errorf("duplicate issue marker in #%d and #%d; reconcile before creating work", previous, issue.Number)
			}
			seen[marker] = issue.Number
		}
	}
	for _, issue := range issues {
		if issue.PullRequest != nil {
			continue
		}
		if strings.Contains(issue.Body, "<!-- gumchord:chord-task:"+kind+":") {
			if issue.State == "open" {
				if !chordIssueAssignmentValid(kind, issue) {
					return "", fmt.Errorf("existing task #%d lacks exact assignee/label; reconcile without reposting", issue.Number)
				}
			}
			state := "closed"
			if issue.State == "open" {
				state = "open"
			}
			if _, err := db.Exec(ctx, "update chord_tasks set state=?,issue_number=? where kind=? and instr(?, '<!-- gumchord:chord-task:' || kind || ':' || id || ' -->')>0", state, issue.Number, kind, issue.Body); err != nil {
				return "", err
			}
			if issue.State == "open" {
				return fmt.Sprintf("reuse open issue #%d", issue.Number), nil
			}
		}
		if issue.State == "open" && (kind == "prema" && strings.HasPrefix(issue.Title, "[Buat Chord]") || kind == "jyo" && strings.HasPrefix(issue.Title, "[Daily Chord]")) {
			return fmt.Sprintf("previous task #%d still open", issue.Number), nil
		}
	}
	task, songs, err := prepareChordTask(ctx, kind, true)
	if err != nil {
		return "", err
	}
	if len(songs) == 0 || task.State == "closed" {
		return "no new actionable work", nil
	}
	if task.State == "posting" || task.State == "open" {
		return "", fmt.Errorf("task %d has an uncertain/existing POST; no automatic retry", task.ID)
	}
	eligible := manualChordQueue
	if kind == "jyo" {
		eligible = `s.status='draft' and exists(select 1 from raw_chords rc where rc.id=ts.raw_id and rc.id=` + latestRawID + `)`
	}
	active, err := db.SelectOne[int](ctx, "select count(*) from chord_task_songs ts join songs s on s.id=ts.song_id where ts.task_id=? and "+eligible, task.ID)
	if err != nil {
		return "", err
	}
	if active == 0 {
		_, err := db.Exec(ctx, "update chord_tasks set state='closed' where id=? and state='prepared'", task.ID)
		return "prepared task no longer has actionable work; no issue created", err
	}
	if err := chordGitHub(ctx, "GET", "assignees/"+chordAssignee(kind), nil, nil); err != nil {
		return "", err
	}
	if kind == "jyo" {
		label := struct {
			Name string `json:"name"`
		}{}
		if err := chordGitHub(ctx, "GET", "labels/AI%20task", nil, &label); err != nil {
			return "", err
		}
		if label.Name != "AI task" {
			return "", fmt.Errorf("exact AI task label is required before task creation")
		}
	}
	result, err := db.Exec(ctx, "update chord_tasks set state='posting' where id=? and state='prepared'", task.ID)
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return "", fmt.Errorf("task POST already claimed")
	}
	issue := chordIssue{}
	if err := chordGitHub(ctx, "POST", "issues", chordTaskPayload(task, songs), &issue); err != nil {
		return "", err
	}
	if issue.Number <= 0 || !strings.Contains(issue.Body, chordTaskMarker(kind, task.ID)) {
		return "", fmt.Errorf("uncertain GitHub issue response; inspect before any retry")
	}
	if !chordIssueAssignmentValid(kind, issue) {
		return "", fmt.Errorf("issue exists but exact assignment/label was not confirmed")
	}
	_, err = db.Exec(ctx, "update chord_tasks set state='open',issue_number=? where id=? and state='posting'", issue.Number, task.ID)
	return fmt.Sprintf("created issue #%d", issue.Number), err
}

func SyncChordTasks(ctx context.Context) error {
	if services.From(ctx).GitHubToken == "" {
		return nil
	}
	errs := []error{}
	for _, kind := range []string{"prema", "jyo"} {
		if _, err := SyncChordTask(ctx, kind, true); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
