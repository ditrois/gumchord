package charts

import (
	"crypto/sha256"
	"fmt"
	"go.laravel.com/str"
	"golang.org/x/net/html"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const Source = "https://kworb.net/spotify/country/id_daily.html"
const TotalsSource = "https://kworb.net/spotify/country/id_daily_totals.html"

type Entry struct {
	Rank                 int
	Artist, Title, Track string
}

var trackID = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

func Validate(entries []Entry) error {
	if len(entries) != 100 {
		return fmt.Errorf("expected 100 chart rows, got %d; previous chart retained", len(entries))
	}
	seen := make(map[string]bool, len(entries))
	for i, entry := range entries {
		if entry.Rank != i+1 || !trackID.MatchString(entry.Track) || seen[entry.Track] ||
			strings.TrimSpace(entry.Artist) == "" || strings.TrimSpace(entry.Title) == "" ||
			utf8.RuneCountInString(entry.Artist) > 300 || utf8.RuneCountInString(entry.Title) > 300 {
			return fmt.Errorf("invalid chart row %d; previous chart retained", i+1)
		}
		seen[entry.Track] = true
	}
	return nil
}

func SongSlug(artist, title, track string) string {
	base := str.Slug(str.ASCII(artist + " " + title))
	if len(base) > 110 {
		base = strings.TrimRight(base[:110], "-")
	}
	if base == "" {
		base = "lagu"
	}
	digest := sha256.Sum256([]byte(track))
	return fmt.Sprintf("%s-%x", base, digest[:6])
}

func Parse(reader io.Reader) ([]Entry, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, err
	}
	var result []Entry
	var text func(*html.Node) string
	text = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(text(c))
		}
		return b.String()
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "tr" {
			var cells []*html.Node
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && c.Data == "td" {
					cells = append(cells, c)
				}
			}
			if len(cells) >= 3 {
				rank, _ := strconv.Atoi(strings.TrimSpace(text(cells[0])))
				if rank == len(result)+1 && rank <= 100 {
					e := Entry{Rank: rank}
					var links func(*html.Node)
					links = func(c *html.Node) {
						if c.Type == html.ElementNode && c.Data == "a" {
							for _, a := range c.Attr {
								if a.Key != "href" {
									continue
								}
								if strings.Contains(a.Val, "../artist/") {
									if e.Artist != "" {
										e.Artist += ", "
									}
									e.Artist += strings.TrimSpace(text(c))
								}
								if strings.HasPrefix(a.Val, "../track/") {
									e.Track = strings.TrimSuffix(strings.TrimPrefix(a.Val, "../track/"), ".html")
									e.Title = strings.TrimSpace(text(c))
								}
							}
						}
						for ch := c.FirstChild; ch != nil; ch = ch.NextSibling {
							links(ch)
						}
					}
					links(cells[2])
					if e.Artist != "" && e.Title != "" && len(e.Track) == 22 {
						result = append(result, e)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if err := Validate(result); err != nil {
		return nil, err
	}
	return result, nil
}
