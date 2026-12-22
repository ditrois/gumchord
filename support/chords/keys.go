package chords

import (
	"regexp"
	"strings"
)

var chartKey = regexp.MustCompile(`^[A-G](?:#|b)?m?$`)

func WithCapo(key string, fret int) string {
	if fret < 0 || fret > 12 || !chartKey.MatchString(key) {
		return ""
	}
	if fret == 0 || fret == 12 {
		return key
	}
	pitch := map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}[key[0]]
	names := []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	if strings.Contains(key, "b") {
		pitch--
		names = []string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}
	} else if strings.Contains(key, "#") {
		pitch++
	}
	minor := ""
	if strings.HasSuffix(key, "m") {
		minor = "m"
	}
	return names[(pitch+fret+12)%12] + minor
}

func TransposeShape(shape string, offset int) string {
	parts := strings.SplitN(shape, "/", 2)
	for i, part := range parts {
		if len(part) == 0 || part[0] < 'A' || part[0] > 'G' {
			continue
		}
		end := 1
		if len(part) > 1 && (part[1] == '#' || part[1] == 'b') {
			end++
		}
		parts[i] = WithCapo(part[:end], (offset+12)%12) + part[end:]
	}
	return strings.Join(parts, "/")
}
