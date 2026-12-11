# Manual activation candidate — not cutover authorization

> **Historical record.** The maintained public repository is
> [ditrois/gumchord](https://github.com/ditrois/gumchord). It deploys through
> the official automatic release workflow after protected-main CI. The private
> issue tracker and operations documents are at
> [ditrois/gumchord-private](https://github.com/ditrois/gumchord-private).
> The manual release path is separately approved; this historical plan does not
> authorize one.

This draft proposes an owner-approved manual deployment path. It does not merge
itself, dispatch a workflow, widen the status-only key, install receiver code, run
migrations or activate production. Creating the PR is not execution authorization.
Private PR #91, publication/task schedules, old tokens, email, DNS and repository
names stay unchanged. This is not an auto-deploy proposal.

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

## What this draft would change, and what remains blocked

The default branch's previous false-job / first-step `exit 1` / constant CLI locks
remain unchanged while this PR is unmerged. **This branch** replaces them with
manual owner/main/source guards and three explicit boolean confirmations, each
defaulting to false: application cutover, reviewed schema upgrade, and verified
writer coordination. No push, workflow-run, scheduled or PR deployment trigger is
added. A merge alone would not dispatch a deployment.

The upload job still needs the existing main-only `gumchord-production`
environment's manual owner approval, after the package job has finished.
This PR changes no environment protection, variable,
secret, SSH key or server file. Production credentials are scoped only to the
final receiver step, not the build or ordinary public CI. The CLI rechecks the
owner, triggering actor, source workflow/main SHA and explicit confirmations before
any API/credential access. Tests inject fake clients only.

This candidate refuses an upload unless the receiver's status advertises the
reviewed `gumchord-activation-publication-v1` coordination contract. A future
upload also requires a separate time-limited, server-side approval matching
the exact commit and package SHA-256. Neither the checkboxes nor GitHub
environment approval alone can authorize it.
The private legacy deployment path remains independently locked.

### Receiver and writer prerequisites — blocked for cutover

An activation lock alone does **not** prove that a publication writer cannot
overlap a backup/schema transition. Before cutover, confirm the separately
deployed controls rather than inferring their state from this PR:

- Separately review and test a receiver change that serializes activation with
  the existing publication writer's mutex. Use a consistent lock order and bounded
  wait; hold coordination across fresh backup, migration and release switching.
  Preserve existing lock ownership/permissions; do not create a root-owned
  replacement that prevents the application writer from using its own lock.
- Validate contention, cleanup, failure and maintenance/health behavior with
  synthetic fixtures, then verify the installed helper's exact reviewed hash.
  Keep timer calendars, publication receipts and cursors unchanged. Do not hide
  busy/failed service results to make a check green.
- Only that correctly implemented receiver may add
  `receiver_guard: "gumchord-activation-publication-v1"` to **status responses**,
  including an unknown candidate receipt. Do not simply stamp this field on the
  old receiver. The client checks it before upload and during polling. Existing
  receipt files/journals need no rewriting.
- Under separate operational approval, update only the prepared key's forced
  command to allow exact `status SHA` and `deploy SHA DIGEST`. Keep `restrict`,
  root ownership, and denial of shell, file transfer and rollback. Do not reuse a
  broader legacy key, rotate old tokens or change the existing receiver protocol.

No such receiver/access change is installed by this PR. Do not merge or request
a real deployment until these prerequisites and independent current-state checks
have evidence and explicit approval. Green code CI is not production readiness.

### Build-only package review

Use the workflow's default **build_only** mode with all three deployment
confirmations left false. It still needs the owner, the exact current public
`main` commit and successful main CI. The build publishes a one-day artifact
and displays the inner package checksum, but the upload job is skipped before
the production environment can be requested. Do not approve, arm or run a
deployment to collect this evidence. A build-only package is review evidence;
it cannot be uploaded by rerunning or approving this workflow attempt.

### Proposed owner-approved release protocol

The design follows the existing Seratus release pattern: rebuild verified source
instead of consuming artifacts produced by a triggering or fork PR run.

1. Require the configured owner, `build_only=false` and all three explicit confirmations, then accept
   only a numeric CI run ID in a manual invocation on this public repository's
   exact current `main` commit. Require matching workflow ref/SHA and immutable
   repository ID, owner, current/planned name, public visibility and archive state.
2. Read the exact CI workflow ID/path and its latest attempt's complete job pages.
   Require same-repository `push/main`, exact current commit and every job completed
   successfully. Missing, duplicate, truncated, skipped, neutral, cancelled, failed,
   fork or mismatched-attempt evidence stops the release. Build only the clean,
   exact checkout with the pinned Go toolchain, without production credentials.
3. Build the bounded deterministic receiver package outside the source tree. No
   application startup, lifecycle command, migration, publication or test issue
   is run during packaging. Store exactly one `.tgz` in an immutable Actions
   artifact. The build job has no production environment or SSH credentials.
   Its summary shows the commit, inner package SHA-256, artifact ID/link, run ID
   and attempt. The artifact expires after one day and cannot be overwritten.
4. Review that summary and optionally download the artifact to verify the inner
   `.tgz` (not the outer Actions archive). After separate cutover approval, record
   that exact commit and digest in the receiver's time-limited approval, **then**
   approve the waiting environment job. That job only downloads the immutable
   artifact ID from the same run/attempt, never rebuilds, and refuses missing,
   stale or changed package data before SSH. If review expires or the attempt
   changes, stop and review a new package; do not bless an older artifact or use
   a partial rerun to continue an uncertain upload.
5. Immediately before submission, re-read repository/main/CI and request the
   candidate's receipt through pinned, noninteractive SSH. Any existing in-flight,
   uncertain, failed or operator/cleanup-pending receipt stops. A successful old
   receipt also refuses the run for operator review: it is **not replayed** and
   does not turn a historical receipt into a green claim of the current release.
6. Recheck main/CI and package bytes again, then submit at most once with the
   reviewed package SHA-256. Use the
   existing restricted `status SHA` / `deploy SHA DIGEST` protocol and shared server
   receive/activation locks, not a new server path or per-repository receiver.
   Never bypass host-key checking, open a shell, restart services, invoke rollback,
   replay migration or restore a database from the client.
7. After submission, only bounded status reads are allowed. A lost/invalid response,
   failure, interruption, cleanup flag or polling deadline requires operator review;
   it never retries an upload. No cancel-in-progress during a release.

The release implementation is tested with synthetic API/SSH responses only.
The separate status-only workflow has proved read access, not write capability,
writer coordination, migration/deployment success or rollback safety. The candidate
includes a fifteenth migration and unreleased application changes; this is not
an infrastructure-only cutover. No real deploy/dry-run command is executed here.

For a later authorized cutover: review the receiver/access prerequisites, obtain
separate merge and execution approval, wait for exact postmerge main CI, request
one manual run with its CI ID and explicit confirmations, and follow the package
and environment approval sequence above. The receiver must make and verify a fresh independent backup
before schema work. Observe the receipt without retries; any uncertain/interrupted
or operator-review state stops for investigation, not a ledger reset or blind
database restore. Independently compare the actual live release, migrations,
login/pages, next natural publication tick and backup afterward. No repository
rename, private cleanup, email change or merge of PR #91 is implied.

```sh
python3 -m unittest discover -s .github/scripts -p 'test_release_control.py' -v
node --test .github/scripts/public-ci.test.mjs .github/scripts/repository-identity.test.mjs
```

## Manual, read-only SSH connectivity check

`ssh-status.yml` is separate from the locked deployment implementation. It has no
push, PR, scheduled or workflow-run trigger. Only an owner-requested manual run on
this repository's current `main` is eligible, and the existing
`gumchord-production` environment still requires approval. The status-only SSH key
and its server-side forced command must not be upgraded or replaced by this test.

The helper verifies immutable public repository ID, owner, visibility, workflow
source SHA/ref and latest main before creating temporary private credential files.
It sends exactly one `status <40-character-lowercase-SHA>` command, with pinned
host-key verification, no SSH config/agent/password fallback, forwarding or shell.
GitHub reads use GET only. SSH subprocesses do not inherit GitHub tokens or the
environment's private key. No package build, upload, migration, rollback or service
command is exposed, and failures do not retry the connection automatically.

After separate merge/run authorization:

1. Merge the reviewed test workflow after green CI, then wait for current main CI.
2. Request **Read-only GumChord SSH status** on `main`, supplying a known existing
   receiver receipt's exact commit SHA from trusted operator evidence. No production
   commit, host address or credentials are hardcoded in this public repository.
3. Approve the environment as the configured owner. Do not add a PR branch to the
   environment policy to test unmerged code. The helper refuses a superseded main.
4. A pass proves authenticated access to that existing successful receipt, **not**
   that its commit is currently live. Unknown, failed, mismatched or operator-review
   receipts fail. Only a sanitized summary is logged; raw receipt/SSH diagnostics,
   backup keys, journals and credentials are excluded. Temporary files are removed.

GitHub may create an environment deployment **metadata record** for this read-only
job. That is not an application deployment: inspect the server's actual release,
uploads and receiver receipts when checking for production changes. Ordinary PR CI
only tests synthetic API/SSH fixtures and never accesses this environment or VPS.
This status-only workflow is unchanged by the activation proposal and never unlocks
deployment. The current draft is not permission to merge, dispatch, bypass review,
or change the environment/server. The default branch's locks remain in place
until a separately approved merge; the status-only workflow never attempts a write.

```sh
python3 -m unittest discover -s .github/scripts -p 'test_ssh_status.py' -v
```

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
or external commands. Ordinary PR CI uploads no package; only the separately
authorized release workflow's package job stores its review artifact.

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
