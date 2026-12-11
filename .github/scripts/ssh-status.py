"""Manual, owner-approved receiver-status check. No deployment operations.

Normal CI imports this only with synthetic context and fake API/SSH responses.
Never prints credentials, raw SSH errors or receipt backup/journal details.
"""
import base64
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

CODE_ID = 1489463633
SHA = re.compile(r"[a-f0-9]{40}")


def require(value):
    if not value:
        raise ValueError("Read-only SSH status check refused or unavailable")


def child_environment(github=False):
    # SSH reads a temporary key file, not a credential-bearing environment.
    return {key: value for key, value in os.environ.items()
            if not key.startswith("OVH_DEPLOY_")
            and key != "GITHUB_TOKEN" and (github or key != "GH_TOKEN")}


def validate_context(context):
    require(context.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
            and context.get("GITHUB_REF") == "refs/heads/main"
            and context.get("GITHUB_REPOSITORY_ID") == str(CODE_ID)
            and context.get("GITHUB_ACTOR_ID") == "73281575"
            and context.get("GITHUB_ACTOR") == "nyomanjyotisa"
            and context.get("GITHUB_TRIGGERING_ACTOR") == "nyomanjyotisa")
    repository = context.get("GITHUB_REPOSITORY")
    require(repository in ("ditrois/gumchord-code", "ditrois/gumchord"))
    source = context.get("GITHUB_SHA", "")
    target = context.get("STATUS_COMMIT", "")
    require(isinstance(source, str) and SHA.fullmatch(source)
            and isinstance(target, str) and SHA.fullmatch(target))
    require(context.get("GITHUB_WORKFLOW_SHA") == source
            and context.get("GITHUB_WORKFLOW_REF") == f"{repository}/.github/workflows/ssh-status.yml@refs/heads/main")
    return repository, source, target


def github_get(path):
    result = subprocess.run(["gh", "api", "--hostname", "github.com", "--method", "GET", path], capture_output=True,
                            env=child_environment(github=True), timeout=30, check=False)
    require(result.returncode == 0 and len(result.stdout) <= 1024 * 1024)
    return json.loads(result.stdout)


def verify_source(context, getter):
    repository, source, target = validate_context(context)
    metadata = getter(f"repositories/{CODE_ID}")
    require(isinstance(metadata, dict) and type(metadata.get("id")) is int and metadata["id"] == CODE_ID
            and metadata.get("private") is False and metadata.get("archived") is False
            and isinstance(metadata.get("owner"), dict) and metadata["owner"].get("login") == "ditrois"
            and metadata.get("full_name") == repository and metadata.get("name") == repository.split("/")[1])
    main = getter(f"repos/{repository}/git/ref/heads/main")
    require(isinstance(main, dict) and isinstance(main.get("object"), dict) and main["object"].get("sha") == source)
    return target


def read_status(context, runner=None):
    _, _, target = validate_context(context)
    host = context.get("OVH_DEPLOY_HOST", "")
    private = context.get("OVH_DEPLOY_SSH_KEY", "")
    known = context.get("OVH_DEPLOY_KNOWN_HOSTS", "")
    require(isinstance(host, str) and re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}", host))
    require(isinstance(private, str) and 0 < len(private.strip()) <= 32768
            and isinstance(known, str) and 0 < len(known) <= 32768)
    lines = known.strip().splitlines()
    require(len(lines) == 1)
    pin = lines[0].split()
    require(len(pin) == 3 and pin[0] == host and pin[1] == "ssh-ed25519")
    require(len(base64.b64decode(pin[2], validate=True)) > 0)
    runner = subprocess.run if runner is None else runner
    with tempfile.TemporaryDirectory(prefix="gumchord-status-ssh-") as directory:
        key, hosts = Path(directory) / "key", Path(directory) / "known_hosts"
        for path, data in [(key, private), (hosts, lines[0])]:
            with path.open("x") as stream:
                stream.write(data.rstrip("\n") + "\n")
            path.chmod(0o600)
        command = ["/usr/bin/ssh", "-F", "/dev/null", "-T", "-i", str(key),
                   "-o", "BatchMode=yes", "-o", "PreferredAuthentications=publickey",
                   "-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none",
                   "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
                   "-o", "GlobalKnownHostsFile=/dev/null", "-o", "UserKnownHostsFile=" + str(hosts),
                   "-o", "ProxyCommand=none", "-o", "ProxyJump=none", "-o", "ForwardAgent=no",
                   "-o", "ClearAllForwardings=yes", "-o", "PermitLocalCommand=no",
                   "-o", "ConnectTimeout=15", "gumchord-deploy@" + host, "status " + target]
        result = runner(command, stdin=subprocess.DEVNULL, capture_output=True,
                        env=child_environment(), timeout=30, check=False)
        require(result.returncode == 0 and len(result.stdout) <= 65536)
        receipt = json.loads(result.stdout)
        require(isinstance(receipt, dict) and receipt.get("commit") == target
                and receipt.get("stage") == "active" and receipt.get("ok") is True
                and not receipt.get("requires_operator") and not receipt.get("cleanup_pending"))
    # A historical receipt does not prove that this commit is still serving now.
    return {"ssh_status": "verified", "receipt_commit": target, "receipt_stage": "active",
            "receipt_ok": True, "current_live_release_verified": False}


def check(context, getter=None, runner=None):
    verify_source(context, github_get if getter is None else getter)
    return read_status(context, runner)


if __name__ == "__main__":
    try:
        print(json.dumps(check(os.environ), sort_keys=True))
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        raise SystemExit("Read-only SSH status check refused or unavailable. No operational commands were requested.") from None
