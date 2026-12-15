"""Candidate manual release controls. PR creation is not cutover authorization.

Tests inject fake clients. The CLI refuses before API/credential access unless
owner/main source and explicit cutover, schema and writer confirmations agree.
"""
from contextlib import contextmanager
import base64
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile
import time

CODE_ID = 1489463633
CI_WORKFLOW_ID = 446513658
RECEIVER_GUARD = "gumchord-activation-publication-v1"
SHA = re.compile(r"[a-f0-9]{40}")
IN_FLIGHT = {"queued", "preparing", "offsite-backup", "migrations", "preflight", "switching"}


class RecordedFailure(ValueError):
    """The verified receiver returned an unsuccessful terminal receipt."""


def require(value, message):
    if not value:
        raise ValueError(message)


def commit_sha(value):
    require(isinstance(value, str) and SHA.fullmatch(value), "Exact lowercase commit required")
    return value


def positive_id(value):
    require(isinstance(value, str) and re.fullmatch(r"[1-9][0-9]{0,19}", value), "Numeric CI run ID required")
    return int(value)


def validate_invocation(candidate, context):
    commit_sha(candidate)
    build_only = context.get("BUILD_ONLY")
    require(build_only in ("true", "false"), "Explicit build-only or release mode required")
    confirmations = tuple(context.get(name) for name in (
        "CONFIRM_APPLICATION_CUTOVER", "CONFIRM_SCHEMA_UPGRADE", "CONFIRM_WRITER_COORDINATION"))
    if build_only == "true":
        require(confirmations == ("false", "false", "false"),
                "Build-only requires all deployment confirmations to be false")
    else:
        require(confirmations == ("true", "true", "true"),
                "Explicit cutover, schema and verified writer-coordination confirmations required")
    repository = context.get("GITHUB_REPOSITORY")
    require(context.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
            and context.get("GITHUB_REF") == "refs/heads/main"
            and context.get("GITHUB_REPOSITORY_ID") == str(CODE_ID)
            and context.get("GITHUB_SHA") == candidate
            and context.get("GITHUB_ACTOR_ID") == "73281575"
            and context.get("GITHUB_ACTOR") == "nyomanjyotisa"
            and context.get("GITHUB_TRIGGERING_ACTOR") == "nyomanjyotisa"
            and repository in ("ditrois/gumchord-code", "ditrois/gumchord"), "Untrusted release invocation")
    require(context.get("GITHUB_WORKFLOW_REF") == f"{repository}/.github/workflows/deployment-preparation.yml@refs/heads/main"
            and context.get("GITHUB_WORKFLOW_SHA") == candidate, "Workflow source mismatch")


def child_environment(github=False):
    return {key: value for key, value in os.environ.items()
            if not key.startswith("OVH_DEPLOY_") and key != "GITHUB_TOKEN"
            and not key.startswith("ACTIONS_ID_TOKEN_")
            and (github or key != "GH_TOKEN")}


def verify_ci(repository, run, jobs, latest_main, candidate):
    commit_sha(candidate)
    require(latest_main == candidate, "Candidate is no longer latest main")
    require(isinstance(repository, dict), "Repository metadata missing")
    require(type(repository.get("id")) is int and repository["id"] == CODE_ID, "Wrong repository ID")
    require(repository.get("private") is False and repository.get("archived") is False, "Code must be public and active")
    require(isinstance(repository.get("owner"), dict) and repository["owner"].get("login") == "ditrois", "Wrong repository owner")
    name = repository.get("name")
    require(name in ("gumchord-code", "gumchord") and repository.get("full_name") == f"ditrois/{name}", "Wrong code identity")
    require(isinstance(run, dict), "CI metadata missing")
    for key in ("repository", "head_repository"):
        metadata = run.get(key)
        require(isinstance(metadata, dict) and type(metadata.get("id")) is int and metadata["id"] == CODE_ID
                and metadata.get("private") is False
                and metadata.get("full_name") == repository["full_name"], "Foreign or fork CI source")
    require(run.get("workflow_id") == CI_WORKFLOW_ID and run.get("path") == ".github/workflows/ci.yml", "Wrong CI workflow")
    require(run.get("event") == "push" and run.get("head_branch") == "main", "CI must test a same-repository main push")
    require(run.get("head_sha") == candidate, "CI tested another commit")
    require(run.get("status") == "completed" and run.get("conclusion") == "success", "CI has not completed successfully")
    require(type(run.get("id")) is int and run["id"] > 0
            and type(run.get("run_attempt")) is int and run["run_attempt"] > 0, "Invalid CI attempt identity")
    require(isinstance(jobs, dict) and type(jobs.get("total_count")) is int, "CI jobs missing")
    rows = jobs.get("jobs")
    require(isinstance(rows, list) and len(rows) > 0 and len(rows) == jobs["total_count"], "Incomplete CI job pages")
    require(any(job.get("name") == "Application tests and build" for job in rows), "Required application CI missing")
    require(all(type(job.get("id")) is int and job["id"] > 0 for job in rows)
            and len({job["id"] for job in rows}) == len(rows), "Duplicate or invalid CI job identity")
    for job in rows:
        require(job.get("run_id") == run["id"] and job.get("head_sha") == candidate, "Job run/commit mismatch")
        require(type(job.get("run_attempt")) is int and job["run_attempt"] == run["run_attempt"], "Job attempt mismatch")
        require(job.get("status") == "completed" and job.get("conclusion") == "success", "All CI jobs must succeed")
    return {"commit": candidate, "ci_run_id": run["id"], "ci_attempt": run["run_attempt"]}


