# GumChord — public application code

Go 1.27, Laravel Go v0.2.0, SQLite, server-rendered HTML and dependency-free
browser JavaScript for song discovery, chord reading and editorial workflows.

This repository contains an independent reviewed application snapshot. Original
history, issues, internal operations documents and infrastructure configuration
remain in the private repository. No production database, credentials or user
reports are included. Existing copyright and third-party asset rights remain;
see LICENSE.md. Visibility alone does not grant additional content rights.

## Local development

Use Go 1.27.5+, Node 24 and Chrome/Chromium. No npm install or frontend build is
required. Use only a disposable local SQLite database and synthetic data:

```sh
cp .env.example .env
go run . key:generate
go run . migrate
go run . db:seed demo
go run . serve
```

Open http://127.0.0.1:8510. Create your own administrator explicitly with
`go run . admin:create your-email@example.com`; no default account is shipped.
Leave integration credentials empty. Do not run import, issue synchronization
or publication commands against real services without separate authorization.

## Studio and reader

Studio navigation separates the account controls from the scrollable page menu.
The publication dashboard checks 24 Ready songs per page; pagination keeps every
candidate reachable. New Ready stock can fill the saved daily target while the
existing publication runner is enabled, without moving existing slots. An admin
can retry a skipped or expired slot after reviewing its current revision; the
original attempt remains in history. The scheduler aims for a 50/50 source mix and
fills unused slots from the other source when one runs out. Ready checks, daily
limits, and the ten-minute gap still apply. No new timer is installed by these changes.

Google comment sign-in cannot replace an active Studio session. Use a separate
browser profile to comment while keeping Studio open; visitor accounts can still
open the Studio login form. Expired sessions require normal sign-in again.
The reader keeps transpose, autoscroll and speed controls visible while scrolling;
text size and print are available from the settings button.

The sitemap emits `lastmod` only for recorded content changes that still match
the published song. Unknown historical dates remain omitted. Its
`X-GumChord-Sitemap-Dates` response header counts published songs with valid,
missing, stale, invalid or future dates, so an empty result can be diagnosed
without database access. Draft/Ready records and stored fingerprints are excluded.

## Spotify Indonesia lifetime totals

Fetch and store one current Kworb lifetime-totals snapshot with one source
request:

```sh
go run . spotify:chart-totals:sync
```

The importer validates the page title, table shape, numeric values, Spotify IDs,
source URLs and duplicate tracks before writing the snapshot transactionally.
This snapshot does not edit songs, chord references, Ready status, or publication
schedules, and it does not install a recurring job. If a saved, validated CSV is
being imported instead, keep it outside the repository and use the UTC capture
time; importing the same file with the same time is safe to repeat.

After a snapshot is available, list missing-chord Drafts matched by exact
normalized title and artist, ranked by charted Spotify streams. Ambiguous
multiple-track matches are surfaced with their match count and are not written
to any song. The existing YouTube-view survey and song ordering are unchanged.

```sh
go run . chord-references:spotify-survey --limit=50
```

```sh
go run . spotify:chart-totals:import /path/to/private-kworb-chart-totals.csv 2026-12-18T03:07:20.070183Z
```

The table is indexed for ranking a captured snapshot by total charted streams
and for reading an individual track's snapshot history. Apply the migrations to
the intended SQLite database before importing.

## Tests

```sh
go mod verify
go test -race ./...
go vet ./...
go build -o /tmp/gumchord-browser-fixture .
npm test
node --test .github/scripts/public-ci.test.mjs .github/scripts/repository-identity.test.mjs
python3 -m unittest discover -s .github/scripts -p 'test_build_release.py' -v
python3 -m unittest discover -s .github/scripts -p 'test_seo_checks.py' -v
CGO_ENABLED=0 go build -trimpath -o /tmp/gumchord .
```

Browser tests launch isolated temporary Chrome profiles and synthetic audio;
they do not use your signed-in profile or ambient microphone. Application tests
use disposable SQLite fixtures and mocked integrations. The retired daily issue
creator is retained as preview-only code for its existing regression tests; no
workflow runs it, no issue-writing token is provided, and no scheduled CI exists.

