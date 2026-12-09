package chords

import (
	"regexp"
	"strings"
)

type Segment struct{ Chord, Text string }
type Line struct {
	Instrumental bool
	Label        string
	Segments     []Segment
}

var chord = regexp.MustCompile(`^[A-G](?:#|b)?(?:m|maj|min|dim|aug|sus|add|M|Δ|ø|°|\+|[0-9]|\(|\)|#|b|/|[A-G])*$`)

func Parse(text string) []Line {
	lines := []Line{}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
			directive := strings.TrimSuffix(strings.TrimPrefix(trimmed, "{"), "}")
			switch {
			case directive == "start_of_chorus":
				lines = append(lines, Line{Label: "Reff"})
			case directive == "start_of_verse":
				lines = append(lines, Line{Label: "Verse"})
			case strings.HasPrefix(directive, "comment:"):
				lines = append(lines, Line{Label: strings.TrimSpace(strings.TrimPrefix(directive, "comment:"))})
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		line := Line{}
		remaining := raw
		for len(remaining) > 0 {
			start := strings.IndexByte(remaining, '[')
			if start < 0 {
				line.Segments = append(line.Segments, Segment{Text: remaining})
				break
			}
			if start > 0 {
				line.Segments = append(line.Segments, Segment{Text: remaining[:start]})
			}
			remaining = remaining[start:]
			end := strings.IndexByte(remaining, ']')
			if end < 0 {
				line.Segments = append(line.Segments, Segment{Text: remaining})
				break
			}
			token := remaining[1:end]
			remaining = remaining[end+1:]
			next := strings.IndexByte(remaining, '[')
			if next < 0 {
				next = len(remaining)
			}
			lyric := remaining[:next]
			remaining = remaining[next:]
			if chord.MatchString(token) {
				line.Segments = append(line.Segments, Segment{Chord: token, Text: lyric})
			} else {
				line.Segments = append(line.Segments, Segment{Text: "[" + token + "]" + lyric})
			}
		}
		line.Instrumental = len(line.Segments) > 0
		for _, segment := range line.Segments {
			if segment.Chord == "" || strings.TrimSpace(segment.Text) != "" {
				line.Instrumental = false
				break
			}
		}
		lines = append(lines, line)
	}
	return lines
}
