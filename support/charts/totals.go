package charts

import (
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const minimumSpotifyTotalRows = 5000

var spotifyArtistIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

type Total struct {
	Rank, Days, PeakRank, TotalStreams int64
	Top10Days, PeakStreams             *int64
	Artist, Title, TrackID             string
	TrackURL, ArtistURL                string
}

func ParseTotals(reader io.Reader) ([]Total, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, fmt.Errorf("parse Kworb totals page: %w", err)
	}
	if pageTitle(doc) != "Spotify Daily Chart Totals - Indonesia" {
		return nil, fmt.Errorf("unexpected Kworb totals page title")
	}
	table := findTotalsTable(doc)
	if table == nil {
		return nil, fmt.Errorf("Kworb totals table not found")
	}

	rows := make([]Total, 0, 5500)
	seen := make(map[string]bool, 5500)
	body := findElement(table, "tbody")
	if body == nil {
		return nil, fmt.Errorf("Kworb totals rows not found")
	}
	for child := body.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || child.Data != "tr" {
			continue
		}
		cells := directCells(child)
		if len(cells) != 7 {
			return nil, fmt.Errorf("unexpected Kworb row column count at source rank %d", len(rows)+1)
		}
		row, err := parseTotalRow(cells, int64(len(rows)+1))
		if err != nil {
			return nil, err
		}
		if seen[row.TrackID] {
			return nil, fmt.Errorf("duplicate Spotify track ID at source rank %d", row.Rank)
		}
		seen[row.TrackID] = true
		rows = append(rows, row)
	}
	if len(rows) < minimumSpotifyTotalRows {
		return nil, fmt.Errorf("Kworb totals table contained only %d rows; expected at least %d", len(rows), minimumSpotifyTotalRows)
	}
	return rows, nil
}

func parseTotalRow(cells []*html.Node, rank int64) (Total, error) {
	var artists []string
	var artistURL string
	var artistCount int
	var title, trackURL, spotifyID string
	var collectLinks func(*html.Node)
	collectLinks = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			var href string
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					href = attr.Val
					break
				}
			}
			if strings.HasPrefix(href, "../artist/") {
				name := strings.TrimSpace(nodeText(n))
				artistID := strings.TrimSuffix(strings.TrimPrefix(href, "../artist/"), ".html")
				if name != "" && spotifyArtistIDPattern.MatchString(artistID) {
					artists = append(artists, name)
					artistCount++
					if artistURL == "" {
						artistURL = absoluteKworbURL(href)
					}
				}
			}
			if strings.HasPrefix(href, "../track/") {
				title = strings.TrimSpace(nodeText(n))
				spotifyID = strings.TrimSuffix(strings.TrimPrefix(href, "../track/"), ".html")
				if trackID.MatchString(spotifyID) {
					trackURL = absoluteKworbURL(href)
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collectLinks(child)
		}
	}
	collectLinks(cells[0])
	if artistCount == 0 || title == "" || !trackID.MatchString(spotifyID) {
		return Total{}, fmt.Errorf("missing artist or track link at source rank %d", rank)
	}

	values := []int64{rank}
	for _, index := range []int{1, 3, 6} {
		value, err := parseKworbInteger(nodeText(cells[index]), false)
		if err != nil {
			return Total{}, fmt.Errorf("invalid numeric cell %d at source rank %d", index+1, rank)
		}
		values = append(values, value)
	}
	top10, err := parseKworbOptionalInteger(nodeText(cells[2]))
	if err != nil {
		return Total{}, fmt.Errorf("invalid Top 10 days at source rank %d", rank)
	}
	peakStreams, err := parseKworbOptionalInteger(nodeText(cells[5]))
	if err != nil {
		return Total{}, fmt.Errorf("invalid peak streams at source rank %d", rank)
	}
	if values[1] == 0 || values[2] == 0 {
		return Total{}, fmt.Errorf("invalid chart days or peak rank at source rank %d", rank)
	}
	return Total{
		Rank: values[0], Days: values[1], PeakRank: values[2], TotalStreams: values[3],
		Top10Days: top10, PeakStreams: peakStreams,
		Artist: strings.Join(artists, ", "), Title: title, TrackID: spotifyID,
		TrackURL: trackURL, ArtistURL: artistURL,
	}, nil
}

func parseKworbOptionalInteger(value string) (*int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := parseKworbInteger(value, false)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func parseKworbInteger(value string, positive bool) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("empty value")
	}
	value = strings.ReplaceAll(value, ",", "")
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 || positive && parsed == 0 {
		return 0, fmt.Errorf("invalid integer")
	}
	return parsed, nil
}

func absoluteKworbURL(path string) string {
	base, _ := url.Parse(TotalsSource)
	relative, _ := url.Parse(path)
	return base.ResolveReference(relative).String()
}

func findTotalsTable(root *html.Node) *html.Node {
	var result *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if result != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "table" {
			for _, attr := range n.Attr {
				if attr.Key == "class" && hasClass(attr.Val, "addpos") && hasClass(attr.Val, "sortable") {
					result = n
					return
				}
			}
		}
		for child := n.FirstChild; child != nil && result == nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return result
}

func findElement(root *html.Node, element string) *html.Node {
	var result *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if result != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == element {
			result = n
			return
		}
		for child := n.FirstChild; child != nil && result == nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return result
}

func pageTitle(root *html.Node) string {
	var title string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if title != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "title" {
			title = strings.TrimSpace(nodeText(n))
			return
		}
		for child := n.FirstChild; child != nil && title == ""; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return title
}

func directCells(row *html.Node) []*html.Node {
	var cells []*html.Node
	for child := row.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "td" {
			cells = append(cells, child)
		}
	}
	return cells
}

func nodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var result strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		result.WriteString(nodeText(child))
	}
	return result.String()
}

func hasClass(value, class string) bool {
	for _, candidate := range strings.Fields(value) {
		if candidate == class {
			return true
		}
	}
	return false
}
