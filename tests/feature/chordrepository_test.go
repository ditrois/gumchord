package feature_test

import (
	"app/actions"
	"app/services"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func privateRepositoryFixture(name string) map[string]any {
	return map[string]any{"id": 1485844407, "name": name, "full_name": "ditrois/" + name, "private": true, "archived": false, "owner": map[string]string{"login": "ditrois"}}
}

func TestChordRepositoryMismatchStopsBeforeIssueDiscoveryOrLocalTaskCreation(t *testing.T) {
	for _, identity := range []string{
		`{"id":1489463633,"name":"gumchord","full_name":"ditrois/gumchord","private":false,"archived":false,"owner":{"login":"ditrois"}}`,
		`{"id":1485844407,"name":"gumchord","full_name":"ditrois/gumchord","archived":false,"owner":{"login":"ditrois"}}`,
		`not json`,
	} {
		t.Run(fmt.Sprint(len(identity)), func(t *testing.T) {
			c, _, _ := rawQueueFixture(t, 1)
			services.From(c.Context()).GitHubToken = "synthetic-token"
			requests := 0
			services.From(c.Context()).HTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
				requests++
				if r.Method != "GET" || r.URL.String() != "https://api.github.com/repositories/1485844407" {
					t.Fatal("identity failure allowed issue discovery or a writer")
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(identity))}, nil
			})}
			if _, err := actions.SyncChordTask(c.Context(), "prema", true); err == nil {
				t.Fatal("invalid identity accepted")
			}
			if requests != 1 {
				t.Fatal("invalid identity retried or read issue content")
			}
			c.AssertDatabaseCount("chord_tasks", 0)
		})
	}
}

func TestChordRepositoryRenameKeepsOperationsOnTheImmutablePrivateID(t *testing.T) {
	c, _, _ := rawQueueFixture(t, 1)
	issues := []map[string]any{}
	posts := 0
	githubTaskFake(t, c, &issues, &posts, false)
	client := services.From(c.Context()).HTTP
	transport := client.Transport
	client.Transport = chartTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/repositories/1485844407" {
			data, _ := json.Marshal(privateRepositoryFixture("gumchord-private"))
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(data)))}, nil
		}
		return transport.RoundTrip(r)
	})
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil || posts != 1 {
		t.Fatalf("renamed private identity failed: posts=%d, %v", posts, err)
	}
	if _, err := actions.SyncChordTask(c.Context(), "prema", true); err != nil || posts != 1 {
		t.Fatalf("previous-open guard failed after rename: posts=%d, %v", posts, err)
	}
}

func TestChordRepositoryIsRecheckedBeforePostAndIdentityFailureIsNotRetried(t *testing.T) {
	c, _, _ := rawQueueFixture(t, 1)
	services.From(c.Context()).GitHubToken = "synthetic-token"
	checks := 0
	services.From(c.Context()).HTTP = &http.Client{Transport: chartTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" {
			t.Fatal("identity drift allowed an issue POST")
		}
		var body any = map[string]any{}
		switch {
		case r.URL.Path == "/repositories/1485844407":
			checks++
			identity := privateRepositoryFixture("gumchord")
			if checks >= 3 {
				identity["private"] = false
			}
			body = identity
		case strings.HasSuffix(r.URL.Path, "/issues"):
			body = []any{}
		}
		data, _ := json.Marshal(body)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})}
	for range 2 {
		if _, err := actions.SyncChordTask(c.Context(), "prema", true); err == nil {
			t.Fatal("identity drift accepted")
		}
	}
	c.AssertDatabaseCount("chord_tasks", 1)
}
