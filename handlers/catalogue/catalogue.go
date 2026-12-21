package catalogue

import (
	"app/models"
	"app/support/chords"
	"app/support/references"
	"app/support/tuner"
	"encoding/xml"
	"fmt"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Page struct {
	TunerPresets                                 []tuner.Instrument
	Chart                                        []models.ChartEntry
	Artist                                       models.Artist
	ArtistReferences                             []references.Part
	ArtistOfficialLabel                          string
	Title, Description, Canonical, Active, Query string
	SiteURL                                      string
	CapoKey                                      string
	Songs                                        []models.SongCard
	Artists                                      []models.Artist
	Song                                         models.Song
	Lines                                        []chartLine
	Sections                                     []chartLine
	OpeningChords                                []string
	ChartSetupNotes                              []string
	PlayingNoteSections                          []playingNoteSection
	Arrangement                                  *models.SongArrangement
	ListeningCue                                 *models.SongListeningCue
	PracticeLinks                                []models.SongPracticeLink
	Total                                        int
	ArtistCount                                  int
	Heading, Intro, Previous, Next, SearchPath   string
	Suggestion, SuggestionURL                    string
}

func base(r *web.Request, title, description, active string) Page {
	siteURL := strings.TrimRight(config.From(r).App.URL, "/")
	return Page{Title: title, Description: description, Active: active, SiteURL: siteURL, Canonical: siteURL + r.URL.EscapedPath()}
}
func render(name string, p Page) *web.Response {
	return web.View(name, p).WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Referrer-Policy", "strict-origin-when-cross-origin")
}
func Index(r *web.Request) *web.Response {
	p := base(r, "GumChord — Temukan chord, mainkan ceritamu", "Chord gitar dan lirik yang nyaman dibaca. Cari lagu, transpose nada, dan latihan dengan autoscroll.", "home")
	var err error
	p.Songs, p.Total, err = models.Songs(r, models.Filters{FeaturedFirst: true})
	if err != nil {
		return web.Fail(err)
	}
	if len(p.Songs) > 1 {
		p.Songs = p.Songs[:1]
	}
	p.Chart, err = models.Chart(r, 100)
	if err != nil {
		return web.Fail(err)
	}
	return render("home", p)
}
func Songs(r *web.Request) *web.Response { return songList(r, nil) }

func songList(r *web.Request, artist *models.Artist) *web.Response {
	artistSlug, artistName := "", ""
	if artist != nil {
		artistSlug, artistName = artist.Slug, artist.Name
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 120 {
		return web.Abort(http.StatusBadRequest)
	}

	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			return web.Abort(http.StatusBadRequest)
		}
		page = n
	}
	p := base(r, "Daftar chord gitar — GumChord", "Jelajahi chord dan cari lagu berdasarkan judul atau nama artis.", "songs")
	p.Query = q
	p.Heading = "Temukan lagu berikutnya."
	p.Intro = "Dari petikan pertama sampai reff terakhir."
	p.SearchPath = "/chord"
	if artistSlug != "" {
		p.Title = "Chord " + artistName + " — GumChord"
		p.Heading = artistName
		p.Intro = "Kumpulan chord untuk menemani latihanmu."
		p.SearchPath = "/artis/" + artistSlug
		p.Active = "artists"
		p.Artist = *artist
		p.ArtistReferences = references.Parse(artist.SourceNotes)
		p.ArtistOfficialLabel = officialArtistLabel(artist.OfficialURL)
		if artist.Summary != "" {
			p.Intro = artist.Summary
			p.Description = artist.Summary
		}
	}
	var err error
	p.Songs, p.Total, p.Suggestion, err = models.SearchSongs(r, models.Filters{Query: q, Artist: artistSlug, Page: page})
	if err != nil {
		return web.Fail(err)
	}
	if p.Suggestion != "" {
		p.SuggestionURL = p.SearchPath + "?" + url.Values{"q": {p.Suggestion}}.Encode()
	}
	if page > 1 && len(p.Songs) == 0 {
		return web.Abort(http.StatusNotFound)
	}
	if artist != nil && artist.Summary == "" {
		p.Description = artistDescription(artist.Name, p.Songs)
	}
	if q != "" {
		p.Title = "Hasil pencarian: " + q + " — GumChord"
		p.Heading = "Hasil pencarian"
	} else if page > 1 {
		p.Canonical += "?page=" + strconv.Itoa(page)
	}
	link := func(n int) string {
		v := url.Values{}
		if q != "" {
			v.Set("q", q)
		}
		if n > 1 {
			v.Set("page", strconv.Itoa(n))
		}
		if len(v) == 0 {
			return p.SearchPath
		}
		return p.SearchPath + "?" + v.Encode()
	}
	if page > 1 {
		p.Previous = link(page - 1)
	}
	if page*24 < p.Total {
		p.Next = link(page + 1)
	}
	response := render("songs", p)
	if q != "" {
		response.WithHeader("X-Robots-Tag", "noindex,follow")
	}
	return response
}

