# GumChord public code

Go 1.27+, Laravel Go v0.2.0, SQLite and server-rendered HTML.
Read .agents/skills/writing-laravel-go-apps/SKILL.md before framework changes.
Keep public catalogue routes session-free, drafts/private reports excluded,
ChordPro escaped, SQL parameterized, and authentication/revision checks intact.
Use synthetic or authorized original fixtures. Never commit credentials,
databases, private reports, exports or third-party lyrics without permission.
Run go test -race ./..., go vet ./..., npm test, offline SEO checker tests and
the CGO-free build. Keep existing privacy, canonical and sitemap regressions.
Do not create additional checkouts or worktrees; preserve local changes.
Public CI must remain hosted, read-only and secret-free. This branch proposes a
manual activation candidate; it is not permission to merge, dispatch or modify
production. Candidate code must enforce owner-only main/source identity, explicit
cutover/schema/writer confirmations, matching successful current-main CI, and a
receiver coordination contract before upload. Defaults must deny execution.
The default build-only mode keeps all deployment confirmations false and
never queues the upload job. Build and checksum review happen without production
credentials; the approved
upload job must verify one immutable package from the same run and attempt,
never rebuild it, and require the separate receiver approval for its digest.
Preparation tests inject fake clients only and must not use production credentials.
The deployed/default-branch locks and status-only server key must stay untouched
until separately authorized operational work. Never bypass a missing receiver
contract by merely adding its label or weakening tests; verify actual writer locks.
The separately approved `ssh-status.yml` is a manual, main-only exception for
one status read using the existing status-only environment key and owner approval.
Normal CI must still use fake API/SSH clients without secrets or connections.
Do not dispatch the manual test without explicit run approval, widen its branch
policy, or use it to invoke deployment, rollback, upload, shell or service commands.
Do not enable deployment, add operational schedules, production probes or issue
writers. Real deployment/source cutover requires separate approval and reviewed
provenance/receiver safeguards. Private operations and production remain outside
this preparation. Preserve existing copyright notices and private PR #91.
