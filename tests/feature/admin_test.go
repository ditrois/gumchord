package feature_test

import (
	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
	"fmt"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"net/url"
	"strings"
	"testing"
)

func adminUser(c *laraveltest.Client) models.User {
	return c.Create(factories.User.State(factories.Admin))
}
func artistID(t *testing.T, c *laraveltest.Client) int64 {
	t.Helper()
	c.Seed("demo")
	id, err := db.SelectOne[int64](c.Context(), "select id from artists order by id limit 1")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

const fullSongStory = `In this original exercise the narrator follows a lantern from the edge of an unfamiliar town all the way back to a familiar doorway. The first verse describes objects in the street without naming the person who left the light burning. The refrain switches from description to a direct address. That change is the reason the last return to the refrain can be sung more quietly, with the emphasis on recognition rather than surprise. The final line leaves the door open without adding a new verse.`
const fullSongSummary = "An original practice song with chord transitions and a returning refrain."

const fullPracticeNotes = `Begin with the opening chord shape and place every finger before strumming. Listen separately to the fretted strings and the open bass. Let the last stroke of the opening bar ring while you look ahead to the first change. Repeat that change slowly enough that both shapes settle before the next pulse.

At the first verse, play the bass note alone and count aloud through the move to the slash chord. Keep the higher notes quiet while you compare the two bass notes. Add the rest of the chord only when the bass sounds at the same point in each repetition. Try one quieter pass and one louder pass without changing the pulse.

For the refrain, link the last verse bar to the first two refrain bars. Stop after three clean changes and check whether the final chord rings without a buzz. If it does not, drop back to a single stroke per bar and check the finger that moves furthest. Record one slow pass, then listen back for the bass landing and the change in dynamics. The count, voicing and tempo here are practice suggestions for the test arrangement.`

func adminSongForm(artist int64) url.Values {
	return url.Values{"language": {"Inggris"}, "title": {"New Studio Song"}, "slug": {"new-studio-song"}, "artist_id": {fmt.Sprint(artist)}, "musical_key": {"C"}, "genre": {"Akustik"}, "difficulty": {"Pemula"}, "chordpro": {"{comment: Intro}\n[C]Original [G/B]verse"}, "rights_note": {"Original test composition."}, "summary": {fullSongSummary}, "background": {fullSongStory}, "credits": {"Original test composition by the fixture author."}, "playing_notes": {fullPracticeNotes}, "status": {"draft"}, "featured": {"0"}, "revision": {"0"}}
}
func storedSong(t *testing.T, c *laraveltest.Client, slug string) struct {
	ID       int64
	Revision int
} {
	t.Helper()
	r, err := db.SelectOne[struct {
		ID       int64
		Revision int
	}](c.Context(), "select id,revision from songs where slug=?", slug)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAdminGuestsCannotReadOrMutateCatalogue(t *testing.T) {
	c := tests.New(t)
	for _, path := range []string{"/admin", "/admin/songs", "/admin/songs/create", "/admin/songs/1/edit", "/admin/artists", "/admin/artists/create", "/admin/artists/1/edit"} {
		c.Get(path).AssertRedirect("/admin/login")
	}
	for _, path := range []string{"/admin/songs", "/admin/songs/1", "/admin/artists", "/admin/artists/1", "/admin/chord-preview"} {
		c.PostJSON(path, map[string]any{}).AssertUnauthorized()
	}
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
}
func TestNonAdminsAreDeniedAcrossAllAdminActions(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	for _, path := range []string{"/admin", "/admin/songs", "/admin/songs/create", "/admin/songs/1/edit", "/admin/artists", "/admin/artists/create", "/admin/artists/1/edit"} {
		c.ActingAs(&u).Get(path).AssertForbidden()
	}
	for _, path := range []string{"/admin/songs", "/admin/songs/1", "/admin/artists", "/admin/artists/1", "/admin/chord-preview"} {
		c.ActingAs(&u).PostJSON(path, map[string]any{}).AssertForbidden()
	}
	if _, err := actions.SaveArtist(auth.WithUser(c.Context(), &u), 0, actions.ArtistChanges{Name: "Denied", Slug: "denied"}); err == nil {
		t.Fatal("direct non-admin write allowed")
	}
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
}
func TestLoginLogoutAndSessionRotation(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	login := c.Get("/admin/login").AssertOK().AssertSee("Email admin").AssertSeeHTML(`name="_token"`)
	before := login.Request.Session().ID()
	token := login.Request.Session().Token()
	response := c.Post("/admin/login", url.Values{"email": {strings.ToUpper(u.Email)}, "password": {"password"}}).AssertRedirect("/admin").AssertAuthenticatedAs(&u)
	if response.Request.Session().ID() == before || response.Request.Session().Token() == token {
		t.Fatal("login did not rotate session and CSRF token")
	}
	c.Get("/admin/songs").AssertOK().AssertSee("Tambah lagu")
	response = c.Post("/admin/logout", nil).AssertRedirect("/admin/login").AssertGuest()
	c.Get("/admin/songs").AssertRedirect("/admin/login")
}
func TestLoginFailureDoesNotAuthenticateOrFlashPasswords(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.From("/admin/login").Post("/admin/login", url.Values{"email": {u.Email}, "password": {"wrong-secret"}}).AssertRedirectBack().AssertInvalid("email").AssertGuest().AssertSessionMissingInput("password").AssertSee("Email atau password tidak cocok.").AssertDontSee("wrong-secret")
	nonadmin := c.Create(factories.User)
	c.NewBrowser().Post("/admin/login", url.Values{"email": {nonadmin.Email}, "password": {"password"}}).AssertInvalid("email").AssertGuest()
	c.NewBrowser().Post("/admin/login", url.Values{"email": {"absent@example.invalid"}, "password": {"password"}}).AssertInvalid("email").AssertGuest()
	c.NewBrowser().Post("/admin/login", url.Values{"email": {"bad-email"}}).AssertInvalid("email", "password")
}

func TestLoopbackGatewayKeepsVisitorLoginLimitsSeparate(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	first := c.NewBrowser().WithIP("127.0.0.1").WithHeader("X-Forwarded-For", "198.51.100.21")
	for range 5 {
		first.Post("/admin/login", url.Values{"email": {u.Email}, "password": {"wrong"}}).AssertInvalid("email")
	}
	first.Post("/admin/login", url.Values{"email": {u.Email}, "password": {"password"}}).AssertStatus(429)
	c.NewBrowser().WithIP("127.0.0.1").WithHeader("X-Forwarded-For", "198.51.100.22").Post("/admin/login", url.Values{"email": {u.Email}, "password": {"password"}}).AssertAuthenticatedAs(&u)
}

func TestUntrustedClientsCannotSpoofTheirLoginLimitAddress(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	client := c.NewBrowser().WithIP("198.51.100.30")
	for i := range 5 {
		client.WithHeader("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i+1)).Post("/admin/login", url.Values{"email": {u.Email}, "password": {"wrong"}}).AssertInvalid("email")
	}
	client.WithHeader("X-Forwarded-For", "203.0.113.200").Post("/admin/login", url.Values{"email": {u.Email}, "password": {"password"}}).AssertStatus(429)
}
func TestLoginAttemptsAreThrottled(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	for range 5 {
		c.PostJSON("/admin/login", map[string]string{"email": u.Email, "password": "wrong"}).AssertStatus(422)
	}
	c.PostJSON("/admin/login", map[string]string{"email": u.Email, "password": "wrong"}).AssertStatus(429)
}
func TestCrossSiteAdminWritesAndLogoutRequireCSRF(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	for _, path := range []string{"/admin/login", "/admin/songs", "/admin/artists", "/admin/chord-preview", "/admin/logout"} {
		c.ActingAs(&u).WithHeader("Sec-Fetch-Site", "cross-site").Post(path, nil).AssertStatus(419)
	}
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
}
func TestAdminPagesRenderAndAreNeverPubliclyCached(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	s := storedSong(t, c, "pulang-pelan-pelan")
	for _, path := range []string{"/admin/songs", "/admin/songs/create", fmt.Sprintf("/admin/songs/%d/edit", s.ID), "/admin/artists", "/admin/artists/create", fmt.Sprintf("/admin/artists/%d/edit", artist)} {
		c.ActingAs(&u).Get(path).AssertOK().AssertHeader("Cache-Control", "no-store, private").AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertHeader("X-Frame-Options", "DENY").AssertDontSee(u.Password)
	}
	c.NewBrowser().Get("/admin/login").AssertOK().AssertHeader("Cache-Control", "no-store, private")
	c.Get("/").AssertOK().AssertHeaderMissing("Set-Cookie")
}
func TestAdminCreatesEditsAndPublishesSong(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	response := c.ActingAs(&u).Post("/admin/songs", form).AssertValid()
	s := storedSong(t, c, "new-studio-song")
	response.AssertRedirect(fmt.Sprintf("/admin/songs/%d/edit", s.ID))
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "status": "draft", "featured": false})
	c.NewBrowser().Get("/chord/new-studio-song").AssertNotFound()
	c.NewBrowser().Get("/sitemap.xml").AssertDontSee("new-studio-song")
	form.Set("revision", fmt.Sprint(s.Revision))
	form.Set("title", "Published Studio Song")
	form.Set("status", "published")
	form["featured"] = []string{"0", "1"}
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), form).AssertRedirect(fmt.Sprintf("/admin/songs/%d/edit", s.ID)).AssertSessionHas("status", "Lagu diterbitkan.")
	c.NewBrowser().Get("/chord/new-studio-song").AssertOK().AssertSee("Published Studio Song")
	c.NewBrowser().Get("/sitemap.xml").AssertSee("new-studio-song")
	c.AssertDatabaseHas("songs", db.Values{"id": s.ID, "featured": true, "status": "published", "revision": 2})
	form.Set("revision", "2")
	form.Set("status", "draft")
	form["featured"] = []string{"0"}
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), form).AssertSessionHas("status", "Draft disimpan.")
	c.NewBrowser().Get("/chord/new-studio-song").AssertNotFound()
	c.NewBrowser().Get("/artis/gumchord-sessions").AssertDontSee("Published Studio Song")
}
func TestAdminSongValidationPreventsInvalidAndDuplicateWrites(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	c.ActingAs(&u).PostJSON("/admin/songs", map[string]any{}).AssertStatus(422).AssertInvalid("title", "slug", "artist_id", "status")
	form.Set("slug", "../bad")
	form.Set("artist_id", "99999")
	form.Set("musical_key", "H")
	form.Set("genre", "Other")
	form.Set("status", "admin")
	form.Set("rights_note", "")
	c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("slug", "artist_id", "musical_key", "genre", "status")
	c.AssertDatabaseCount("songs", 8)
	form = adminSongForm(artist)
	form.Set("slug", "pulang-pelan-pelan")
	c.ActingAs(&u).Post("/admin/songs", form).AssertInvalid("slug")
	c.AssertDatabaseCount("songs", 8)
}
func TestInvalidSaveRetainsLongChordText(t *testing.T) {
	c := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database", "CACHE_STORE": "database"}))
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	body := strings.Repeat("[C]Original verse for testing\n", 240)
	form.Set("chordpro", body)
	form.Set("title", "")
	c.ActingAs(&u).From("/admin/songs/create").Post("/admin/songs", form).AssertInvalid("title").AssertSessionHasInput("chordpro", body).AssertSee(body)
	c.AssertDatabaseCount("songs", 8)
}
func TestLivePreviewIsEscapedAndDoesNotSave(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).PostJSON("/admin/chord-preview", map[string]string{"title": "Draft preview", "chordpro": "{comment: Intro}\n[C]Safe [G/B]lyric\n[Fmaj7]<img src=x onerror=alert(1)>"}).AssertOK().AssertSee("Intro").AssertSeeHTML(`<b class="chord">G/B</b>`).AssertSee("Safe ").AssertDontSeeHTML(`<img src=x onerror=alert(1)>`).AssertSeeHTML(`&lt;img src=x onerror=alert(1)&gt;`)
	c.AssertDatabaseCount("songs", 0)
	c.AssertDatabaseCount("artists", 0)
	c.ActingAs(&u).PostJSON("/admin/chord-preview", map[string]string{"chordpro": strings.Repeat("a", 100001)}).AssertStatus(422)
}
func TestArtistCreationEditingAndSlugCollision(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {"New Artist"}, "slug": {"new-artist"}}).AssertSessionHas("status", "Artis disimpan.")
	artist, err := db.SelectOne[struct {
		ID       int64
		Revision int
	}](c.Context(), "select id,revision from artists where slug='new-artist'")
	if err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {"Duplicate"}, "slug": {"new-artist"}}).AssertInvalid("slug")
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/artists/%d", artist.ID), url.Values{"name": {"Renamed Artist"}, "slug": {"renamed-artist"}, "revision": {fmt.Sprint(artist.Revision)}}).AssertSessionHas("status", "Artis disimpan.")
	c.AssertDatabaseHas("artists", db.Values{"id": artist.ID, "name": "Renamed Artist", "slug": "renamed-artist", "revision": 2})
	c.ActingAs(&u).Post("/admin/artists", url.Values{"name": {""}, "slug": {"INVALID SLUG"}}).AssertInvalid("name", "slug")
	c.AssertDatabaseCount("artists", 1)
}
func TestConcurrentEditsCannotSilentlyOverwriteSongsOrArtists(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	form := adminSongForm(artist)
	form.Set("slug", "pulang-pelan-pelan")
	s := storedSong(t, c, form.Get("slug"))
	form.Set("revision", fmt.Sprint(s.Revision))
	path := fmt.Sprintf("/admin/songs/%d", s.ID)
	c.ActingAs(&u).Post(path, form).AssertSessionHas("status", "Draft disimpan.")
	form.Set("title", "Stale overwrite")
	c.ActingAs(&u).Post(path, form).AssertInvalid("revision")
	c.AssertDatabaseMissing("songs", db.Values{"title": "Stale overwrite"})
	artistPath := fmt.Sprintf("/admin/artists/%d", artist)
	f := url.Values{"name": {"Updated artist"}, "slug": {"updated-artist"}, "revision": {"1"}}
	c.ActingAs(&u).Post(artistPath, f).AssertSessionHas("status", "Artis disimpan.")
	f.Set("name", "Stale artist")
	c.ActingAs(&u).Post(artistPath, f).AssertInvalid("revision")
	c.AssertDatabaseMissing("artists", db.Values{"name": "Stale artist"})
}
func TestCLIImportInvalidatesOpenEditorRevision(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	s := storedSong(t, c, "pulang-pelan-pelan")
	imported := song("pulang-pelan-pelan")
	imported.Artist = "GumChord Sessions"
	imported.ArtistSlug = "gumchord-sessions"
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{imported}); err != nil {
		t.Fatal(err)
	}
	f := adminSongForm(artist)
	f.Set("slug", imported.Slug)
	f.Set("revision", fmt.Sprint(s.Revision))
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/songs/%d", s.ID), f).AssertInvalid("revision")
}
func TestCreateAdminHashesPasswordsAndRejectsUnsafeAccounts(t *testing.T) {
	c := tests.New(t)
	password := "Test admin passphrase 2026"
	u, err := actions.CreateAdmin(c.Context(), "Local Admin", "ADMIN@EXAMPLE.INVALID", password)
	if err != nil {
		t.Fatal(err)
	}
	if u.Password == password || !u.IsAdmin || u.Email != "admin@example.invalid" {
		t.Fatal("admin creation did not normalize, hash or assign admin")
	}
	ok := hash.Check(password, u.Password)
	if !ok {
		t.Fatal("created hash cannot be verified")
	}
	for _, p := range []string{"short", strings.Repeat("界", 25)} {
		if _, err = actions.CreateAdmin(c.Context(), "Other", "other@example.invalid", p); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
	if _, err = actions.CreateAdmin(c.Context(), "Other", "not-email", password); err == nil {
		t.Fatal("invalid email accepted")
	}
	if _, err = actions.CreateAdmin(c.Context(), "Other", u.Email, password); err == nil {
		t.Fatal("duplicate account changed")
	}
	c.AssertDatabaseCount("users", 1)
}
func TestAdminMissingRecordsAndInvalidFilters(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	for _, path := range []string{"/admin/songs/99999/edit", "/admin/artists/99999/edit", "/admin/songs/bad/edit", "/admin/artists/0/edit", "/admin/unknown"} {
		c.ActingAs(&u).Get(path).AssertNotFound()
	}
	for _, path := range []string{"/admin/songs/99999", "/admin/artists/99999"} {
		c.ActingAs(&u).Post(path, nil).AssertNotFound()
	}
	for _, path := range []string{"/admin/songs?page=-1", "/admin/songs?status=wrong", "/admin/artists?page=no"} {
		c.ActingAs(&u).Get(path).AssertStatus(400)
	}
}

func TestAdminBootstrapCommandUsesHiddenPasswordAndRejectsMismatch(t *testing.T) {
	c := tests.New(t)
	c.Command("admin:create command-admin@example.invalid",
		laraveltest.Answer("Nama admin", "Command Admin"),
		laraveltest.Answer("Password (minimal 12 karakter)", "Command test passphrase 2026"),
		laraveltest.Answer("Ulangi password", "Command test passphrase 2026"),
	).AssertSuccessful().AssertErrorOutputContains("Admin dibuat").AssertOutputMissing("Command test passphrase 2026").AssertErrorOutputMissing("Command test passphrase 2026")
	c.AssertDatabaseHas("users", db.Values{"email": "command-admin@example.invalid", "is_admin": true})
	c.Command("admin:create mismatched@example.invalid",
		laraveltest.Answer("Nama admin", "Mismatch"),
		laraveltest.Answer("Password (minimal 12 karakter)", "Command test passphrase 2026"),
		laraveltest.Answer("Ulangi password", "Different passphrase 2026"),
	).AssertFailed().AssertErrorOutputContains("confirmation does not match")
	c.AssertDatabaseCount("users", 1)
}
func TestArtistEditsPropagateToPublicSongAndListings(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	c.ActingAs(&u).Post(fmt.Sprintf("/admin/artists/%d", artist), url.Values{"name": {"Renamed Studio"}, "slug": {"renamed-studio"}, "revision": {"1"}}).AssertValid()
	c.NewBrowser().Get("/chord/pulang-pelan-pelan").AssertOK().AssertSee("Renamed Studio").AssertSeeHTML(`href="/artis/renamed-studio"`)
	c.NewBrowser().Get("/artis/renamed-studio").AssertOK().AssertSee("Pulang Pelan-Pelan")
	c.NewBrowser().Get("/artis/gumchord-sessions").AssertNotFound()
}
func TestLoginCannotGrantAdminRoleAndDemotionRevokesAccess(t *testing.T) {
	c := tests.New(t)
	u := c.Create(factories.User)
	c.PostJSON("/admin/login", map[string]any{"email": u.Email, "password": "password", "is_admin": true}).AssertStatus(422).AssertGuest()
	admin := adminUser(c)
	c.Post("/admin/login", url.Values{"email": {admin.Email}, "password": {"password"}}).AssertAuthenticatedAs(&admin)
	if _, err := db.Exec(c.Context(), "update users set is_admin=0 where id=?", admin.ID); err != nil {
		t.Fatal(err)
	}
	c.Get("/admin/songs").AssertForbidden()
	c.PostJSON("/admin/chord-preview", map[string]string{"chordpro": "[C]Denied"}).AssertForbidden()
}
func TestAdminIndexesFilterAndPaginateDrafts(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	batch := []actions.SongInput{}
	for i := range 26 {
		s := song("admin-track-" + string(rune('a'+i)))
		s.Title = "Admin Track " + string(rune('A'+i))
		if i%2 == 0 {
			s.Status = "draft"
		}
		batch = append(batch, s)
	}
	if err := actions.ImportSongs(c.Context(), batch); err != nil {
		t.Fatal(err)
	}
	c.ActingAs(&u).Get("/admin/songs").AssertOK().AssertSee("Admin Track Z").AssertDontSee("Admin Track A").AssertSee("Berikutnya")
	c.ActingAs(&u).Get("/admin/songs?page=2").AssertOK().AssertSee("Admin Track A").AssertDontSee("Admin Track Z")
	c.ActingAs(&u).Get("/admin/songs?status=draft&q=Track+A").AssertOK().AssertSee("Admin Track A").AssertDontSee("Admin Track Z")
	c.ActingAs(&u).Get("/admin/artists?q=studio").AssertOK().AssertSee("Studio Latihan")
}
func TestPreviewAndEditorEscapeClosingTextareaAndHTML(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artist := artistID(t, c)
	f := adminSongForm(artist)
	f.Set("title", `<script>bad()</script>`)
	f.Set("chordpro", `[C]</textarea><script>bad()</script>`)
	c.ActingAs(&u).Post("/admin/songs", f).AssertValid().AssertDontSeeHTML(`</textarea><script>bad()</script>`).AssertSeeHTML(`&lt;/textarea&gt;&lt;script&gt;bad()&lt;/script&gt;`)
	c.ActingAs(&u).PostJSON("/admin/chord-preview", map[string]string{"title": f.Get("title"), "chordpro": f.Get("chordpro")}).AssertOK().AssertDontSeeHTML(`<script>bad()</script>`).AssertSeeHTML(`&lt;script&gt;bad()&lt;/script&gt;`)
}

func TestPublishedEditorDefaultsToSavingWithoutUnpublishing(t *testing.T) {
	c := tests.New(t)
	u := adminUser(c)
	artistID(t, c)
	s := storedSong(t, c, "pulang-pelan-pelan")
	response := c.ActingAs(&u).Get(fmt.Sprintf("/admin/songs/%d/edit", s.ID)).AssertOK()
	body := string(response.Body)
	publish := strings.Index(body, `name="status" value="published"`)
	draft := strings.Index(body, `name="status" value="draft"`)
	if publish < 0 || draft < 0 || publish > draft {
		t.Fatal("implicit form submission could unpublish the song")
	}
}
func TestHomepagePrioritizesPublishedEditorialChoices(t *testing.T) {
	c := tests.New(t)
	a := song("featured-choice")
	a.Title = "Featured Choice"
	a.Featured = true
	b := song("newer-choice")
	b.Title = "Newer Choice"
	hidden := song("hidden-choice")
	hidden.Title = "Hidden Choice"
	hidden.Status = "draft"
	hidden.Featured = true
	if err := actions.ImportSongs(c.Context(), []actions.SongInput{a, b, hidden}); err != nil {
		t.Fatal(err)
	}
	c.Get("/").AssertOK().AssertSee("Featured Choice").AssertDontSee("Newer Choice").AssertDontSee("Hidden Choice")
}
