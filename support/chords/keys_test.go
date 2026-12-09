package chords

import "testing"

func TestWithCapoKeepsShapeAndSoundingKeyDistinct(t *testing.T) {
	for _, test := range []struct {
		shape, sounding string
		capo            int
	}{
		{"C", "C", 0}, {"C", "E", 4}, {"C", "F", 5}, {"C", "C", 12},
		{"Am", "Bm", 2}, {"F#m", "G#m", 2}, {"Bb", "C", 2}, {"Dbm", "Ebm", 2},
		{"B", "C", 1}, {"Cb", "C", 1}, {"B#", "C#", 1}, {"E#", "F#", 1},
	} {
		if got := WithCapo(test.shape, test.capo); got != test.sounding {
			t.Errorf("%s with capo %d = %s, want %s", test.shape, test.capo, got, test.sounding)
		}
	}
	for _, key := range []string{"", "H", "C/G", "Am7", "C<script>", "Cm#", " C"} {
		if got := WithCapo(key, 5); got != "" {
			t.Errorf("invalid chart key %q must not fabricate a sounding key: %s", key, got)
		}
	}
	for _, capo := range []int{-1, 13, 1000} {
		if got := WithCapo("C", capo); got != "" {
			t.Errorf("invalid capo %d must not fabricate a sounding key: %s", capo, got)
		}
	}
}
