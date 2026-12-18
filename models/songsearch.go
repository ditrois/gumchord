package models

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	combinedTitleMatch = iota + 1
	exactTitleMatch
	exactArtistMatch
	allWordsMatch
	prefixMatch
	substringMatch
)

const songPageSize = 24

type searchCandidate struct {
	ID          int64
	Title       string
	ArtistNames string
	Aliases     string
	Views       int64
	CapturedOn  string
}

type rankedSong struct {
	id         int64
	tier       int
	folded     bool
	exactWords int
	titleWords int
	popularity float64
}

type searchText struct {
	original string
	folded   string
	words    []string
}

func SearchSongs(ctx context.Context, f Filters) ([]SongCard, int, string, error) {
	if f.Query == "" {
		cards, total, err := unrankedSongs(ctx, f)
		return cards, total, "", err
	}

	query := newSearchText(f.Query, cases.Fold())
	if query.original == "" || strings.ContainsRune(f.Query, 0) || !utf8.ValidString(f.Query) {
		return nil, 0, "", nil
	}
	// The literal query is kept verbatim so a name with punctuation still matches it.
	rankings, err := rankedCandidates(ctx, f, query)
	if err != nil {
		return nil, 0, "", err
	}

	suggestion := ""
	if len(rankings) < 5 && (len(rankings) == 0 || rankings[0].tier == substringMatch) {
		corrected, err := suggestedSearch(ctx, query)
		if err != nil {
			return nil, 0, "", err
		}
		if corrected != "" {
			correctedFilter := f
			correctedFilter.Query = corrected
			matches, err := rankedCandidates(ctx, correctedFilter, newSearchText(corrected, cases.Fold()))
			if err != nil {
				return nil, 0, "", err
			}
			literal := rankings
			for _, match := range matches {
				if match.tier > allWordsMatch {
					break
				}
				if !slices.ContainsFunc(literal, func(ranked rankedSong) bool { return ranked.id == match.id }) {
					rankings = append(rankings, match)
					suggestion = corrected
				}
				if len(rankings) == songPageSize+len(literal) {
					break
				}
			}
		}
	}

	total := len(rankings)
	page := max(f.Page, 1)
	if total == 0 || page > (total-1)/songPageSize+1 {
		return nil, total, suggestion, nil
	}
	offset := (page - 1) * songPageSize
	cards, err := searchCards(ctx, rankings[offset:min(total, offset+songPageSize)])
	return cards, total, suggestion, err
}

func rankedCandidates(ctx context.Context, f Filters, query searchText) ([]rankedSong, error) {
	matches := "select rowid as id from song_search where song_search match ?"
	args := []any{quoteSearchTerm(f.Query)}
	if !useTrigramSearch(f.Query) {
		const literalMatch = `select rowid as id from song_search
			where title like ? escape '\' or artist_names like ? escape '\' or aliases like ? escape '\'`
		matches = literalMatch
		pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(f.Query) + "%"
		args = []any{pattern, pattern, pattern}
	}
	if terms := indexedSearchTerms(query); len(terms) != 0 {
		matches += " union select rowid from song_search_words where song_search_words match ?"
		args = append(args, wordSearchExpression(terms))
	}
	condition, filterArgs := songFilterConditions(f)
	args = append(args, filterArgs...)
	statement := `with hits as (` + matches + `)
		select d.rowid as id,d.title,coalesce(d.artist_names,'') as artist_names,coalesce(d.aliases,'') as aliases,
			coalesce(y.views,0) as views,coalesce(y.captured_on,'') as captured_on
		from hits h cross join song_search_words d on d.rowid=h.id
		cross join songs s indexed by published_song_search_video on s.id=h.id
		left join youtube_snapshots y on y.id=(
			select id from youtube_snapshots
			where song_id=s.id and youtube_url=s.youtube_url order by captured_on desc,id desc limit 1)
		where s.status='published'` + condition
	rows, err := db.Select[searchCandidate](ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	now := date.Now(ctx).UTC()
	chart, err := searchChartRanks(ctx, now)
	if err != nil {
		return nil, err
	}
	out := make([]rankedSong, 0, len(rows))
	fold := cases.Fold()
	videoDates := newSearchVideoDates(now)
	for _, row := range rows {
		rank := rankCandidate(query, row, fold)
		if rank.tier == 0 {
			continue
		}
		rank.id = row.ID
		rank.popularity = .6*chart[row.ID] + .4*videoDates.signal(row.Views, row.CapturedOn)
		out = append(out, rank)
	}
	slices.SortFunc(out, compareRankedSongs)
	return out, nil
}

func newSearchText(input string, fold cases.Caser) searchText {
	original := normalizedSearchText(input, fold)
	var words []string
	if strings.IndexFunc(original, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) && r != ' '
	}) == -1 {
		words = strings.Fields(original)
	}
	return searchText{original, accentFold(original), words}
}

