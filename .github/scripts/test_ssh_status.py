"""Synthetic status-check fixtures only; no real credentials or connections."""
import base64
from contextlib import redirect_stderr, redirect_stdout
import importlib.util
import io
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("status", Path(__file__).with_name("ssh-status.py"))
status = importlib.util.module_from_spec(spec)
spec.loader.exec_module(status)
SOURCE, RECEIPT, OLD = "a" * 40, "b" * 40, "c" * 40
PRIVATE = "synthetic-private-material-never-printed"


def fixture():
    context = {"GITHUB_EVENT_NAME": "workflow_dispatch", "GITHUB_REF": "refs/heads/main",
               "GITHUB_REPOSITORY_ID": "1489463633", "GITHUB_REPOSITORY": "ditrois/gumchord-code",
               "GITHUB_SHA": SOURCE, "GITHUB_WORKFLOW_SHA": SOURCE,
               "GITHUB_WORKFLOW_REF": "ditrois/gumchord-code/.github/workflows/ssh-status.yml@refs/heads/main",
               "GITHUB_ACTOR": "nyomanjyotisa", "GITHUB_ACTOR_ID": "73281575",
               "GITHUB_TRIGGERING_ACTOR": "nyomanjyotisa", "STATUS_COMMIT": RECEIPT,
               "OVH_DEPLOY_HOST": "example.invalid", "OVH_DEPLOY_SSH_KEY": PRIVATE,
               "OVH_DEPLOY_KNOWN_HOSTS": "example.invalid ssh-ed25519 " + base64.b64encode(b"synthetic-host-key").decode() + "\n"}
    metadata = {"id": 1489463633, "owner": {"login": "ditrois"}, "private": False, "archived": False,
                "name": "gumchord-code", "full_name": "ditrois/gumchord-code"}
    return context, metadata


def response(**changes):
    data = {"commit": RECEIPT, "stage": "active", "ok": True, "cleanup_pending": False,
            "backup_key": "private-backup-marker", "journal": "private-journal-marker"}
    data.update(changes)
    return subprocess.CompletedProcess([], 0, stdout=json.dumps(data).encode(), stderr=b"")


