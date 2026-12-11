"""Locked GumChord release controls. No execution until a separately approved PR.

Tests call pure validators and inject fake GitHub/SSH clients. The CLI refuses
before environment/credentials/network access while PREPARATION_ONLY is true.
"""
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

PREPARATION_ONLY = True
CODE_ID = 1489463633
CI_WORKFLOW_ID = 446513658
SHA = re.compile(r"[a-f0-9]{40}")
IN_FLIGHT = {"queued", "preparing", "offsite-backup", "migrations", "preflight", "switching"}


def require(value, message):
    if not value:
        raise ValueError(message)


def commit_sha(value):
    require(isinstance(value, str) and SHA.fullmatch(value), "Exact lowercase commit required")
    return value


def positive_id(value):
    require(isinstance(value, str) and re.fullmatch(r"[1-9][0-9]{0,19}", value), "Numeric CI run ID required")
    return int(value)


def verify_ci(repository, run, jobs, latest_main, candidate):
    commit_sha(candidate)
    require(latest_main == candidate, "Candidate is no longer latest main")
    require(isinstance(repository, dict), "Repository metadata missing")
    require(type(repository.get("id")) is int and repository["id"] == CODE_ID, "Wrong repository ID")
    require(repository.get("private") is False and repository.get("archived") is False, "Code must be public and active")
    require((repository.get("owner") or {}).get("login") == "ditrois", "Wrong repository owner")
    name = repository.get("name")
    require(name in ("gumchord-code", "gumchord") and repository.get("full_name") == f"ditrois/{name}", "Wrong code identity")
    require(isinstance(run, dict), "CI metadata missing")
    for key in ("repository", "head_repository"):
        metadata = run.get(key) or {}
        require(type(metadata.get("id")) is int and metadata["id"] == CODE_ID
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
        result = subprocess.run(["gh", "api", "--method", "GET", path], capture_output=True, timeout=30, check=False)
        require(result.returncode == 0 and len(result.stdout) <= 10 * 1024 * 1024, "GitHub read failed; release refused")
        return json.loads(result.stdout)


def select_candidate(client, candidate, run_id, context):
    commit_sha(candidate)
    run_id = positive_id(run_id)
    require(context.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
            and context.get("GITHUB_REF") == "refs/heads/main"
            and context.get("GITHUB_REPOSITORY_ID") == str(CODE_ID)
            and context.get("GITHUB_SHA") == candidate, "Untrusted release invocation")
    repo = client.get(f"repositories/{CODE_ID}")
    full_name = repo.get("full_name", "")
    # Validate repository before interpolating its name into any further API path.
    require(repo.get("id") == CODE_ID and repo.get("private") is False and repo.get("archived") is False
            and (repo.get("owner") or {}).get("login") == "ditrois"
            and repo.get("name") in ("gumchord-code", "gumchord")
            and full_name == f"ditrois/{repo.get('name')}", "Wrong release repository")
    require(context.get("GITHUB_REPOSITORY") == full_name
            and context.get("GITHUB_WORKFLOW_REF") == f"{full_name}/.github/workflows/deployment-preparation.yml@refs/heads/main"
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
    if stage in IN_FLIGHT and receipt["ok"] is False:
        return "inflight"
    raise ValueError("Uncertain or failed receipt; no retry or database restore authorized")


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
        arguments = ["/usr/bin/ssh", "-F", "/dev/null", "-i", str(self.key), "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes",
                     "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "ConnectTimeout=15",
                     "-o", "GlobalKnownHostsFile=/dev/null", "-o", "ProxyCommand=none", "-o", "ProxyJump=none",
                     "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "PermitLocalCommand=no",
                     "-o", "UserKnownHostsFile=" + str(self.known_hosts), "gumchord-deploy@" + self.host, command]
        try:
            with Path(package).open("rb") if package is not None else open(os.devnull, "rb") as stream:
                result = subprocess.run(arguments, stdin=stream, capture_output=True,
                                        timeout=120 if action == "deploy" else 30, check=False)
        except (OSError, subprocess.TimeoutExpired):
            raise ValueError("Receiver response uncertain; inspect receipt before any future action") from None
        require(result.returncode == 0 and len(result.stdout) <= 65536, "Receiver refused or response uncertain; no upload retry")
        return json.loads(result.stdout)


@contextmanager
def receiver_credentials(context):
    # Called only by the disabled future deploy CLI, never by CI tests.
    key = context.get("OVH_DEPLOY_SSH_KEY", "")
    hosts = context.get("OVH_DEPLOY_KNOWN_HOSTS", "")
    require(0 < len(key) <= 32768 and 0 < len(hosts) <= 32768, "Scoped SSH credentials/known hosts required")
    with tempfile.TemporaryDirectory(prefix="gumchord-release-ssh-") as directory:
        key_path, host_path = Path(directory) / "key", Path(directory) / "known_hosts"
        for path, data in [(key_path, key), (host_path, hosts)]:
            with path.open("x") as stream:
                stream.write(data.rstrip("\n") + "\n")
            path.chmod(0o600)
        yield Receiver(context.get("OVH_DEPLOY_HOST", ""), key_path, host_path)


def submit_release(candidate, package, receiver, recheck, sleep=time.sleep, monotonic=time.monotonic):
    """At most one upload. Only bounded status reads afterward; no rollback API."""
    commit_sha(candidate)
    package = Path(package)
    require(not package.is_symlink() and package.is_file() and 0 < package.stat().st_size <= 100 * 1024 * 1024, "Invalid release package")
    # The input is created in the same trusted job, not downloaded from PR CI.
    digest = hashlib.sha256(package.read_bytes()).hexdigest()
    recheck()
    first = receipt_state(receiver.request("status", candidate), candidate, allow_unknown=True)
    if first == "recorded":
        return {"commit": candidate, "action": "already_recorded_no_replay", "current_live_release_verified": False}
    require(first == "absent", "Deployment already in flight; no replay authorized")
    recheck()
    submitted = receiver.request("deploy", candidate, package=package, digest=digest)
    require(receipt_state(submitted, candidate) in ("inflight", "recorded"), "Unexpected submission response")
    deadline = monotonic() + 1800
    while monotonic() < deadline:
        state = receipt_state(receiver.request("status", candidate), candidate)
        if state == "recorded":
            return {"commit": candidate, "action": "receiver_completed", "sha256": digest}
        sleep(5)
    raise ValueError("Deployment polling deadline reached; inspect receipt, do not resubmit")


def main(arguments=None, context=None):
    require(not PREPARATION_ONLY, "Deployment preparation is locked; no credentials, API or SSH access attempted")
    arguments = sys.argv[1:] if arguments is None else arguments
    context = os.environ if context is None else context
    require(len(arguments) in (3, 4) and arguments[0] in ("select", "deploy"), "Expected select/deploy COMMIT CI_RUN_ID [PACKAGE]")
    mode, candidate, run_id = arguments[:3]
    client = GitHub()
    recheck = lambda: select_candidate(client, candidate, run_id, context)
    selected = recheck()
    clean_checkout(candidate, ".")
    if mode == "select":
        require(len(arguments) == 3, "Unexpected select argument")
        print(json.dumps(selected, sort_keys=True))
        return
    require(len(arguments) == 4, "Release package required")
    with receiver_credentials(context) as receiver:
        print(json.dumps(submit_release(candidate, arguments[3], receiver, recheck), sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        raise SystemExit("Release refused or uncertain. Preparation remains locked; no automatic retry or database restore.") from None
