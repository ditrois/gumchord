package catalogue

import (
	"app/support/chords"
	"strconv"
)

type chartLine struct {
	chords.Line
	SectionID   string
	RepeatCount int
}

func songChart(chordpro string) (lines, sections []chartLine, openingChords []string) {
	occurrences := make(map[string]int)
	for _, parsed := range chords.Parse(chordpro) {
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
	return lines, sections, openingChords
}