class GitHub:
    """Read-only GitHub API using the job's short-lived read-only token."""
    def get(self, path):
        result = subprocess.run(["gh", "api", "--hostname", "github.com", "--method", "GET", path], capture_output=True,
                                env=child_environment(github=True), timeout=30, check=False)
        require(result.returncode == 0 and len(result.stdout) <= 10 * 1024 * 1024, "GitHub read failed; release refused")
        return json.loads(result.stdout)


def select_candidate(client, candidate, run_id, context):
    validate_invocation(candidate, context)
    return select_verified_ci(client, candidate, run_id, context, ".github/workflows/deployment-preparation.yml")


def select_verified_ci(client, candidate, run_id, context, workflow_path):
    run_id = positive_id(run_id)
    repo = client.get(f"repositories/{CODE_ID}")
    require(isinstance(repo, dict), "Repository metadata missing")
    full_name = repo.get("full_name", "")
    # Validate repository before interpolating its name into any further API path.
    require(repo.get("id") == CODE_ID and repo.get("private") is False and repo.get("archived") is False
            and isinstance(repo.get("owner"), dict) and repo["owner"].get("login") == "ditrois"
            and repo.get("name") in ("gumchord-code", "gumchord")
            and full_name == f"ditrois/{repo.get('name')}", "Wrong release repository")
    require(context.get("GITHUB_REPOSITORY") == full_name
            and context.get("GITHUB_WORKFLOW_REF") == f"{full_name}/{workflow_path}@refs/heads/main"
            and context.get("GITHUB_WORKFLOW_SHA") == candidate, "Workflow source mismatch")
    root = f"repos/{full_name}"
    latest = client.get(f"{root}/git/ref/heads/main")["object"]["sha"]
    run = client.get(f"{root}/actions/runs/{run_id}")
    require(run.get("id") == run_id, "CI run ID mismatch")
    attempt = run.get("run_attempt")
    require(type(attempt) is int and attempt > 0, "CI attempt missing")
    rows, count = [], None
    for page in range(1, 101):
        data = client.get(f"{root}/actions/runs/{run_id}/attempts/{attempt}/jobs?per_page=100&page={page}")
        require(type(data.get("total_count")) is int and isinstance(data.get("jobs"), list), "CI job pages invalid")
        if count is None:
            count = data["total_count"]
        require(data["total_count"] == count, "CI job count changed")
        batch = data["jobs"]
        rows.extend(batch)
        if len(rows) >= count:
            break
        require(len(batch) == 100, "CI job page truncated")
    verified = verify_ci(repo, run, {"jobs": rows, "total_count": count}, latest, candidate)
    # Pagination must not hide a newer attempt or a main update during collection.
    final_run = client.get(f"{root}/actions/runs/{run_id}")
    final_main = client.get(f"{root}/git/ref/heads/main")["object"]["sha"]
    require(final_run.get("id") == run_id and final_run.get("run_attempt") == attempt, "CI attempt changed during inspection")
    verify_ci(repo, final_run, {"jobs": rows, "total_count": count}, final_main, candidate)
    return verified