func normalizedSearchText(input string, fold cases.Caser) string {
	for i := 0; i < len(input); i++ {
		ch := input[i]
		switch {
		case ch >= utf8.RuneSelf || ch < ' ' && ch != '\x1f':
			return norm.NFC.String(fold.String(strings.Join(strings.Fields(input), " ")))
		case ch == ' ' && (i == 0 || i == len(input)-1 || input[i-1] == ' '):
			return norm.NFC.String(fold.String(strings.Join(strings.Fields(input), " ")))
		}
	}
	return strings.ToLower(input)
}

func accentFold(input string) string {
	// Match unicode61's Latin diacritic folding while keeping other scripts distinct.
	if strings.IndexFunc(input, func(r rune) bool { return r > unicode.MaxASCII }) == -1 {
		return input
	}
	var b strings.Builder
	latin := false
	for _, r := range norm.NFD.String(input) {
		if !unicode.IsMark(r) {
			latin = unicode.Is(unicode.Latin, r)
		}
		if !latin || !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String())
}

func searchTokenSeparator(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
}

func searchAliasSeparator(r rune) bool {
	return r == ',' || r == ';' || r == '|' || r == '\r' || r == '\n' || r == '\x1f'
}

func indexedSearchTerms(query searchText) []string {
	if query.words != nil {
		return query.words
	}
	fields := strings.Fields(query.original)
	if len(fields) < 2 {
		return nil
	}
	// Use word lookup to find a possible exact title and artist even when a name contains punctuation.
	return strings.FieldsFunc(query.original, searchTokenSeparator)
}

func wordSearchExpression(words []string) string {
	parts := make([]string, len(words))
	for i, word := range words {
		parts[i] = quoteSearchTerm(word)
		if utf8.RuneCountInString(word) >= 2 {
			parts[i] += "*"
		}
	}
	return strings.Join(parts, " AND ")
}

func quoteSearchTerm(word string) string {
	return `"` + strings.ReplaceAll(word, `"`, `""`) + `"`
}

func rankCandidate(q searchText, row searchCandidate, fold cases.Caser) rankedSong {
	title := normalizedSearchText(row.Title, fold)
	artist := normalizedSearchText(row.ArtistNames, fold)

	original := matchSearchFields(q.original, q.words, title, artist, row.Aliases, fold, false)
	if q.words == nil {
		if original.tier == 0 && containsSearchLiteral(q.original, title, artist, row.Aliases, fold) {
			original = literalSearchRank(q.original, title)
		}
		return original
	}
	folded := original
	foldedTitle, foldedArtist, foldedAliases := accentFold(title), accentFold(artist), accentFold(row.Aliases)
	if q.folded != q.original || foldedTitle != title || foldedArtist != artist || foldedAliases != row.Aliases {
		folded = matchSearchFields(q.folded, strings.Fields(q.folded), foldedTitle, foldedArtist, foldedAliases, fold, true)
		folded.folded = true
	}
	if original.tier == 0 && containsSearchLiteral(q.original, title, artist, row.Aliases, fold) {
		original = literalSearchRank(q.original, title)
	}
	if folded.tier != 0 && (original.tier == 0 || compareRankedSongs(folded, original) < 0) {
		return folded
	}
	return original
}

func containsSearchLiteral(query, title, artist, aliases string, fold cases.Caser) bool {
	return strings.Contains(title, query) || strings.Contains(strings.ReplaceAll(artist, "\x1f", ", "), query) ||
		strings.Contains(normalizedSearchText(aliases, fold), query)
}

func literalSearchRank(query, title string) rankedSong {
	rank := rankedSong{tier: substringMatch}
	if strings.Contains(title, query) {
		rank.titleWords = 1
	}
	return rank
}

func matchSearchFields(query string, words []string, title, artist, aliases string, fold cases.Caser, folded bool) rankedSong {
	if title == query {
		return rankedSong{tier: exactTitleMatch}
	}

	names := strings.Split(artist, "\x1f")
	if len(names) > 1 {
		names = append(names, strings.Join(names, ", "))
	}
	for _, name := range names {
		if query == title+" "+name || query == name+" "+title {
			return rankedSong{tier: combinedTitleMatch}
		}
	}
	for _, name := range names {
		if name == query {
			return rankedSong{tier: exactArtistMatch}
		}
	}
	for _, alias := range strings.FieldsFunc(aliases, searchAliasSeparator) {
		alias = normalizedSearchText(alias, fold)
		if folded {
			alias = accentFold(alias)
		}
		if alias == query {
			return rankedSong{tier: exactArtistMatch}
		}
	}

	if len(words) == 0 {
		return rankedSong{}
	}
	aliases = fold.String(aliases)
	if folded {
		aliases = accentFold(aliases)
	}
	result := rankedSong{tier: allWordsMatch}
	for _, word := range words {
		titleMatch := wordMatch(title, word)
		if titleMatch == allWordsMatch {
			result.exactWords++
			result.titleWords++
			continue
		}
		artistMatch := wordMatch(artist, word)
		aliasMatch := wordMatch(aliases, word)
		if artistMatch == allWordsMatch || aliasMatch == allWordsMatch {
			result.exactWords++
			continue
		}
		if utf8.RuneCountInString(word) >= 2 &&
			(titleMatch == prefixMatch || artistMatch == prefixMatch || aliasMatch == prefixMatch) {
			result.tier = prefixMatch
			if titleMatch == prefixMatch {
				result.titleWords++
			}
			continue
		}
		return rankedSong{}
	}
	return result
}

