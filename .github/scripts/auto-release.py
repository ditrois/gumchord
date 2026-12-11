"""GumChord's main-CI-only release client. Never used by PR CI to contact OVH."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.parse
import urllib.request

spec = importlib.util.spec_from_file_location("release_control", Path(__file__).with_name("release-control.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)

REPO = "ditrois/gumchord-code"
WORKFLOW = ".github/workflows/auto-deploy.yml"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        raise ValueError("OIDC endpoint redirected")


def validate_context(context, candidate, ci, event):
    release.commit_sha(candidate)
    run_id = release.positive_id(ci)
    required = {"GITHUB_REPOSITORY": REPO, "GITHUB_REPOSITORY_ID": str(release.CODE_ID),
                "GITHUB_EVENT_NAME": "workflow_run", "GITHUB_REF": "refs/heads/main",
                "GITHUB_SHA": candidate, "GITHUB_RUN_ATTEMPT": "1", "GITHUB_WORKFLOW_SHA": candidate,
                "GITHUB_WORKFLOW_REF": f"{REPO}/{WORKFLOW}@refs/heads/main"}
    release.require(all(context.get(k) == v for k, v in required.items()), "Untrusted automatic invocation")
    run = event.get("workflow_run", {})
    release.require(run.get("id") == run_id and run.get("head_sha") == candidate and run.get("event") == "push"
                    and run.get("head_branch") == "main" and run.get("status") == "completed"
                    and run.get("conclusion") == "success" and run.get("workflow_id") == release.CI_WORKFLOW_ID
                    and run.get("head_repository", {}).get("id") == release.CODE_ID,
                    "Only matching successful main CI can trigger a deployment")
    attempt = run.get("run_attempt")
    release.require(type(attempt) is int and attempt > 0, "Invalid triggering CI attempt")
    return attempt


def identity(context, mode, candidate, digest, ci):
    parsed = urllib.parse.urlsplit(context["ACTIONS_ID_TOKEN_REQUEST_URL"])
    release.require(parsed.scheme == "https" and parsed.username is None and parsed.password is None
                    and parsed.port is None and not parsed.fragment
                    and (parsed.hostname == "token.actions.githubusercontent.com" or
                         re.fullmatch(r"pipelines[a-z0-9-]*\.actions\.githubusercontent\.com", parsed.hostname or ""))
                    and ".." not in parsed.path and bool(parsed.query), "Untrusted runner OIDC endpoint")
    fields = urllib.parse.parse_qsl(parsed.query, keep_blank_values=True)
    release.require(not any(name == "audience" for name, _ in fields), "Unexpected existing audience")
    audience = f"urn:ditrois:gumchord:auto:v1:{mode}:{candidate}:{digest}:{ci}"
    url = parsed._replace(query=urllib.parse.urlencode([*fields, ("audience", audience)])).geturl()
    req = urllib.request.Request(url, headers={"Authorization": "Bearer " + context["ACTIONS_ID_TOKEN_REQUEST_TOKEN"],
                                               "Accept": "application/json"})
    with urllib.request.build_opener(NoRedirect).open(req, timeout=15) as response:
        data = json.loads(response.read(16385))
    token = data.get("value")
    release.require(isinstance(token, str) and len(token) < 8192 and re.fullmatch(r"[\w.-]+", token, re.ASCII),
                    "Invalid OIDC response")
    return token.encode("ascii") + b"\n"


class AutomaticReceiver(release.Receiver):
    def __init__(self, pinned_receiver, context, ci):
        super().__init__(pinned_receiver.host, pinned_receiver.key, pinned_receiver.known_hosts)
        self.context, self.ci = context, ci

    def protected_request(self, mode, candidate, digest, package=None):
        release.commit_sha(candidate)
        release.positive_id(self.ci)
        release.require(mode in ("check", "deploy") and re.fullmatch(r"[a-f0-9]{64}", digest), "Bad automatic request")
        with tempfile.TemporaryFile(mode="w+b") as frame:
            frame.write(identity(self.context, mode, candidate, digest, self.ci))
            if package is not None:
                with Path(package).open("rb") as stream:
                    shutil.copyfileobj(stream, frame, 1024 * 1024)
            frame.seek(0)
            return self.transport(f"auto-{mode} {candidate} {digest} {self.ci}", frame, 130)

    def request(self, action, candidate, package=None, digest=None):
        if action == "deploy":
            return self.protected_request("deploy", candidate, digest, package)
        return super().request(action, candidate)


def main(arguments, context):
    release.require(len(arguments) in (3, 4), "Expected select/check/deploy COMMIT CI_ID [PACKAGE]")
    mode, candidate, ci = arguments[:3]
    release.require((mode == "select" and len(arguments) == 3) or
                    (mode in ("check", "deploy") and len(arguments) == 4), "Unsupported automatic stage")
    event = json.loads(Path(context["GITHUB_EVENT_PATH"]).read_text())
    attempt = validate_context(context, candidate, ci, event)
    client = release.GitHub()

    def recheck():
        selected = release.select_verified_ci(client, candidate, ci, context, WORKFLOW)
        release.require(selected["ci_attempt"] == attempt, "Triggering CI attempt changed")

    recheck()
    release.clean_checkout(candidate, ".")
    if mode == "select":
        print("Verified all jobs in the exact successful main CI attempt.")
        return
    package = Path(arguments[3])
    release.require(package.is_file() and not package.is_symlink() and 0 < package.stat().st_size <= 100 * 1024**2,
                    "Invalid package")
    with package.open("rb") as stream:
        digest = hashlib.file_digest(stream, "sha256").hexdigest()
    release.verify_package(package, digest)
    print("Verified current main, CI attempt and release package; contacting the pinned receiver.", flush=True)
    with release.receiver_credentials(context) as pinned:
        receiver = AutomaticReceiver(pinned, context, ci)
        if mode == "check":
            result = receiver.protected_request("check", candidate, digest)
            release.require(result == {"commit": candidate, "status": "auto_identity_verified", "uploaded": False},
                            "Server identity probe did not verify")
        else:
            result = release.submit_release(candidate, package, digest, receiver, recheck)
        print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    try:
        main(sys.argv[1:], os.environ)
    except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError):
        raise SystemExit("Automatic GumChord release refused or uncertain; inspect without replay.") from None
