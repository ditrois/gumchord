package models

import (
	"app/support/chords"
	"fmt"
	"strings"
)

type SongGuidance struct {
	AlternateCapo   *int   `json:"alternate_capo,omitempty"`
	ArrangementNote string `json:"arrangement_note,omitempty"`
	ListeningURL    string `json:"listening_url,omitempty"`
	ListeningStart  *int   `json:"listening_start,omitempty"`
	ListeningNote   string `json:"listening_note,omitempty"`
}

func (g SongGuidance) HasValues() bool {
	return g.AlternateCapo != nil || g.ArrangementNote != "" || g.ListeningURL != "" || g.ListeningStart != nil || g.ListeningNote != ""
}

type SongArrangement struct {
	OriginalKey, AlternateKey, SoundingKey string
	OriginalChords, AlternateChords        string
	OriginalCapo, AlternateCapo, Offset    int
	Note                                   string
}

func (g SongGuidance) Arrangement(key string, capo int, lines []chords.Line) *SongArrangement {
	sounding := chords.WithCapo(key, capo)
	if g.AlternateCapo == nil || *g.AlternateCapo == capo || sounding == "" {
		return nil
	}
	offset := capo - *g.AlternateCapo
	alternate := chords.WithCapo(key, (offset+12)%12)
	var before, after []string
	seen := map[string]bool{}
	for _, line := range lines {
		for _, segment := range line.Segments {
			if segment.Chord != "" && !seen[segment.Chord] {
				seen[segment.Chord] = true
				before = append(before, segment.Chord)
				after = append(after, chords.TransposeShape(segment.Chord, offset))
			}
		}
	}
	return &SongArrangement{OriginalKey: key, AlternateKey: alternate, SoundingKey: sounding,
		OriginalChords: strings.Join(before, " "), AlternateChords: strings.Join(after, " "),
		OriginalCapo: capo, AlternateCapo: *g.AlternateCapo, Offset: offset, Note: g.ArrangementNote}
}

type SongListeningCue struct{ URL, Time, Note string }

func (g SongGuidance) ListeningCue() *SongListeningCue {
	if g.ListeningURL == "" || g.ListeningStart == nil {
		return nil
	}
	start := *g.ListeningStart
	return &SongListeningCue{URL: fmt.Sprintf("%s&t=%ds", g.ListeningURL, start),
		Time: fmt.Sprintf("%d:%02d", start/60, start%60), Note: g.ListeningNote}
}
