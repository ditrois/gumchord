package chordsource

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestExtractPreservesOriginalSpacingAndRejectsAmbiguousOrWrongSongs(t *testing.T) {
	original := "C   G\nAn original fixture line\n\nAm  F\nAnother original line"
	body, err := Extract(strings.NewReader("<title>Test Artist - Test Song Chord</title><pre>C   G<br>An original fixture line<br><br>Am  F<br>Another original line<script>bad()</script></pre>"), "Test Song", "Test Artist")
	if err != nil || body != original {
		t.Fatalf("%q %v", body, err)
	}
	for _, page := range []string{"<title>Wrong Artist - Test Song</title><pre>C G</pre>", "<title>Test Artist Test Song</title><pre>C G</pre><pre>Am F</pre>", "<title>Test Artist Test Song</title><p>Not found</p>", "<title>Test Artist Test Song</title><pre>No chord in this text</pre>"} {
		if _, err := Extract(strings.NewReader(page), "Test Song", "Test Artist"); err == nil {
			t.Fatal("unsafe or ambiguous source accepted")
		}
	}
}

func TestOnlyExactAllowlistedHTTPSPagesAreAccepted(t *testing.T) {
	for _, host := range []string{"chordtela.com", "www.chordtela.web.id", "chordindonesia.com"} {
		if err := ValidateURL("https://" + host + "/test-song.html"); err != nil {
			t.Fatal(err)
		}
	}
	for _, url := range []string{"http://chordtela.com/song", "https://chordtela.com/", "https://chordtela.com.evil.invalid/song", "https://user:pass@chordtela.com/song", "https://chordtela.com:443/song", "https://127.0.0.1/song", "https://chordtela.com/song?url=internal", "https://chordtela.com/song#part"} {
		if ValidateURL(url) == nil {
			t.Fatal(url)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchChecksRobotsHTTPBoundsAndNeverFollowsUnsafeRedirects(t *testing.T) {
	for _, mode := range []string{"valid", "robots", "redirect", "large", "failure", "mime"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				calls++
				status := 200
				body := "User-agent: *\nDisallow:\n"
				headers := http.Header{"Content-Type": []string{"text/html"}}
				if r.URL.Path == "/robots.txt" {
					if mode == "robots" {
						body = "User-agent: *\nUser-agent: TestBot\nDisallow: /song"
					}
				} else {
					body = "<title>Test Artist Test Song</title><pre>C G\nOriginal fixture words</pre>"
					switch mode {
					case "redirect":
						status = 302
						headers.Set("Location", "http://127.0.0.1/private")
					case "large":
						body = strings.Repeat("x", MaxBytes+1)
					case "failure":
						status = 503
					case "mime":
						headers.Set("Content-Type", "application/json")
					}
				}
				return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}
			_, err := Fetch(context.Background(), client, "https://chordtela.com/song.html", "Test Song", "Test Artist")
			if (err == nil) != (mode == "valid") {
				t.Fatalf("%s: %v", mode, err)
			}
			if mode == "robots" && calls != 1 {
				t.Fatal("fetched disallowed lyrics")
			}
			if calls > 2 {
				t.Fatal("followed a forbidden redirect")
			}
		})
	}
}
