package charts

import (
	"fmt"
	"strings"
	"testing"
)

func TestChartRequiresCompleteOrderedSnapshot(t *testing.T) {
	var html strings.Builder
	html.WriteString("<table>")
	for rank := 1; rank <= 100; rank++ {
		fmt.Fprintf(&html, `<tr><td>%d</td><td>=</td><td><a href="../artist/test.html">Artist &amp; Co</a> - <a href="../track/%022d.html">Original %d</a></td></tr>`, rank, rank, rank)
	}
	html.WriteString("</table>")
	rows, err := Parse(strings.NewReader(html.String()))
	if err != nil || len(rows) != 100 || rows[0].Artist != "Artist & Co" || rows[99].Rank != 100 {
		t.Fatalf("parse %d: %v", len(rows), err)
	}
	for _, bad := range []string{"<html>upstream error</html>", strings.Replace(html.String(), "<td>42</td>", "<td>43</td>", 1)} {
		if _, err := Parse(strings.NewReader(bad)); err == nil {
			t.Fatal("partial chart accepted")
		}
	}
}
