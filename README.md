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

## Deployment boundary

This public repository is not connected to production. The private repository's
existing protected tests and deployment remain unchanged; PR #91 is not part of
this publication. Public merges do not deploy, mirror code, synchronize issues,
or activate schedules. A future production-source switch requires separate
authorization. Operations scripts, worker configuration, SSH host information,
private manifests and original operational history are deliberately excluded.

Use the private tracker for operational/user reports. Keep credentials, private
catalogue exports, third-party lyrics and personal data out of public PRs.
See docs/mobile-api.md for the read-only catalogue API.

Offline cutover preparation and an intentionally non-executable deployment
template are documented in [the preparation checklist](docs/repository-cutover-preparation.md).
This does not enable deployment, move credentials, authorize a schema upgrade or
change the private deployment source. All existing application tests remain.
