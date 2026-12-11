# Repository cutover preparation — not deployment authorization

This preparation adds local release packaging and repository identity checks.
It does not connect this repository to a server, move credentials, run migrations,
rename repositories or enable production workflows. Private PR #91, publication
and task schedules, email, DNS and the live application remain untouched.

## Intended two-repository layout

| Identity | Current name | Intended name | Responsibility |
| --- | --- | --- | --- |
| Public code, ID `1489463633` | `ditrois/gumchord-code` | `ditrois/gumchord` | Application, public PRs and tests; future separately approved deployment |
| Private tracker, ID `1485844407` | `ditrois/gumchord` | `ditrois/gumchord-private` | Existing issues, internal documents and preserved archives |

Keep both histories separate. Never copy private history, user data, third-party
lyrics, credentials or operational configuration into the public repository.
Link final READMEs in both directions, not through a submodule. Rename the existing
repositories rather than copying or recreating issues.

`.github/scripts/repository-identity.mjs` is a **pure metadata validator**, not an
API client. It accepts current/planned names only when immutable ID, owner,
visibility and archive state agree. The shared `gumchord` name alone never
authorizes an issue operation. This helper is not wired into production: matching
enforcement in the actual Go client and independent monitor is still required
before rename.

The candidate Go task client now verifies the private tracker metadata before
each API operation and addresses the tracker by immutable repository ID. It
requires the exact ID, owner, allowed current/planned name, full name, explicit
private visibility and non-archived state. Missing/changed metadata or redirects
stop the operation without falling back to a name. Existing markers, previous-open
and uncertain-POST guards are preserved. This is candidate code only, not a
production update; the independent monitor needs matching protection separately.

## What remains locked

`deployment-preparation.yml` has only a manual trigger and a literal false job
condition. It has no secrets, environment, checkout, server address, network
command, upload, privileged reusable workflow or operational permission. Even
removing its false condition would only run `exit 1`, not deploy anything.
Public CI stays on hosted runners with read-only permissions.

**Do not toggle the template to enable deployment.** A later authorized PR must
implement and test complete trusted-main/CI provenance and receiver safeguards.
This preparation adds no auto-deploy, mirror, scheduled task, issue writer or
production probe. The private deployment path remains unchanged.

## Offline package contract

After an explicitly authorized local build, package into a new disposable output
directory, never an existing user artifact:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$PACKAGE_DIR/gumchord" .
python3 .github/scripts/build-release.py \
  --binary "$PACKAGE_DIR/gumchord" --public public \
  --migrations database/migrations/migrations.go \
  --commit "$TESTED_COMMIT" --output "$PACKAGE_DIR/release.tgz"
```

The caller supplies an existing disposable `PACKAGE_DIR` and exact tested commit.
This does **not** prove Git provenance or authorize uploading. The future trusted
release workflow must establish clean source, exact current main and matching
successful CI before invoking it. Do not package a dirty shared checkout.

The archive contains only `gumchord` (Linux amd64 ELF), `release.json` and
allowlisted regular public assets. Its manifest carries the commit, binary hash
and complete migration names. Fixed tar metadata/order and gzip timestamp make
repeated packaging deterministic within the same toolchain. Linked/hidden assets,
databases, environment files, unsupported files, duplicate/invalid migrations,
wrong binaries and receiver-limit violations are refused. Existing outputs and
symlinks are never replaced. The packager uses no credentials, database, network
or external commands, and CI uploads no package.

The receiver limits are separate: **150 MiB of uncompressed member payloads**,
at most **500 members**, and **100 MiB for the compressed upload**. The packager
checks both byte limits independently before publishing the local output. A
package passing the archive inspector alone does not prove upload acceptance.

## Gates before any future cutover

### Local synthetic rehearsal

`go test -race ./database/migrations -run TestCutover -count=10` exercises the
registered migrator against new temporary SQLite files, without booting the
application, loading environment files, calling integrations or using live data:

- Build the reviewed 14-migration baseline and seed original catalogue/admin,
  draft and publication-history fixtures.
- Create a consistent pre-upgrade SQLite backup, apply the fifteenth migration,
  then prove repeated migration calls apply nothing further.
- Open the backup independently, verify the old schema/content, and upgrade that
  restored copy successfully. No production database is restored or overwritten.
- Inject a failure after schema changes and verify transactional rollback removes
  the new schema and receipt before a successful retry.
- Run two migrators on separate connections to the same temporary database and
  require exactly one application, one receipt and unchanged existing content.
- Check SQLite integrity, foreign keys, original fixture fingerprints, empty task
  tables and default-denied chord-submission permissions.

These tests cover synthetic schema behavior only. They do not verify a real
offsite backup, production data compatibility, receiver/deployment locking,
staff login, operational timing or an application rollback after new writes.
The production-copy and deployment gates below remain unverified and locked.

### Remaining operational gates

- [ ] Compare the actual live application with the reviewed public candidate;
  different clean-export commit hashes do not establish code equivalence.
- [ ] Resolve schema compatibility: the inspected live baseline has **14**
  migrations and the candidate **15**, adding
  `2026_12_08_090000_create_chord_workflow`. Test upgrade and restore on an
  authorized disposable copy. Apply no migration during this preparation.
- [ ] Verify login, catalogue/chord pages, editor permissions, revisions, drafts,
  queues and existing publication behavior without outside writes. Keep the new
  chord-task timer, observed inactive, inactive unless separately authorized.
- [ ] Review private PR #91 independently. Preserve its branch/history; never
  merge, close or port it automatically as cleanup.
- [ ] Update the actual task-issue client and health-alert monitor to verify the
  private repository identity before writes. Hardcoded old names become unsafe
  when reused by the public repository. Preserve issue IDs, markers, receipts,
  cursors, ownership and previous-open guards; ambiguous writes stay blocked.
- [ ] Inventory central intake, assignment and estimate policies and other
  consumers. Never expose private reports to public issues or reset progress.
- [ ] Audit newly proposed deployment code and dependencies; keep private
  configuration/docs private. Retain every test/security gate. A module
  vulnerability scan is not a source-reachability scan.
- [ ] Obtain separate approval for the production-source switch, schema upgrade
  and any narrowly scoped credential installation. Do not rotate, broaden or copy
  credentials during preparation. Keep domain, email and operational schedules.
- [ ] Require trusted same-repository main CI, exact latest commit and validated
  package digest. Privileged steps must not consume fork code/artifacts merely
  because `workflow_run` completed.
- [ ] Use a server-side lock shared by both repository paths: separate GitHub
  concurrency groups cannot prevent cross-repository deployment overlap. Inspect
  receipts before retrying; never blindly replay migrations or restore a database.
- [ ] Verify a fresh independent backup, wait for active work, disable the old
  deployment source, then enable only the new one under approved cutover. Preserve
  tested rollback releases. Never enable both writers.
- [ ] After public deployment works, clean the private default branch to
  issue/docs and disable Actions. Preserve tags, branches and archives; retire the
  old preview workflow rather than restoring issue automation.
- [ ] With identity-aware clients already deployed, rename private first and
  public second. Verify CI, deployment, staff access, task/alert targets, backups,
  existing issue metadata and absence of duplicate deployments/issues. Update
  reciprocal READMEs. Do not create production test issues or force publications.

Unchecked gates are intentional: this preparation is **not cutover-ready** and
does not authorize any action in this checklist.
