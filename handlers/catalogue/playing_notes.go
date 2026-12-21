package catalogue

import "strings"

type playingNoteSection struct {
	Title, Text string
}

func splitPlayingNotes(notes string) []playingNoteSection {
	lines := strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n")
	var sections []playingNoteSection
	title, start := "", 0
	appendSection := func(end int) {
		text := strings.Join(lines[start:end], "\n")
		if strings.TrimSpace(text) != "" {
			sections = append(sections, playingNoteSection{Title: title, Text: text})
		}
	}
	for i, line := range lines {
		marker := strings.TrimSpace(line)
		switch marker {
		case "## Pola iringan", "## Latihan bagian sulit":
			appendSection(i)
			title, start = strings.TrimPrefix(marker, "## "), i+1
		}
	}
	appendSection(len(lines))
	return sections
}