def clean_checkout(candidate, directory):
    def git(*args):
        result = subprocess.run(["git", *args], cwd=directory, capture_output=True, text=True, timeout=30, check=False)
        require(result.returncode == 0, "Checkout inspection failed")
        return result.stdout.strip()
    require(git("rev-parse", "HEAD") == commit_sha(candidate), "Checkout commit mismatch")
    require(not git("status", "--porcelain", "--untracked-files=all"), "Release checkout must be clean")


def receipt_state(receipt, candidate, allow_unknown=False):
    require(isinstance(receipt, dict) and receipt.get("commit") == commit_sha(candidate), "Receipt identity mismatch")
    require(type(receipt.get("ok")) is bool, "Receipt result missing")
    require(not receipt.get("requires_operator") and not receipt.get("cleanup_pending"), "Receipt requires operator review")
    stage = receipt.get("stage")
    if stage == "unknown" and receipt["ok"] is False and allow_unknown:
        return "absent"
    if stage == "active" and receipt["ok"] is True:
        return "recorded"
    if stage == "failed" and receipt["ok"] is False:
        raise RecordedFailure("Receiver recorded a failed deployment; do not replay")
    if stage in IN_FLIGHT and receipt["ok"] is False:
        return "inflight"
    raise ValueError("Uncertain or failed receipt; no retry or database restore authorized")


def coordinated_status(receiver, candidate, allow_unknown=False):
    receipt = receiver.request("status", candidate)
    require(isinstance(receipt, dict) and receipt.get("receiver_guard") == RECEIVER_GUARD,
            "Receiver activation/publication coordination is not verified; no upload authorized")
    return receipt_state(receipt, candidate, allow_unknown)


class Receiver:
    def __init__(self, host, key, known_hosts):
        require(isinstance(host, str) and re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}", host), "Explicit deploy host required")
        self.host, self.key, self.known_hosts = host, Path(key), Path(known_hosts)

    def request(self, action, candidate, package=None, digest=None):
        commit_sha(candidate)
        require(action in ("status", "deploy"), "Only scoped receiver status/deploy commands allowed")
        command = f"{action} {candidate}"
        if action == "deploy":
            require(isinstance(digest, str) and re.fullmatch(r"[a-f0-9]{64}", digest) and package is not None, "Package checksum required")
            command += " " + digest
        with Path(package).open("rb") if package is not None else open(os.devnull, "rb") as stream:
            return self.transport(command, stream, 120 if action == "deploy" else 30)

    def transport(self, command, stream, timeout):
        arguments = ["/usr/bin/ssh", "-F", "/dev/null", "-T", "-i", str(self.key), "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes",
                     "-o", "PreferredAuthentications=publickey", "-o", "IdentityAgent=none",
                     "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "ConnectTimeout=15",
                     "-o", "GlobalKnownHostsFile=/dev/null", "-o", "ProxyCommand=none", "-o", "ProxyJump=none",
                     "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "PermitLocalCommand=no",
                     "-o", "UserKnownHostsFile=" + str(self.known_hosts), "gumchord-deploy@" + self.host, command]
        try:
            result = subprocess.run(arguments, stdin=stream, capture_output=True,
                                    env=child_environment(), timeout=timeout, check=False)
        except (OSError, subprocess.TimeoutExpired):
            raise ValueError("Receiver response uncertain; inspect receipt before any future action") from None
        if result.returncode != 0 or len(result.stdout) > 65536:
            raise ValueError(self.transport_failure(result))
        return json.loads(result.stdout)

    def transport_failure(self, _result):
        return "Receiver refused or response uncertain; no upload retry"


@contextmanager
def receiver_credentials(context):
    # Called only after explicit manual authorization and verified matching CI.
    host = context.get("OVH_DEPLOY_HOST", "")
    key = context.get("OVH_DEPLOY_SSH_KEY", "")
    hosts = context.get("OVH_DEPLOY_KNOWN_HOSTS", "")
    require(isinstance(host, str) and re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}", host), "Explicit deploy host required")
    require(isinstance(key, str) and 0 < len(key.strip()) <= 32768
            and isinstance(hosts, str) and 0 < len(hosts) <= 32768, "Scoped SSH credentials/known hosts required")
    lines = hosts.strip().splitlines()
    require(len(lines) == 1, "One explicit pinned host key required")
    pin = lines[0].split()
    require(len(pin) == 3 and pin[0] == host and pin[1] == "ssh-ed25519"
            and len(base64.b64decode(pin[2], validate=True)) > 0, "Host pin identity mismatch")
    with tempfile.TemporaryDirectory(prefix="gumchord-release-ssh-") as directory:
        key_path, host_path = Path(directory) / "key", Path(directory) / "known_hosts"
        for path, data in [(key_path, key), (host_path, lines[0])]:
            with path.open("x") as stream:
                stream.write(data.rstrip("\n") + "\n")
            path.chmod(0o600)
        yield Receiver(host, key_path, host_path)