class StatusTests(unittest.TestCase):
    def test_only_two_read_only_api_calls_precede_one_scoped_status_command(self):
        context, metadata = fixture()
        reads, commands = [], []
        def get(path):
            reads.append(path)
            if path == "repositories/1489463633":
                return metadata
            self.assertEqual(path, "repos/ditrois/gumchord-code/git/ref/heads/main")
            return {"object": {"sha": SOURCE}}
        def run(command, **options):
            commands.append(command)
            self.assertEqual(command[-2:], ["gumchord-deploy@example.invalid", "status " + RECEIPT])
            self.assertEqual(options["stdin"], subprocess.DEVNULL)
            self.assertEqual(options["timeout"], 30)
            self.assertNotIn("shell", options)
            return response()
        result = status.check(context, get, run)
        self.assertEqual(len(reads), 2)
        self.assertEqual(len(commands), 1)
        self.assertEqual(result["ssh_status"], "verified")
        self.assertFalse(result["current_live_release_verified"])

    def test_untrusted_events_branches_actors_sources_and_inputs_refuse_before_api_or_ssh(self):
        changes = [{"GITHUB_EVENT_NAME": "pull_request"}, {"GITHUB_EVENT_NAME": "workflow_run"},
                   {"GITHUB_REF": "refs/heads/feature"}, {"GITHUB_REPOSITORY_ID": "1485844407"},
                   {"GITHUB_ACTOR_ID": "1"}, {"GITHUB_ACTOR": "other"}, {"GITHUB_TRIGGERING_ACTOR": "other"},
                   {"GITHUB_REPOSITORY": "other/gumchord-code"}, {"GITHUB_WORKFLOW_SHA": OLD},
                   {"GITHUB_WORKFLOW_REF": "other/workflow@main"}]
        changes += [{"STATUS_COMMIT": value} for value in ["main", RECEIPT.upper(), RECEIPT + "\n", RECEIPT + ";whoami", "../" + RECEIPT]]
        for change in changes:
            context, _ = fixture()
            context.update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                status.check(context, lambda _: self.fail("unexpected API read"), lambda *_: self.fail("unexpected SSH"))

    def test_repository_identity_or_visibility_drift_refused(self):
        for change in [{"id": 1485844407}, {"id": "1489463633"}, {"private": True}, {"private": None},
                       {"archived": True}, {"archived": None}, {"owner": {"login": "other"}}, {"owner": "malformed"},
                       {"full_name": "ditrois/gumchord-private"}, {"name": "gumchord-private"}]:
            context, metadata = fixture()
            metadata.update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                status.check(context, lambda _: metadata, lambda *_: self.fail("unexpected SSH"))

    def test_planned_name_still_requires_same_public_repository_id(self):
        context, metadata = fixture()
        context.update(GITHUB_REPOSITORY="ditrois/gumchord",
                       GITHUB_WORKFLOW_REF="ditrois/gumchord/.github/workflows/ssh-status.yml@refs/heads/main")
        metadata.update(name="gumchord", full_name="ditrois/gumchord")
        def get(path):
            return metadata if path == "repositories/1489463633" else {"object": {"sha": SOURCE}}
        self.assertEqual(status.check(context, get, lambda *a, **kw: response())["ssh_status"], "verified")

    def test_main_drift_stops_before_ssh(self):
        context, metadata = fixture()
        def get(path):
            return metadata if path == "repositories/1489463633" else {"object": {"sha": OLD}}
        with self.assertRaises(ValueError):
            status.check(context, get, lambda *_: self.fail("unexpected SSH"))

    def test_temporary_credentials_are_private_removed_and_never_in_arguments(self):
        context, _ = fixture()
        paths = []
        def run(command, **options):
            key = Path(command[command.index("-i") + 1])
            hosts = Path(next(x for x in command if x.startswith("UserKnownHostsFile=")).split("=", 1)[1])
            paths.extend([key, hosts])
            self.assertEqual(stat.S_IMODE(key.parent.stat().st_mode), 0o700)
            self.assertEqual(stat.S_IMODE(key.stat().st_mode), 0o600)
            self.assertEqual(stat.S_IMODE(hosts.stat().st_mode), 0o600)
            self.assertEqual(key.read_text().strip(), PRIVATE)
            self.assertNotIn(PRIVATE, " ".join(command))
            for option in ["BatchMode=yes", "PreferredAuthentications=publickey", "IdentityAgent=none",
                           "StrictHostKeyChecking=yes", "UpdateHostKeys=no", "GlobalKnownHostsFile=/dev/null",
                           "ProxyCommand=none", "ProxyJump=none", "ForwardAgent=no", "ClearAllForwardings=yes", "PermitLocalCommand=no"]:
                self.assertIn(option, command)
            self.assertEqual(command[:4], ["/usr/bin/ssh", "-F", "/dev/null", "-T"])
            return response()
        status.read_status(context, run)
        self.assertTrue(all(not path.exists() for path in paths))

    def test_host_or_pin_injection_and_missing_credentials_refuse_before_ssh(self):
        for change in [{"OVH_DEPLOY_HOST": "-oProxyCommand=bad"}, {"OVH_DEPLOY_HOST": "user@host"},
                       {"OVH_DEPLOY_HOST": "host;whoami"}, {"OVH_DEPLOY_SSH_KEY": ""},
                       {"OVH_DEPLOY_KNOWN_HOSTS": ""}, {"OVH_DEPLOY_KNOWN_HOSTS": "* ssh-ed25519 YQ=="},
                       {"OVH_DEPLOY_KNOWN_HOSTS": "example.invalid ssh-rsa YQ=="},
                       {"OVH_DEPLOY_KNOWN_HOSTS": "example.invalid ssh-ed25519 !!!"},
                       {"OVH_DEPLOY_KNOWN_HOSTS": "example.invalid ssh-ed25519 YQ==\nother ssh-ed25519 YQ=="}]:
            context, _ = fixture()
            context.update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                status.read_status(context, lambda *_: self.fail("unexpected SSH"))

    def test_wrong_unknown_failed_or_cleanup_receipts_never_pass(self):
        changes = [{"commit": OLD}, {"stage": "unknown", "ok": False}, {"stage": "failed"},
                   {"ok": 1}, {"requires_operator": True}, {"cleanup_pending": True}]
        context, _ = fixture()
        for change in changes:
            with self.subTest(change=change), self.assertRaises(ValueError):
                status.read_status(context, lambda *a, **kw: response(**change))

    def test_raw_receipt_and_error_payloads_do_not_leak(self):
        context, _ = fixture()
        out, err = io.StringIO(), io.StringIO()
        with redirect_stdout(out), redirect_stderr(err):
            result = status.read_status(context, lambda *a, **kw: response())
        self.assertEqual(out.getvalue() + err.getvalue(), "")
        safe = json.dumps(result)
        for forbidden in [PRIVATE, "private-backup-marker", "private-journal-marker", "OVH_DEPLOY_SSH_KEY"]:
            self.assertNotIn(forbidden, safe)
        bad = subprocess.CompletedProcess([], 1, stdout=PRIVATE.encode(), stderr=PRIVATE.encode())
        with self.assertRaises(ValueError) as error:
            status.read_status(context, lambda *a, **kw: bad)
        self.assertNotIn(PRIVATE, str(error.exception))

    def test_timeout_has_no_retry_and_cleans_temporary_files(self):
        context, _ = fixture()
        paths, calls = [], []
        def run(command, **options):
            paths.append(Path(command[command.index("-i") + 1]))
            calls.append(command)
            raise subprocess.TimeoutExpired("synthetic", 30)
        with self.assertRaises(subprocess.TimeoutExpired):
            status.read_status(context, run)
        self.assertEqual(len(calls), 1)
        self.assertFalse(paths[0].exists())

    def test_github_adapter_is_get_only(self):
        result = subprocess.CompletedProcess([], 0, stdout=b'{"safe":true}', stderr=b"")
        with patch.object(status.subprocess, "run", return_value=result) as run:
            self.assertEqual(status.github_get("repositories/1489463633"), {"safe": True})
        self.assertEqual(run.call_args.args[0][:6], ["gh", "api", "--hostname", "github.com", "--method", "GET"])

    def test_subprocesses_do_not_inherit_unnecessary_credentials(self):
        with patch.dict(os.environ, {"OVH_DEPLOY_SSH_KEY": PRIVATE, "GH_TOKEN": "synthetic-job-token",
                                     "GITHUB_TOKEN": "synthetic-unused-token"}):
            github = status.child_environment(github=True)
            ssh = status.child_environment()
        self.assertEqual(github["GH_TOKEN"], "synthetic-job-token")
        self.assertNotIn("OVH_DEPLOY_SSH_KEY", github)
        self.assertNotIn("GITHUB_TOKEN", github)
        for key in ["GH_TOKEN", "GITHUB_TOKEN", "OVH_DEPLOY_SSH_KEY"]:
            self.assertNotIn(key, ssh)

    def test_cli_rejects_invalid_context_without_exposing_secret(self):
        result = subprocess.run([sys.executable, "-B", str(Path(status.__file__))],
                                env={"OVH_DEPLOY_SSH_KEY": PRIVATE}, capture_output=True, text=True, timeout=5)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, "")
        self.assertNotIn(PRIVATE, result.stderr)
        self.assertNotIn("Traceback", result.stderr)


if __name__ == "__main__":
    unittest.main()