func wordMatch(text, word string) int {
	match := 0
	for start := 0; start < len(text); {
		at := strings.Index(text[start:], word)
		if at < 0 {
			break
		}
		at += start
		end := at + len(word)
		start = at + 1
		previous, _ := utf8.DecodeLastRuneInString(text[:at])
		if at > 0 && !searchTokenSeparator(previous) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(text[end:])
		if end == len(text) || searchTokenSeparator(next) {
			return allWordsMatch
		}
		match = prefixMatch
	}
	return match
}

func compareRankedSongs(a, b rankedSong) int {
	if a.tier != b.tier {
		return a.tier - b.tier
	}
	if a.folded != b.folded {
		if a.folded {
			return 1
		}
		return -1
	}
	if a.exactWords != b.exactWords {
		return b.exactWords - a.exactWords
	}
	if a.titleWords != b.titleWords {
		return b.titleWords - a.titleWords
	}
	if a.popularity > b.popularity || (a.popularity == b.popularity && a.id > b.id) {
		return -1
	}
	if a.popularity < b.popularity || a.id < b.id {
		return 1
	}
	return 0
}

func searchChartRanks(ctx context.Context, now time.Time) (map[int64]float64, error) {
	const chartDateLayout = "2006-01-02 15:04:05"
	type signal struct {
		ID        int64
		Rank      int
		UpdatedAt string
	}
	rows, err := db.Select[signal](ctx, `select min(s.id) as id,c.rank,c.updated_at
		from chart_entries c
		cross join songs s indexed by published_song_chart_title on lower(trim(s.title))=lower(trim(c.title))
		cross join song_search_words d on d.rowid=s.id
		where c.rank between 1 and 100 and c.updated_at between ? and ?
		and s.status='published' and lower(trim(replace(d.artist_names,char(31),', ')))=lower(trim(c.artist))
		and not exists (select 1 from chart_entries other where other.track<>c.track
			and lower(trim(other.title))=lower(trim(c.title)) and lower(trim(other.artist))=lower(trim(c.artist)))
		group by c.rank having count(*)=1`,
		now.AddDate(0, 0, -14).Format(chartDateLayout), now.Format(chartDateLayout))
	if err != nil {
		return nil, err
	}
	out := make(map[int64]float64, len(rows))
	for _, row := range rows {
		if _, err := time.Parse(chartDateLayout, row.UpdatedAt); err == nil {
			out[row.ID] = max(out[row.ID], float64(101-row.Rank)/100)
		}
	}
	return out, nil
}

type searchVideoDates struct{ today, cutoff string }

func newSearchVideoDates(now time.Time) searchVideoDates {
	wita := now.In(time.FixedZone("WITA", 8*60*60))
	return searchVideoDates{wita.Format(time.DateOnly), wita.AddDate(0, 0, -90).Format(time.DateOnly)}
}

func (dates searchVideoDates) signal(views int64, capturedOn string) float64 {
	if views <= 0 || capturedOn > dates.today {
		return 0
	}
	if _, err := time.Parse(time.DateOnly, capturedOn); err != nil {
		return 0
	}
	const viewCap = 100_000_000
	score := math.Log1p(float64(min(views, viewCap))) / math.Log1p(viewCap)
	if capturedOn < dates.cutoff {
		score *= .5
	}
	return score
}

func searchCards(ctx context.Context, ranked []rankedSong) ([]SongCard, error) {
	args := make([]any, len(ranked))
	for i, hit := range ranked {
		args[i] = hit.id
	}
	type row struct {
		SongCard
		CreditsJSON string
	}
	const columns = `s.language,s.id,s.title,s.slug,s.musical_key,s.genre,s.difficulty,s.featured,
		replace(d.artist_names,char(31),', ') as artist_name,a.slug as artist_slug`
	rows, err := db.Select[row](ctx, "select "+columns+`,
		(select json_group_array(json_object('id',id,'name',name,'slug',slug)) from (
			select a.id,a.name,a.slug,0 as position
			union all select ca.id,ca.name,ca.slug,c.position
			from song_collaborators c cross join artists ca on ca.id=c.artist_id
			where c.song_id=s.id and c.artist_id<>s.artist_id order by position,id)) as credits_json
		from songs s join artists a on a.id=s.artist_id cross join song_search_words d on d.rowid=s.id
		where s.status='published' and s.id in (`+searchPlaceholders(len(args))+")", args...)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]SongCard, len(rows))
	for _, card := range rows {
		if err := json.Unmarshal([]byte(card.CreditsJSON), &card.Artists); err != nil {
			return nil, err
		}
		for i := range card.Artists {
			card.Artists[i].SongID = card.ID
		}
		byID[card.ID] = card.SongCard
	}
	ordered := make([]SongCard, 0, len(rows))
	for _, hit := range ranked {
		if card, ok := byID[hit.id]; ok {
			ordered = append(ordered, card)
		}
	}
	return ordered, nil
}

func searchPlaceholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}
