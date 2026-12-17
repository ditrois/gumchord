package chordsource

import (
	"context"
	"fmt"
	"golang.org/x/net/html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const MaxBytes = 2 << 20

func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || u.RawQuery != "" || u.Path == "" || u.Path == "/" {
		return fmt.Errorf("use an exact HTTPS chord-page URL without query, fragment or credentials")
	}
	switch strings.ToLower(u.Hostname()) {
	case "chordtela.com", "www.chordtela.com", "chordtela.web.id", "www.chordtela.web.id", "chordindonesia.com", "www.chordindonesia.com":
		return nil
	}
	return fmt.Errorf("unsupported chord source host")
}

func NewClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			ip = ip.Unmap()
			if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
				return nil, fmt.Errorf("source resolved to a non-public address")
			}
		}
		var last error
		for _, ip := range ips {
			conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		if last == nil {
			last = fmt.Errorf("source has no public addresses")
		}
		return nil, last
	}
	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}

func Fetch(ctx context.Context, client *http.Client, raw, title, artist string) (string, error) {
	if err := ValidateURL(raw); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	safe := *client
	safe.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 {
			return fmt.Errorf("too many source redirects")
		}
		if err := ValidateURL(req.URL.String()); err != nil {
			return err
		}
		if strings.TrimPrefix(req.URL.Hostname(), "www.") != strings.TrimPrefix(via[0].URL.Hostname(), "www.") {
			return fmt.Errorf("cross-source redirect refused")
		}
		return nil
	}
	u, _ := url.Parse(raw)
	robots := *u
	robots.Path = "/robots.txt"
	status, body, err := read(ctx, &safe, robots.String(), false)
	if err != nil {
		return "", fmt.Errorf("robots check: %w", err)
	}
	if status == 200 && robotsBlocks(string(body), u.Path) {
		return "", fmt.Errorf("source robots policy disallows this path")
	}
	if status != 200 && status != 404 && status != 410 {
		return "", fmt.Errorf("robots returned HTTP %d", status)
	}
	status, body, err = read(ctx, &safe, raw, true)
	if err != nil {
		return "", err
	}
	if status != 200 {
		return "", fmt.Errorf("source returned HTTP %d", status)
	}
	return Extract(strings.NewReader(string(body)), title, artist)
}

func read(ctx context.Context, client *http.Client, raw string, requireHTML bool) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", "GumChordReferenceImporter/1.0 (+https://gumchord.com)")
	response, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	if requireHTML && response.StatusCode == 200 && !strings.HasPrefix(strings.ToLower(response.Header.Get("Content-Type")), "text/html") {
		return 0, nil, fmt.Errorf("source did not return HTML")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxBytes+1))
	if err != nil {
		return 0, nil, err
	}
	if len(body) > MaxBytes {
		return 0, nil, fmt.Errorf("source exceeds 2 MiB")
	}
	return response.StatusCode, body, nil
}

func robotsBlocks(body, path string) bool {
	body = strings.TrimPrefix(body, "\ufeff")
	applicable := false
	seenRule := false
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		if key == "user-agent" {
			if seenRule {
				applicable = false
				seenRule = false
			}
			applicable = applicable || value == "*" || strings.Contains(strings.ToLower(value), "gumchord")
		}
		if key == "allow" || key == "disallow" {
			seenRule = true
		}
		if applicable && key == "disallow" && value != "" {
			pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(strings.TrimSuffix(value, "$")), `\*`, ".*")
			if strings.HasSuffix(value, "$") {
				pattern += "$"
			}
			if matched, _ := regexp.MatchString(pattern, path); matched {
				return true
			}
		}
	}
	return false
}

func Extract(reader io.Reader, title, artist string) (string, error) {
	doc, err := html.Parse(reader)
	if err != nil {
		return "", err
	}
	pageTitle := ""
	blocks := []*html.Node{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if n.Data == "title" {
				pageTitle = text(n)
			}
			if n.Data == "pre" {
				blocks = append(blocks, n)
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if !MatchesIdentity(pageTitle, title, artist) {
		return "", fmt.Errorf("source title does not establish this exact artist/song; verify manually")
	}
	if len(blocks) != 1 {
		return "", fmt.Errorf("expected one unambiguous chord block, found %d; manual extraction required", len(blocks))
	}
	body := text(blocks[0])
	if len([]rune(body)) > 100000 || !regexp.MustCompile(`(?m)(?:^|[\s\[])[A-G](?:#|b)?(?:m|maj|min|sus|dim|aug|add)?[0-9]*(?:/[A-G](?:#|b)?)?(?:[\s\]]|$)`).MatchString(body) {
		return "", fmt.Errorf("source block has no recognizable chord or exceeds size limit")
	}
	return body, nil
}

func MatchesIdentity(pageTitle, title, artist string) bool {
	page := " " + normalize(pageTitle) + " "
	title, artist = normalize(title), normalize(artist)
	return title != "" && artist != "" && strings.Contains(page, " "+title+" ") && strings.Contains(page, " "+artist+" ")
}

func normalize(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, s)), " ")
}
func text(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Type == html.ElementNode {
		if n.Data == "script" || n.Data == "style" || n.Data == "iframe" {
			return ""
		}
		if n.Data == "br" {
			return "\n"
		}
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(text(c))
	}
	return b.String()
}
