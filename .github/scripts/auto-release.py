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

CODE_NAMES = frozenset(("ditrois/gumchord-code", "ditrois/gumchord"))
WORKFLOW = ".github/workflows/auto-deploy.yml"


class AutomaticReleaseError(ValueError):
    """A diagnostic written using only static, non-secret text."""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        raise AutomaticReleaseError("runner identity endpoint attempted a redirect")


def validate_context(context, candidate, ci, event):
    release.commit_sha(candidate)
    run_id = release.positive_id(ci)
    repository = context.get("GITHUB_REPOSITORY")
    release.require(repository in CODE_NAMES, "Untrusted automatic repository")
    required = {"GITHUB_REPOSITORY_ID": str(release.CODE_ID),
                "GITHUB_EVENT_NAME": "workflow_run", "GITHUB_REF": "refs/heads/main",
                "GITHUB_SHA": candidate, "GITHUB_RUN_ATTEMPT": "1", "GITHUB_WORKFLOW_SHA": candidate,
                "GITHUB_WORKFLOW_REF": f"{repository}/{WORKFLOW}@refs/heads/main"}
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


def token_request_url(endpoint, audience):
    try:
        parsed = urllib.parse.urlsplit(endpoint)
        approved = (parsed.scheme == "https" and parsed.username is None and parsed.password is None
                    and parsed.port in (None, 443) and not parsed.fragment
                    and re.fullmatch(r"[a-z0-9][a-z0-9.-]*\.actions\.githubusercontent\.com", parsed.hostname or ""))
    except ValueError:
        approved = False
    if not approved:
        raise AutomaticReleaseError("runner identity endpoint is not an approved GitHub Actions host")
    fields = urllib.parse.parse_qsl(parsed.query, keep_blank_values=True)
    if any(name == "audience" for name, _ in fields):
        raise AutomaticReleaseError("runner identity endpoint already specifies an audience")
    return parsed._replace(query=urllib.parse.urlencode([*fields, ("audience", audience)])).geturl()


def identity(context, mode, candidate, digest, ci):
    endpoint = context.get("ACTIONS_ID_TOKEN_REQUEST_URL")
    secret = context.get("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
    if not endpoint or not secret:
        raise AutomaticReleaseError("GitHub runner did not provide OIDC credentials")
    audience = f"urn:ditrois:gumchord:auto:v1:{mode}:{candidate}:{digest}:{ci}"
    url = token_request_url(endpoint, audience)
    req = urllib.request.Request(url, headers={"Authorization": "Bearer " + secret,
                                               "Accept": "application/json"})
    try:
        with urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect).open(req, timeout=15) as response:
            body = response.read(16385)
        data = json.loads(body)
    except AutomaticReleaseError:
        raise
    except (OSError, ValueError):
        raise AutomaticReleaseError("GitHub runner identity request could not be completed") from None
    if len(body) > 16384 or not isinstance(data, dict):
        raise AutomaticReleaseError("GitHub runner returned an invalid OIDC response")
    token = data.get("value")
    if not isinstance(token, str) or len(token) >= 8192 or not re.fullmatch(r"(?:[A-Za-z0-9_-]+\.){2}[A-Za-z0-9_-]+", token):
        raise AutomaticReleaseError("GitHub runner returned an invalid identity token")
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

    def transport_failure(self, result):
        reasons = (
            "unexpected network redirect", "invalid response size", "invalid JSON response", "invalid encoding",
            "invalid JWT header", "unknown signing key", "invalid signing key", "invalid signature",
            "invalid JWT claims", "untrusted workflow identity", "untrusted workflow subject", "invalid release run",
            "expired or invalid workflow identity", "wrong or unsuccessful CI", "invalid CI attempt", "incomplete CI jobs",
            "CI jobs did not all pass", "CI attempt changed", "main changed", "identity frame timeout",
            "missing identity frame", "oversized identity frame", "command not allowed", "automatic deployment disabled",
            "verification unavailable",
        )
        line = result.stderr.strip()
        for reason in reasons:
            if line == ("GumChord automatic release denied: " + reason).encode("ascii"):
                raise AutomaticReleaseError("pinned server rejected the request: " + reason)
        bad_fields = re.fullmatch(rb"GumChord automatic release denied: untrusted workflow identity:([a-z_,]+)", line)
        if bad_fields:
            allowed = {"iss", "aud", "repository", "repository_id", "repository_owner", "repository_owner_id",
                       "repository_visibility", "event_name", "ref", "workflow_ref", "workflow_sha", "sha",
                       "environment", "runner_environment", "run_attempt"}
            fields = bad_fields[1].decode("ascii").split(",")
            if all(field in allowed for field in fields):
                raise AutomaticReleaseError("pinned server rejected identity fields: " + ", ".join(fields))
        return super().transport_failure(result)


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
    try:
        with release.receiver_credentials(context) as pinned:
            send(mode, candidate, digest, ci, context, pinned, package, recheck)
    except AutomaticReleaseError:
        raise
    except ValueError as error:
        if str(error) in ("Explicit deploy host required", "Scoped SSH credentials/known hosts required",
                          "One explicit pinned host key required", "Host pin identity mismatch"):
            raise AutomaticReleaseError("restricted SSH credentials or host pin are not available") from None
        if str(error) == "Receiver refused or response uncertain; no upload retry":
            raise AutomaticReleaseError("restricted SSH did not return a verified result; do not replay") from None
        raise


def send(mode, candidate, digest, ci, context, pinned, package, recheck):
    receiver = AutomaticReceiver(pinned, context, ci)
    if mode == "check":
        result = receiver.protected_request("check", candidate, digest)
        if result != {"commit": candidate, "status": "auto_identity_verified", "uploaded": False}:
            raise AutomaticReleaseError("server identity probe did not verify")
    else:
        result = release.submit_release(candidate, package, digest, receiver, recheck)
    print(json.dumps(result, sort_keys=True))


if __name__ == "__main__":
    try:
        main(sys.argv[1:], os.environ)
    except release.RecordedFailure:
        raise SystemExit("OVH recorded a failed GumChord deployment. Review the server logs and live release before a new deployment.") from None
    except AutomaticReleaseError as error:
        raise SystemExit(f"Automatic GumChord release stopped: {error}.") from None
    except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError):
        raise SystemExit("Automatic GumChord release refused or uncertain; inspect without replay.") from None
