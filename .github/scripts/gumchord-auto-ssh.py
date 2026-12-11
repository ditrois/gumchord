#!/usr/bin/python3 -I
"""Restricted GumChord release command; installed and owned by root on OVH."""
import base64
import json
import os
import re
import signal
import stat
import time
import urllib.request

REPO = "ditrois/gumchord-code"
CODE_NAMES = frozenset((REPO, "ditrois/gumchord"))
REPO_ID = 1489463633
OWNER_ID = 101233630
ISSUER = "https://token.actions.githubusercontent.com"
WORKFLOW = f"{REPO}/.github/workflows/auto-deploy.yml@refs/heads/main"
WORKFLOW_SUFFIX = "/.github/workflows/auto-deploy.yml@refs/heads/main"
ENVIRONMENT = "gumchord-auto-production"
RECEIVER = "/usr/local/libexec/gumchord-deploy.py"
SWITCH = "/etc/gumchord-auto-deploy-enabled"


class Denied(ValueError):
    pass


def require(condition, stage):
    if not condition:
        raise Denied(stage)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        raise Denied("unexpected network redirect")


def read_json(url):
    request = urllib.request.Request(url, headers={"Accept": "application/json", "User-Agent": "GumChord-OVH-release"})
    with urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect).open(request, timeout=8) as response:
        raw = response.read(2 * 1024 * 1024 + 1)
    require(len(raw) <= 2 * 1024 * 1024, "invalid response size")
    value = json.loads(raw)
    require(isinstance(value, dict), "invalid JSON response")
    return value


def unbase64(value):
    require(isinstance(value, str) and re.fullmatch(r"[A-Za-z0-9_-]+", value), "invalid encoding")
    return base64.b64decode(value + "=" * (-len(value) % 4), altchars=b"-_", validate=True)


def decode_identity(token):
    from cryptography.exceptions import InvalidSignature
    from cryptography.hazmat.primitives import hashes
    from cryptography.hazmat.primitives.asymmetric import padding, rsa

    header_part, body_part, signature = token.split(".")
    header = json.loads(unbase64(header_part))
    require(isinstance(header, dict) and header.get("alg") == "RS256" and
            not any(x in header for x in ("crit", "jku", "jwk", "x5u", "x5c", "b64")), "invalid JWT header")
    kid = header.get("kid")
    require(isinstance(kid, str) and re.fullmatch(r"[A-Za-z0-9_-]{1,128}", kid), "unknown signing key")
    keys = read_json(ISSUER + "/.well-known/jwks")["keys"]
    matches = [key for key in keys if key.get("kid") == kid and key.get("kty") == "RSA"
               and key.get("use", "sig") == "sig" and key.get("alg", "RS256") == "RS256"]
    require(len(matches) == 1, "unknown signing key")
    key = matches[0]
    modulus = int.from_bytes(unbase64(key["n"]), "big")
    exponent = int.from_bytes(unbase64(key["e"]), "big")
    require(2048 <= modulus.bit_length() <= 8192 and exponent == 65537, "invalid signing key")
    public_key = rsa.RSAPublicNumbers(exponent, modulus).public_key()
    try:
        public_key.verify(unbase64(signature), f"{header_part}.{body_part}".encode("ascii"), padding.PKCS1v15(), hashes.SHA256())
    except InvalidSignature:
        raise Denied("invalid signature") from None
    return json.loads(unbase64(body_part))


def validate_claims(claims, mode, commit, digest, ci, now):
    require(isinstance(claims, dict), "invalid JWT claims")
    repository = claims.get("repository")
    require(isinstance(repository, str) and repository in CODE_NAMES, "untrusted workflow identity:repository")
    expected = {
        "iss": ISSUER, "aud": f"urn:ditrois:gumchord:auto:v1:{mode}:{commit}:{digest}:{ci}",
        "repository": repository, "repository_id": str(REPO_ID), "repository_owner": "ditrois",
        "repository_owner_id": str(OWNER_ID), "repository_visibility": "public", "event_name": "workflow_run",
        "ref": "refs/heads/main", "workflow_ref": repository + WORKFLOW_SUFFIX, "workflow_sha": commit, "sha": commit,
        "environment": ENVIRONMENT, "runner_environment": "github-hosted", "run_attempt": "1",
    }
    # Return only names of mismatched fields, never JWT values.
    mismatches = [key for key in expected if claims.get(key) != expected[key]]
    require(not mismatches, "untrusted workflow identity:" + ",".join(mismatches))
    require(claims.get("sub") in (
        f"repo:{repository}:environment:{ENVIRONMENT}",
        f"repo:ditrois@{OWNER_ID}/{repository.split('/')[1]}@{REPO_ID}:environment:{ENVIRONMENT}",
    ), "untrusted workflow subject")
    require(re.fullmatch(r"[1-9][0-9]{0,19}", str(claims.get("run_id", ""))) is not None, "invalid release run")
    iat, nbf, exp = (claims.get(key) for key in ("iat", "nbf", "exp"))
    # GitHub can backdate nbf. It is a separate bound, not the issue time.
    require(all(type(value) is int for value in (iat, nbf, exp)) and iat <= now + 30 and
            nbf <= now + 30 and nbf < exp and now < exp and 0 < exp - iat <= 600,
            "expired or invalid workflow identity")


