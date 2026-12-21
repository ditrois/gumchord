package catalogue

import (
	"app/support/chords"
	"strconv"
	"strings"
)

type chartLine struct {
	chords.Line
	SectionID   string
	RepeatCount int
}

func songChart(chart []chords.Line) (lines, sections []chartLine, openingChords, setupNotes []string) {
	occurrences := make(map[string]int)
	for _, parsed := range chart {
		if len(sections) == 0 && len(openingChords) == 0 && isChartSetupNote(parsed.Label) {
			setupNotes = append(setupNotes, parsed.Label)
			continue
		}
		line := chartLine{Line: parsed}
		if parsed.Label != "" {
			occurrences[parsed.Label]++
			line.SectionID = "bagian-lagu-" + strconv.Itoa(len(sections)+1)
			line.RepeatCount = occurrences[parsed.Label]
			sections = append(sections, line)
		}
		if len(openingChords) == 0 {
			for _, segment := range parsed.Segments {
				if segment.Chord != "" {
					openingChords = append(openingChords, segment.Chord)
				}
				if len(openingChords) == 4 {
					break
				}
			}
		}
		lines = append(lines, line)
	}
	return lines, sections, openingChords, setupNotes
}

func isChartSetupNote(label string) bool {
	label = strings.ToLower(label)
	return strings.HasPrefix(label, "akor:") || strings.HasPrefix(label, "capo ") ||
		(strings.HasPrefix(label, "versi ") && strings.Contains(label, " capo"))
}
