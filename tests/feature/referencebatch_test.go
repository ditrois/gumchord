package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
)

const batchPath = "/admin/chord-reference-batches"
const batchPermission = "Owner-authorized original fixture sources"

var batchDigestField = regexp.MustCompile(`name="digest" value="([0-9a-f]{64})"`)

func batchForm(ids ...int64) url.Values {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	return url.Values{"song_ids": {strings.Join(parts, ",")}, "permission": {batchPermission}}
}

type batchSourceFixture struct {
	charts     []string
	challenges map[int]int
	chartGets  int
}

func (f *batchSourceFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	body, status := "User-agent: *\nDisallow:\n", 200
	if r.URL.Path != "/robots.txt" {
		f.chartGets++
		var n int
		_, _ = fmt.Sscanf(r.URL.Path, "/batch-%d", &n)
		body = fmt.Sprintf("<title>Original Test Artist - Original queue %02d</title><pre>%s</pre>", n, f.charts[n])
		if blocked := f.challenges[n]; blocked != 0 {
			status = blocked
		}
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestDirectReferenceBatchExactPrivatePreviewApply(t *testing.T) {
	c, admin, ids := rawQueueFixture(t, 3)
	fixture := &batchSourceFixture{charts: []string{completeResearchChart, "D A\nDifferent original verses by the river.\nEm G\nTomorrow carries the paper boats.\nA D\nWe walked beside the water.", "C G\nFixture words for the third song.\nAm F\nA robin hops across the garden.\nG C\nThe spring returns again."}}
	services.From(c.Context()).ChordHTTP = &http.Client{Transport: fixture}
	for i, id := range ids {
		if _, err := db.Exec(c.Context(), "update songs set chord_reference_url=? where id=?", fmt.Sprintf("https://chordtela.com/batch-%d", i), id); err != nil {
			t.Fatal(err)
		}
	}
	contributor := c.Create(factories.User, func(u *models.User) { u.CanSubmitChords = true })
	c.NewBrowser().Get(batchPath).AssertRedirect("/admin/login")
	c.ActingAs(&contributor).Get(batchPath).AssertForbidden()
	c.ActingAs(&contributor).Post(batchPath, batchForm(ids[0])).AssertForbidden()
	c.ActingAs(&contributor).Post(batchPath+"/apply", url.Values{"digest": {strings.Repeat("a", 64)}}).AssertForbidden()
	operator := c.ActingAs(&admin)
	operator.Post(batchPath+"/apply", url.Values{"digest": {strings.Repeat("a", 64)}}).AssertStatus(409)
	operator.WithHeader("Sec-Fetch-Site", "cross-site").Post(batchPath, batchForm(ids[0])).AssertStatus(419)
	if fixture.chartGets != 0 {
		t.Fatal("unauthorized requests reached an external source")
	}
	preview := operator.Post(batchPath, batchForm(ids[1], ids[0])).AssertOK().AssertSee("Pratinjau lulus untuk 2 lagu").
		AssertHeaderContains("Cache-Control", "no-store, private").AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertDontSee("Original queue 02").AssertDontSee("paper boats").AssertDontSee(batchPermission)
	if fixture.chartGets != 2 {
		t.Fatalf("expected exactly two fetches, got %d", fixture.chartGets)
	}
	digest := batchDigestField.FindStringSubmatch(preview.Body)
	if len(digest) != 2 {
		t.Fatal("missing preview digest")
	}
	c.AssertDatabaseCount("raw_chords", 0)
	for _, id := range ids {
		c.AssertDatabaseHas("songs", db.Values{"id": id, "status": "draft", "revision": 1, "chordpro": ""})
	}
	operator.Post(batchPath+"/apply", url.Values{"digest": {strings.Repeat("0", 64)}}).AssertStatus(409)
	operator.Post(batchPath+"/apply", url.Values{"digest": {digest[1]}, "song_ids": {fmt.Sprint(ids[2])}}).
		AssertOK().AssertSee("2 bahan mentah tersimpan sebagai Draft privat").AssertDontSee("Original queue 02")
	c.AssertDatabaseCount("raw_chords", 2)
	for i, id := range ids[:2] {
		c.AssertDatabaseHas("raw_chords", db.Values{"song_id": id, "origin": "reference", "body": fixture.charts[i], "submitted_by": admin.ID, "permission_note": batchPermission, "song_revision": 2})
		c.AssertDatabaseHas("songs", db.Values{"id": id, "status": "draft", "revision": 2, "chordpro": ""})
	}
	c.AssertDatabaseHas("songs", db.Values{"id": ids[2], "status": "draft", "revision": 1})
	c.Travel(time.Minute)
	operator.Post(batchPath+"/apply", url.Values{"digest": {digest[1]}}).AssertStatus(409)
	c.AssertDatabaseCount("raw_chords", 2)
	c.AssertDatabaseCount("raw_chord_reviews", 0)
	c.AssertDatabaseCount("publication_slots", 0)
	operator.Get("/admin/chord-review").AssertOK().AssertSee("2 lagu masih Draft")
	c.NewBrowser().Get("/api/v1/songs").AssertOK().AssertDontSee("paper boats").AssertDontSee("Original queue 01")
}

func TestDirectReferenceBatchHoldsDriftAndDuplicates(t *testing.T) {
	for _, condition := range []string{"chart", "revision", "reference", "expired", "prior_material", "duplicate", "partial_source_failure", "tampered_membership", "insert_failure"} {
		t.Run(condition, func(t *testing.T) {
			c, u, ids := rawQueueFixture(t, 2)
			ctx := c.Context()
			fixture := &batchSourceFixture{charts: []string{completeResearchChart, "Dm G\nA second original test song.\nC G\nLeaves scatter beneath the window.\nAm F\nWe stop and listen to the wind."}, challenges: map[int]int{}}
			services.From(ctx).ChordHTTP = &http.Client{Transport: fixture}
			for i, id := range ids {
				if _, err := db.Exec(ctx, "update songs set chord_reference_url=? where id=?", fmt.Sprintf("https://chordtela.com/batch-%d", i), id); err != nil {
					t.Fatal(err)
				}
			}
			operator := c.ActingAs(&u)
			if condition == "duplicate" {
				fixture.charts[1] = fixture.charts[0]
				operator.Post(batchPath, batchForm(ids...)).AssertStatus(409).AssertSee("lirik yang sama")
				c.AssertDatabaseCount("raw_chords", 0)
				return
			}
			preview := operator.Post(batchPath, batchForm(ids...)).AssertOK()
			digest := batchDigestField.FindStringSubmatch(preview.Body)[1]
			if condition == "tampered_membership" {
				if _, err := actions.SaveDirectReferences(ctx, ids[:1], digest, batchPermission, u.ID); err == nil {
					t.Fatal("saved a different set of song IDs")
				}
				c.AssertDatabaseCount("raw_chords", 0)
				return
			}
			want := 0
			switch condition {
			case "chart":
				fixture.charts[1] += "\nThe old chart has actually changed."
			case "revision":
				if _, err := db.Exec(ctx, "update songs set revision=2 where id=?", ids[1]); err != nil {
					t.Fatal(err)
				}
			case "reference":
				if _, err := db.Exec(ctx, "update songs set chord_reference_url='' where id=?", ids[1]); err != nil {
					t.Fatal(err)
				}
			case "expired":
				c.Travel(16 * time.Minute)
			case "prior_material":
				row := actions.ChordImportCandidate{ID: ids[1], Title: "Original queue 01", ArtistName: "Original Test Artist", Revision: 1, ChordReferenceURL: "https://chordtela.com/batch-1"}
				if _, err := actions.ImportChordReference(ctx, row, batchPermission); err != nil {
					t.Fatal(err)
				}
				want = 1
			case "partial_source_failure":
				fixture.challenges[1] = 403
			case "insert_failure":
				if _, err := db.Exec(ctx, fmt.Sprintf(`create trigger test_batch_receipt_failure before insert on raw_chords
					when new.song_id=%d begin select raise(abort,'fixture insertion failure'); end`, ids[1])); err != nil {
					t.Fatal(err)
				}
			}
			result := operator.Post(batchPath+"/apply", url.Values{"digest": {digest}})
			if condition == "insert_failure" {
				result.AssertStatus(500)
			} else {
				result.AssertStatus(409)
			}
			c.AssertDatabaseCount("raw_chords", want)
			c.AssertDatabaseHas("songs", db.Values{"id": ids[0], "status": "draft", "revision": 1})
		})
	}
}

func TestDirectReferenceBatchInputIsExplicitAndBounded(t *testing.T) {
	for _, input := range []string{"", "1,1", "-1", "0", "1 other 2", "1 2 3 4 5 6 7 8 9 10 11"} {
		if _, err := actions.DirectReferenceIDs(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	ids, err := actions.DirectReferenceIDs("22, 11\n4")
	if err != nil || fmt.Sprint(ids) != "[22 11 4]" {
		t.Fatalf("%v, %v", ids, err)
	}
}