func officialArtistLabel(raw string) string {
	u, err := url.Parse(raw)
	if err == nil {
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		if host == "youtube.com" && (strings.HasPrefix(u.Path, "/@") || strings.HasPrefix(u.Path, "/channel/") || strings.HasPrefix(u.Path, "/c/") || strings.HasPrefix(u.Path, "/user/")) {
			return "Kanal resmi"
		}
		if host == "linktr.ee" {
			return "Kumpulan tautan"
		}
	}
	return "Tautan resmi"
}

func artistDescription(name string, songs []models.SongCard) string {
	description := "Chord gitar " + name
	titles := make([]string, min(3, len(songs)))
	for i := range titles {
		titles[i] = songs[i].Title
	}
	if len(titles) == 0 {
		return description + ". Lihat lirik dan ubah nada di GumChord."
	}
	if len(titles) == 1 {
		return description + ": " + titles[0] + ". Lihat lirik, ubah nada, dan latihan dengan autoscroll di GumChord."
	}
	join := " dan "
	if len(titles) > 2 {
		join = ", dan "
	}
	return description + ": " + strings.Join(titles[:len(titles)-1], ", ") + join + titles[len(titles)-1] + ". Lihat lirik dan ubah nada di GumChord."
}

func Show(r *web.Request) *web.Response {
	song, err := models.SongBySlug(r, r.PathValue("song"))
	if err != nil {
		return web.Fail(err)
	}
	title := "Chord " + song.ArtistName + " — " + song.Title + " | Lirik Lagu dan Kunci Gitar Mudah | GumChord"
	description := "Chord dan lirik lagu"
	if song.Language != "" {
		description += " berbahasa " + song.Language
	}
	description += ": " + song.Title + " dari " + song.ArtistName + ". Ubah nada dan latihan gitar dengan autoscroll."
	p := base(r, title, description, "songs")
	p.Song = song
	p.CapoKey = chords.WithCapo(song.MusicalKey, song.Capo)
	parsed := chords.Parse(song.Chordpro)
	p.Lines, p.Sections, p.OpeningChords, p.ChartSetupNotes = songChart(parsed)
	p.Arrangement = song.Arrangement(song.MusicalKey, song.Capo, parsed)
	p.ListeningCue = song.ListeningCue()
	p.PlayingNoteSections = splitPlayingNotes(song.PlayingNotes)
	p.PracticeLinks, err = models.SongPracticeLinks(r, song.ID, true)
	if err != nil {
		return web.Fail(err)
	}
	if len(p.PracticeLinks) == 0 {
		p.Songs, _, err = models.Songs(r, models.Filters{Artist: song.ArtistSlug})
		if err != nil {
			return web.Fail(err)
		}
		related := []models.SongCard{}
		for _, s := range p.Songs {
			if s.ID != song.ID && len(related) < 3 {
				related = append(related, s)
			}
		}
		p.Songs = related
	}
	p.Chart, err = models.Chart(r, 40)
	if err != nil {
		return web.Fail(err)
	}
	return render("song", p)
}
func Artists(r *web.Request) *web.Response {
	p := base(r, "Daftar artis — GumChord", "Temukan chord berdasarkan nama artis dan penulis lagu.", "artists")
	var err error
	p.Artists, err = models.Artists(r)
	if err != nil {
		return web.Fail(err)
	}
	return render("artists", p)
}
func Artist(r *web.Request) *web.Response {
	slug := r.PathValue("artist")
	target, err := models.ArtistRedirect(r, slug)
	if err != nil {
		return web.Fail(err)
	}
	if target != "" {
		path := "/artis/" + target
		if r.URL.RawQuery != "" {
			path += "?" + r.URL.RawQuery
		}
		return web.Redirect(path).WithStatus(http.StatusMovedPermanently)
	}
	artist, err := db.SelectOne[models.Artist](r, "select a.* from artists a where a.slug=? and "+models.PublishedArtistExists, slug)
	if err != nil {
		return web.Fail(err)
	}
	return songList(r, &artist)
}
func Tools(r *web.Request) *web.Response {
	return render("tools", base(r, "Tool transpose chord — GumChord", "Ubah nada chord gitar, termasuk slash chord, langsung di browser.", "tools"))
}
func Tuner(r *web.Request) *web.Response {
	p := base(r, "Tuner gitar, guitalele & ukulele — GumChord", "Stem gitar standar, guitalele dan ukulele high-G dengan nada acuan atau deteksi mikrofon langsung di perangkatmu.", "tuner")
	var err error
	p.TunerPresets, err = tuner.Presets()
	if err != nil {
		return web.Fail(err)
	}
	return render("tuner", p)
}
func Saved(r *web.Request) *web.Response {
	return render("saved", base(r, "Chord tersimpan — GumChord", "Daftar chord favorit yang kamu simpan di perangkat ini.", "saved")).WithHeader("X-Robots-Tag", "noindex,follow")
}
func About(r *web.Request) *web.Response {
	return render("about", base(r, "Tentang GumChord", "Ruang sederhana untuk menemukan chord dan menikmati latihan gitar.", "about"))
}
func Privacy(r *web.Request) *web.Response {
	return render("privacy", base(r, "Kebijakan privasi — GumChord", "Penggunaan data pribadi, cookie, komentar dan layanan Google di GumChord.", ""))
}
func Sitemap(r *web.Request) *web.Response {
	type entry struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	type sitemap struct {
		XMLName xml.Name `xml:"urlset"`
		XMLNS   string   `xml:"xmlns,attr"`
		URLs    []entry  `xml:"url"`
	}
	root := strings.TrimRight(config.From(r).App.URL, "/")
	out := sitemap{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, path := range []string{"/", "/chord", "/artis", "/tools/transpose", "/tools/tuner", "/tentang", "/kontak", "/privasi", "/request-chord"} {
		out.URLs = append(out.URLs, entry{Loc: root + path})
	}
	songs, err := db.Select[struct {
		ID                            int64
		Slug, ContentHash, ModifiedAt string
		HasRecord                     bool
	}](r, "select s.id,s.slug,d.song_id is not null as has_record,coalesce(d.content_hash,'') as content_hash,coalesce(d.modified_at,'') as modified_at from songs s left join song_content_dates d on d.song_id=s.id where s.status='published' order by s.slug")
	if err != nil {
		return web.Fail(err)
	}
	ids := []int64{}
	for _, song := range songs {
		if song.ModifiedAt != "" {
			ids = append(ids, song.ID)
		}
	}
	hashes, err := models.SongContentHashes(r, ids)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	var dates struct{ valid, missing, stale, invalid, future int }
	for _, song := range songs {
		item := entry{Loc: root + "/chord/" + url.PathEscape(song.Slug)}
		layout := time.RFC3339
		if len(song.ModifiedAt) == len(time.DateOnly) {
			layout = time.DateOnly
		}
		changed, err := time.Parse(layout, song.ModifiedAt)
		switch {
		case !song.HasRecord:
			dates.missing++
		case err != nil || changed.Year() < 1:
			dates.invalid++
		case changed.After(now):
			dates.future++
		case song.ContentHash != hashes[song.ID].Exact:
			dates.stale++
		default:
			dates.valid++
			item.LastMod = changed.UTC().Format(layout)
		}
		out.URLs = append(out.URLs, item)
	}
	artists, err := models.Artists(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, a := range artists {
		out.URLs = append(out.URLs, entry{Loc: root + "/artis/" + url.PathEscape(a.Slug)})
	}
	data, err := xml.Marshal(out)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(xml.Header+string(data)).WithHeader("Content-Type", "application/xml; charset=utf-8").
		WithHeader("X-GumChord-Sitemap-Dates", fmt.Sprintf("valid=%d; missing=%d; stale=%d; invalid=%d; future=%d", dates.valid, dates.missing, dates.stale, dates.invalid, dates.future))
}
func Robots(r *web.Request) *web.Response {
	return web.Text("User-agent: *\nAllow: /\nDisallow: /admin\nSitemap: " + strings.TrimRight(config.From(r).App.URL, "/") + "/sitemap.xml\n")
}