def validate_main_ci(commit, ci, repository, read=read_json):
    require(isinstance(repository, str) and repository in CODE_NAMES, "untrusted workflow identity:repository")
    identity = read(f"https://api.github.com/repositories/{REPO_ID}")
    require(identity.get("id") == REPO_ID and identity.get("full_name") == repository
            and identity.get("name") == repository.split("/")[1] and identity.get("private") is False
            and identity.get("archived") is False and identity.get("owner", {}).get("id") == OWNER_ID
            and identity.get("owner", {}).get("login") == "ditrois", "untrusted workflow identity:repository")
    root = f"https://api.github.com/repos/{repository}"
    initial = read(f"{root}/actions/runs/{ci}")
    def check_run(run):
        expected = {"id": int(ci), "workflow_id": 446513658, "path": ".github/workflows/ci.yml",
                    "event": "push", "head_branch": "main", "head_sha": commit, "status": "completed",
                    "conclusion": "success"}
        require(all(run.get(key) == value for key, value in expected.items()) and
                all(run.get(key, {}).get("id") == REPO_ID and run[key].get("full_name") == repository and
                    run[key].get("private") is False for key in ("repository", "head_repository")), "wrong or unsuccessful CI")
        attempt = run.get("run_attempt")
        require(type(attempt) is int and attempt > 0, "invalid CI attempt")
        return attempt
    attempt = check_run(initial)
    data = read(f"{root}/actions/runs/{ci}/attempts/{attempt}/jobs?per_page=100")
    jobs = data.get("jobs")
    require(isinstance(jobs, list) and 1 <= len(jobs) == data.get("total_count") <= 100 and
            any(job.get("name") == "Application tests and build" for job in jobs), "incomplete CI jobs")
    require(all(job.get("run_id") == int(ci) and job.get("run_attempt") == attempt and job.get("head_sha") == commit and
                job.get("status") == "completed" and job.get("conclusion") == "success" for job in jobs), "CI jobs did not all pass")
    require(check_run(read(f"{root}/actions/runs/{ci}")) == attempt, "CI attempt changed")
    require(read(f"{root}/git/ref/heads/main").get("object", {}).get("sha") == commit, "main changed")


def framed_token():
    # Unbuffered reads leave the first archive byte untouched when invoking the receiver.
    def expired(*_args):
        raise Denied("identity frame timeout")
    signal.signal(signal.SIGALRM, expired)
    signal.alarm(18)
    try:
        result = bytearray()
        for _ in range(8192):
            char = os.read(0, 1)
            if char == b"\n":
                return result.decode("ascii")
            require(bool(char), "missing identity frame")
            result.extend(char)
        raise Denied("oversized identity frame")
    finally:
        signal.alarm(0)


def enabled(path=SWITCH):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK | os.O_CLOEXEC), "rb") as stream:
        info = os.fstat(stream.fileno())
        return (stat.S_ISREG(info.st_mode) and info.st_uid == 0 and not info.st_mode & 0o022 and
                info.st_nlink == 1 and stream.read(100) == b"gumchord-auto-deploy-v1\n")


def execute(command):
    args = ["/usr/bin/sudo", "-n", RECEIVER, command]
    os.execv(args[0], args)


def main(command):
    if re.fullmatch(r"status [a-f0-9]{40}", command):
        return execute(command)
    request = re.fullmatch(r"auto-(check|deploy) ([a-f0-9]{40}) ([a-f0-9]{64}) ([1-9][0-9]{0,19})", command)
    require(request is not None, "command not allowed")
    mode, commit, digest, ci = request.groups()
    if mode == "deploy":
        require(enabled(), "automatic deployment disabled")
    claims = decode_identity(framed_token())
    validate_claims(claims, mode, commit, digest, ci, time.time())
    validate_main_ci(commit, ci, claims["repository"])
    validate_claims(claims, mode, commit, digest, ci, time.time())
    if mode == "check":
        print(json.dumps({"commit": commit, "status": "auto_identity_verified", "uploaded": False}))
        return
    require(enabled(), "automatic deployment disabled")
    return execute(f"deploy {commit} {digest}")


if __name__ == "__main__":
    try:
        main(os.environ.get("SSH_ORIGINAL_COMMAND", ""))
    except Denied as error:
        raise SystemExit(f"GumChord automatic release denied: {error}") from None
    except (OSError, ValueError, TypeError, KeyError, ImportError, AttributeError, RecursionError):
        raise SystemExit("GumChord automatic release denied: verification unavailable") from None
