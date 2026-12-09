package references

import (
	"reflect"
	"testing"
)

func TestParsePreservesDescriptionsAndExactDestinations(t *testing.T) {
	for _, test := range []struct {
		name, notes string
		want        []Part
	}{
		{"label on previous line", "Jun Bintang — katalog digital:\nhttps://music.apple.com/id/artist/jun-bintang/1640947314", []Part{{Text: "Jun Bintang — katalog digital", URL: "https://music.apple.com/id/artist/jun-bintang/1640947314"}}},
		{"inline channel label", "Kanal: https://www.youtube.com/@januadirecord", []Part{{Text: "Kanal", URL: "https://www.youtube.com/@januadirecord"}}},
		{"multiline context", "Video: original recording\nPenerbit: Example Label\nhttps://www.youtube.com/watch?v=abc&list=xyz#credits", []Part{{Text: "Video: original recording\nPenerbit: Example Label", URL: "https://www.youtube.com/watch?v=abc&list=xyz#credits"}}},
		{"unlabelled URL", "https://example.com/a_(b)?x=1&y=2", []Part{{Text: "https://example.com/a_(b)?x=1&y=2", URL: "https://example.com/a_(b)?x=1&y=2"}}},
		{"plain notes", "Unverified detail stays unknown.\nNo link supplied.", []Part{{Text: "Unverified detail stays unknown.\nNo link supplied."}}},
		{"http and uppercase", "Source: HTTP://example.com/original", []Part{{Text: "Source", URL: "HTTP://example.com/original"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := Parse(test.notes); !reflect.DeepEqual(got, test.want) {
				t.Errorf("Parse = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestParseKeepsUnsafeOrAmbiguousReferencesAsPlainText(t *testing.T) {
	for _, notes := range []string{
		"javascript:alert(1)", "data:text/html,<script>alert(1)</script>", "//example.com/path", "ftp://example.com/file",
		"https:///missing-host", "https://", "https://user:password@example.com/path", "https://example.com:bad/path",
		"https://example.com/\"onclick=alert(1)", "https://example.com/<img>", "https://example.com\\@evil.test/path",
		"https://example.com/with space", "javascript:https://example.com/", "<a href=\"https://example.com\">raw HTML</a>",
		"https://example.com/\x00", "https://example.com/\u2003path",
	} {
		t.Run(notes, func(t *testing.T) {
			if got := Parse(notes); !reflect.DeepEqual(got, []Part{{Text: notes}}) {
				t.Errorf("unsafe/ambiguous input must stay plain text, got %#v", got)
			}
		})
	}
}

func TestParseKeepsSeparateReferencesAndUnlinkedContext(t *testing.T) {
	const notes = "Context stays.\n\nFirst source:\nhttps://example.com/one\n\nSecond source: https://example.com/two?x=1&y=2\nFinal caveat."
	want := []Part{{Text: "Context stays.\n\n"}, {Text: "First source", URL: "https://example.com/one"}, {Text: "\n"}, {Text: "\n"}, {Text: "Second source", URL: "https://example.com/two?x=1&y=2"}, {Text: "\n"}, {Text: "Final caveat."}}
	if got := Parse(notes); !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %#v, want %#v", got, want)
	}
}
