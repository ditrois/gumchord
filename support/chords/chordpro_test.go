package chords

import "testing"

func TestParseChordPlacementAndSections(t *testing.T) {
	lines := Parse("{comment: Intro}\n[C]Rumah [G/B]kita\n\n{start_of_chorus}\n[Fmaj7]Sore")
	if len(lines) != 5 || lines[0].Label != "Intro" || lines[3].Label != "Reff" {
		t.Fatalf("unexpected sections: %#v", lines)
	}
	if len(lines[1].Segments) != 2 || lines[1].Segments[0].Chord != "C" || lines[1].Segments[0].Text != "Rumah " || lines[1].Segments[1].Chord != "G/B" {
		t.Fatalf("lost chord placement: %#v", lines[1])
	}
}
func TestParsePreservesMalformedAndUntrustedText(t *testing.T) {
	lines := Parse("[not a chord]hello\n[C\n[C]<script>x</script>")
	if lines[0].Segments[0].Text != "[not a chord]hello" || lines[1].Segments[0].Text != "[C" || lines[2].Segments[0].Text != "<script>x</script>" {
		t.Fatalf("unexpected content loss: %#v", lines)
	}
}