CI runs on standard GitHub-hosted Ubuntu with read-only permissions and no
production secrets. It includes race tests, vet, formatting, all JavaScript and
headless browser tests, offline SEO checks, module integrity, dependency audits
and the CGO-free build. Go vulnerability checks currently cover module versions,
not source-level reachability (the current analyzer cannot load Go 1.27 generic
methods). No unsupported source-analysis success is claimed.

## Reviewed reference batches

Studio → Review chord → Survei referensi chord → Impor batch handles up to
ten exact IDs with saved, allowed direct reference URLs. Confirm chart and
recording completeness and enter the source permission note before preview.
Preview does not change any songs. Save is bound to the admin's session and
the preview's IDs, revisions, source URLs, and chart hashes for 15 minutes.
Any drift, ineligible row, or duplicate blocks the whole save. A successful
batch creates only private raw-chord receipts for review, not Ready songs.

If the server cannot reach a source but the operator can access it normally,
the same form also accepts a private UTF-8 JSON array with `song_id`,
`source_url`, `source_title`, and unmodified `chart` for each selected ID in
that order. Check source permission, robots, recording identity and complete
chart before making this file; never use it to override a source refusal.
Preview still validates exact saved URLs, current Drafts, and duplicates.
Reattach exactly the same file to save. Its SHA-256 binds the preview and is
recorded on each private receipt; the server does not keep a separate upload.

Studio → Review chord → Survei referensi chord shows the same private,
read-only queue counts; opening it does not fetch or import anything.

`go run . chord-references:survey --bucket=text_candidate --limit=60` lists
candidate links, identities, and revisions in view order, without chart text.
The `no_reference` bucket prioritizes songs that still need research. A
`text_candidate` is a link worth checking, not a validated reference.

For sources already recorded in private song research notes, prepare a private
JSON array outside this checkout. Each entry has `song_id`, `revision`,
`source_url` (the exact saved link), `source_title` (the actual page title),
`version_evidence` (why the arrangement matches), `complete` (true only after
checking the whole chart) and `chart` (the unchanged chart text, with no source
header). Leave unverified recordings, missing lyrics and excerpts out. A model
can help triage metadata, but the manifest is an operator's review, not evidence
that permission or musical accuracy was established automatically.

```sh
go run . chord-references:stage /path/to/private-reviewed-charts.json
```

The default is a read-only check with song IDs, dispositions and the manifest
digest, never lyrics. For a separately authorized write, use the same file
with `--apply --sha256=<preview-digest> --permission-note='<approved scope>'`.
A held row blocks the entire batch. The command rechecks stored links, song
revisions, prior submissions and duplicate lyrics before saving, and returns
raw receipt IDs. It never fetches URLs, changes the stored reference field,
marks songs reviewed or Ready, or publishes. An unchanged rerun reports its
existing receipts. Use Studio to review the private drafts after staging.

## Deployment boundary

Production mutations require `GUMCHORD_WRITER_LOCK_PATH` pointing to the existing
application-owned publication mutex. HTTP writes return 503 with `Retry-After`
while deployment owns it; public read routes stay available. Chart refreshes,
publication commands and manual catalogue saves use the same lock and respect a
leftover deployment hold. `writer:check` verifies coordination without changing
catalogue data. The reviewed `ops/ovh/writer.py` hands its open, locked descriptor
to one-shot commands; `writer_contract.py` checks both loaded writer units and
their pinned helper before the receiver accepts a release. Installing these
server controls is a separate reviewed operational step; CI never installs them.

This is the sole production code source. The automatic release workflow checks
the complete successful CI run for the current protected main commit. OVH
verifies the public repository ID, signed workflow identity, and package hash.
The separate manual release path still requires approval.

The OVH gateway sends GumChord traffic to the primary loopback backend on
port 18089. Deployment and rollback reserve port 18132 for GumChord's warm
backend. Keep that port free for preflight. If the receiver records a failure,
inspect the server journal, current process and cleanup state before starting a
new release. Keep the original receipt for audit.

Use the [private tracker and internal docs](https://github.com/ditrois/gumchord-private)
for operational and user reports. Keep credentials, private catalogue exports,
third-party lyrics, and personal data out of public PRs.

See [the mobile API](docs/mobile-api.md) for the read-only catalogue API.
[The preparation checklist](docs/repository-cutover-preparation.md) documents
the original manual cutover; it is not the live deployment runbook.