def transfer_digest(context):
    """Require the immutable package reference from this exact run and attempt."""
    positive_id(context.get("ARTIFACT_ID"))
    for actual, built in (("GITHUB_RUN_ID", "BUILD_RUN_ID"), ("GITHUB_RUN_ATTEMPT", "BUILD_RUN_ATTEMPT")):
        require(positive_id(context.get(actual)) == positive_id(context.get(built)),
                "Package is not from this workflow run and attempt")
    digest = context.get("PACKAGE_SHA256")
    require(isinstance(digest, str) and re.fullmatch(r"[a-f0-9]{64}", digest), "Reviewed package checksum required")
    return digest


def verify_package(package, expected_digest):
    require(isinstance(expected_digest, str) and re.fullmatch(r"[a-f0-9]{64}", expected_digest),
            "Reviewed package checksum required")
    limit = 100 * 1024 * 1024
    try:
        fd = os.open(package, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except OSError as error:
        raise ValueError("Invalid release package") from error
    with os.fdopen(fd, "rb") as stream:
        info = os.fstat(stream.fileno())
        require(stat.S_ISREG(info.st_mode) and 0 < info.st_size <= limit, "Invalid release package")
        hasher, count = hashlib.sha256(), 0
        while chunk := stream.read(1024 * 1024):
            count += len(chunk)
            require(count <= limit, "Invalid release package size")
            hasher.update(chunk)
        require(count == info.st_size and hmac.compare_digest(hasher.hexdigest(), expected_digest),
                "Package bytes do not match the reviewed checksum")


def submit_release(candidate, package, expected_digest, receiver, recheck, sleep=time.sleep, monotonic=time.monotonic):
    """At most one upload. Only bounded status reads afterward; no rollback API."""
    commit_sha(candidate)
    package = Path(package)
    verify_package(package, expected_digest)
    recheck()
    first = coordinated_status(receiver, candidate, allow_unknown=True)
    if first == "recorded":
        raise ValueError("Candidate already recorded; inspect the live release separately, never replay")
    require(first == "absent", "Deployment already in flight; no replay authorized")
    recheck()
    verify_package(package, expected_digest)
    submitted = receiver.request("deploy", candidate, package=package, digest=expected_digest)
    require(receipt_state(submitted, candidate) in ("inflight", "recorded"), "Unexpected submission response")
    deadline = monotonic() + 1800
    while monotonic() < deadline:
        state = coordinated_status(receiver, candidate)
        if state == "recorded":
            return {"commit": candidate, "action": "receiver_completed", "sha256": expected_digest}
        sleep(5)
    raise ValueError("Deployment polling deadline reached; inspect receipt, do not resubmit")


def main(arguments=None, context=None):
    arguments = sys.argv[1:] if arguments is None else arguments
    context = os.environ if context is None else context
    modes = {"select": 3, "verify-transfer": 3, "verify-package": 4, "deploy": 4}
    require(bool(arguments) and modes.get(arguments[0]) == len(arguments),
            "Expected select/verify-transfer/verify-package/deploy COMMIT CI_RUN_ID [PACKAGE]")
    mode, candidate, run_id = arguments[:3]
    validate_invocation(candidate, context)
    require(mode == "select" or context.get("BUILD_ONLY") == "false",
            "Build-only cannot verify for upload or access the receiver")
    positive_id(run_id)
    digest = transfer_digest(context) if mode != "select" else None
    if mode in ("verify-package", "deploy"):
        verify_package(arguments[3], digest)
    if mode in ("verify-transfer", "verify-package"):
        return  # No GitHub client, credentials or SSH is needed for these checks.
    client = GitHub()
    recheck = lambda: select_candidate(client, candidate, run_id, context)
    selected = recheck()
    clean_checkout(candidate, ".")
    if mode == "select":
        print(json.dumps(selected, sort_keys=True))
        return
    with receiver_credentials(context) as receiver:
        print(json.dumps(submit_release(candidate, arguments[3], digest, receiver, recheck), sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        raise SystemExit("Release refused or uncertain. Inspect authorization and receipts; no automatic retry or database restore.") from None
