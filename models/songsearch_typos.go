package models

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"golang.org/x/text/cases"
)

const (
	maxTypoQueryWords = 5
	maxTypoWordLength = 32
	maxTypoDocuments  = 48
	maxTypoTerms      = 384
)

func suggestedSearch(ctx context.Context, query searchText) (string, error) {
	if len(query.words) == 0 || len(query.words) > maxTypoQueryWords {
		return "", nil
	}
	words := strings.Fields(query.folded)
	corrected := slices.Clone(query.words)
	changes := 0
	for i, word := range words {
		size := utf8.RuneCountInString(word)
		if size < 4 || size > maxTypoWordLength || strings.IndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) }) >= 0 {
			continue
		}
		next, err := suggestSearchWord(ctx, word, size)
		if err != nil {
			return "", err
		}
		if next != "" {
			corrected[i] = next
			changes++
		}
		if changes > 2 {
			return "", nil
		}
	}
	if changes == 0 {
		return "", nil
	}
	return strings.Join(corrected, " "), nil
}

func suggestSearchWord(ctx context.Context, word string, size int) (string, error) {
	known, err := db.Select[string](ctx, "select term from song_search_vocabulary where term=? limit 1", word)
	if err != nil || len(known) != 0 {
		return "", err
	}
	runes := []rune(word)
	grams := make([]string, 0, len(runes)-2)
	for i := 0; i+3 <= len(runes); i++ {
		part := quoteSearchTerm(string(runes[i : i+3]))
		if !slices.Contains(grams, part) {
			grams = append(grams, part)
		}
	}
	type document struct{ Title, ArtistNames, Aliases string }
	docs, err := db.Select[document](ctx, `select title,coalesce(artist_names,'') as artist_names,coalesce(aliases,'') as aliases
		from song_search where song_search match ? order by rank,rowid limit ?`,
		strings.Join(grams, " OR "), maxTypoDocuments)
	if err != nil {
		return "", err
	}

	fold := cases.Fold()
	terms := make(map[string]bool)
	for _, doc := range docs {
		for _, term := range strings.FieldsFunc(accentFold(fold.String(doc.Title+" "+doc.ArtistNames+" "+doc.Aliases)), searchTokenSeparator) {
			if utf8.RuneCountInString(term) <= maxTypoWordLength && len(terms) < maxTypoTerms {
				terms[term] = true
			}
		}
	}

	limit := 2
	if size <= 6 {
		limit = 1
		// A short transposition or substitution can remove every shared trigram.
		// Probe the indexed vocabulary for the bounded Latin one-edit neighborhood.
		variants := shortSearchVariants(runes)
		known, err := db.Select[string](ctx, "select term from song_search_vocabulary where term in ("+searchPlaceholders(len(variants))+")", variants...)
		if err != nil {
			return "", err
		}
		for _, term := range known {
			terms[term] = true
		}
	}

	best, distance, ambiguous := "", limit+1, false
	for term := range terms {
		edits := searchEditDistance(runes, []rune(term), limit)
		if edits == 0 || edits > limit {
			continue
		}
		if edits < distance {
			best, distance, ambiguous = term, edits, false
		} else if edits == distance {
			ambiguous = true
		}
	}
	if ambiguous {
		return "", nil
	}
	return best, nil
}

func shortSearchVariants(word []rune) []any {
	const alphabet = "abcdefghijklmnopqrstuvwxyz"
	seen := make(map[string]bool)
	add := func(s string) { seen[s] = true }
	for i := 0; i <= len(word); i++ {
		before, after := string(word[:i]), string(word[i:])
		for _, char := range alphabet {
			add(before + string(char) + after)
		}
		if i == len(word) {
			break
		}
		rest := string(word[i+1:])
		add(before + rest)
		for _, char := range alphabet {
			if char != word[i] {
				add(before + string(char) + rest)
			}
		}
		if i+1 < len(word) {
			add(before + string(word[i+1]) + string(word[i]) + string(word[i+2:]))
		}
	}
	args := make([]any, 0, len(seen))
	for term := range seen {
		args = append(args, term)
	}
	return args
}

// Optimal string alignment counts one adjacent transposition as a single edit.
func searchEditDistance(a, b []rune, limit int) int {
	if len(a) > len(b)+limit || len(b) > len(a)+limit {
		return limit + 1
	}
	var rows [3][maxTypoWordLength + 1]int
	for j := range b {
		rows[0][j+1] = j + 1
	}
	for i := 1; i <= len(a); i++ {
		current, previous := &rows[i%3], &rows[(i-1)%3]
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				current[j] = min(current[j], rows[(i-2)%3][j-2]+1)
			}
		}
	}
	return rows[len(a)%3][len(b)]
}
