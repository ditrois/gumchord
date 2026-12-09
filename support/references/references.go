package references

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Part struct {
	Text string
	URL  string
}

func Parse(notes string) []Part {
	var parts []Part
	var pending strings.Builder
	flush := func() {
		if pending.Len() > 0 {
			parts = append(parts, Part{Text: pending.String()})
			pending.Reset()
		}
	}
	for _, line := range strings.SplitAfter(notes, "\n") {
		text := strings.TrimSpace(line)
		label, destination := "", ""
		if safeURL(text) {
			label, destination = strings.TrimSpace(pending.String()), text
			pending.Reset()
		} else if i := urlStart(text); i > 0 {
			previous, _ := utf8.DecodeLastRuneInString(text[:i])
			if unicode.IsSpace(previous) && safeURL(text[i:]) {
				flush()
				label, destination = strings.TrimSpace(text[:i]), text[i:]
			}
		}
		if destination == "" {
			pending.WriteString(line)
			if text == "" {
				flush()
			}
			continue
		}
		label = strings.TrimSuffix(label, ":")
		if label == "" {
			label = destination
		}
		parts = append(parts, Part{Text: label, URL: destination})
		if strings.HasSuffix(line, "\n") {
			parts = append(parts, Part{Text: "\n"})
		}
	}
	flush()
	return parts
}

func urlStart(text string) int {
	lower := strings.ToLower(text)
	http, https := strings.Index(lower, "http://"), strings.Index(lower, "https://")
	if http < 0 || https >= 0 && https < http {
		return https
	}
	return http
}

func safeURL(raw string) bool {
	if strings.ContainsAny(raw, "\\<>\"`") || strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Opaque == ""
}
