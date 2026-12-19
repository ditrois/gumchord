# GumChord mobile API v1

Base URL: `https://gumchord.com/api/v1`. Public, read-only, HTTPS, no login, API key or cookies. Native apps use JSON; browser previews can use credential-free CORS. Only GET/HEAD are supported (OPTIONS for CORS). Requests to create/edit/publish content are not supported. Studio authentication remains separate.

## Endpoints

- `GET /songs`: `q` (title, artist or aliases, maximum 120 characters), `genre` (`Pop`, `Akustik`, `Folk`), `artist` (slug), `page` (1–10000). Most recently added first, with a unique ID tie-breaker. Search `%`, `_` and backslash are literal characters. Unknown/repeated query parameters return 400.
- `GET /songs/{slug}`: published song detail, public editorial fields and parsed chord sheet. No raw ChordPro, internal source notes, revision, draft status or private reports are exposed. Each line has `label`, `instrumental`, `segments: [{chord, text}]`; arrays are always arrays, including empty ones. Chords use original spelling and are transposed by the app. Render strings as text, never as HTML.
- `GET /artists`: optional `q` (name or aliases, maximum 120 characters) and `page`. Alphabetical name order with ID tie-breaker. Only artists with published songs appear. `genre`/`artist` filters are not supported here.
- `GET /artists/{slug}`: public profile and count of published songs. Use `/songs?artist={slug}` for paginated songs. Internal source notes and search aliases are excluded from the response.

List responses: `{ "data": [...], "meta": { "page": 1, "per_page": 24, "total": 20, "last_page": 1, "has_more": false } }`. Song summaries include `id`, `slug`, `title`, `musical_key`, `genre`, `difficulty`, `featured`, `artist: {name, slug}`, and canonical website `url`. Artist summaries include `id`, `name`, `slug`, `song_count`. Detail responses use `{ "data": {...} }`.

Published rows are checked on every request. Missing/unpublished songs and artists without published songs return JSON 404; invalid filters return JSON 400; method mismatches return 405. All routes, including errors, use `Cache-Control: no-store` and `X-Robots-Tag: noindex, nofollow`. They create no session cookies. Native requests need no CORS header; browser requests receive public read-only CORS without credentials.

The API uses separate per-client-IP limits of 24 requests per minute for browsing (lists without `q` and artist detail), 36 for list searches with a nonblank `q`, and 60 for song detail. Each allowance refills independently. Responses include the applicable `X-RateLimit-*` headers. Limited requests return 429 with `Retry-After`; clients should wait and offer a retry, never loop automatically. The public HTML catalog, sitemap and robots file are outside these limits.

The application log emits a `catalogue API traffic` summary for each active category when the next minute of API traffic begins. It counts requests, throttled requests, responses within three requests of the limit, other client errors, and server errors. The summaries contain only the UTC minute, category and counts.

List membership can change between requests if editors publish/unpublish songs. The app deduplicates pagination by slug; refresh starts at page 1. There is no immutable snapshot or account synchronization. Saved songs are local copies on the device and can be older than the site; the app labels offline copies. A definitive online 404 must not fall back to saved content.

## Validation

`go test ./tests/feature -run TestMobile` covers response contracts, public/draft isolation, unpublishing, pagination, literal search, invalid filters, write rejection and credential-free CORS. The separate `ditrois/gumchord-mobile` application validates responses at runtime and has a read-only live API smoke check.
