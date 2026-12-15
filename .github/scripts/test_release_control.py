"""Original synthetic fixtures only. No real token, host, API, SSH or application."""
import copy
import hashlib
from contextlib import contextmanager, redirect_stdout
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("release_control", Path(__file__).with_name("release-control.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)
COMMIT, OLD = "a" * 40, "b" * 40


def fixture():
    repo = {"id": 1489463633, "private": False, "archived": False, "owner": {"login": "ditrois"},
            "name": "gumchord-code", "full_name": "ditrois/gumchord-code"}
    run = {"id": 42, "run_attempt": 2, "workflow_id": 446513658, "path": ".github/workflows/ci.yml",
           "event": "push", "head_branch": "main", "head_sha": COMMIT, "status": "completed", "conclusion": "success",
           "repository": copy.deepcopy(repo), "head_repository": copy.deepcopy(repo)}
    job = {"id": 1001, "name": "Application tests and build", "run_id": 42, "run_attempt": 2,
           "head_sha": COMMIT, "status": "completed", "conclusion": "success"}
    jobs = {"total_count": 1, "jobs": [job]}
    context = {"GITHUB_EVENT_NAME": "workflow_dispatch", "GITHUB_REF": "refs/heads/main",
               "GITHUB_REPOSITORY_ID": "1489463633", "GITHUB_REPOSITORY": "ditrois/gumchord-code",
               "GITHUB_ACTOR_ID": "73281575", "GITHUB_ACTOR": "nyomanjyotisa", "GITHUB_TRIGGERING_ACTOR": "nyomanjyotisa",
               "BUILD_ONLY": "false",
               "CONFIRM_APPLICATION_CUTOVER": "true", "CONFIRM_SCHEMA_UPGRADE": "true", "CONFIRM_WRITER_COORDINATION": "true",
               "GITHUB_SHA": COMMIT, "GITHUB_WORKFLOW_SHA": COMMIT,
               "GITHUB_RUN_ID": "7", "GITHUB_RUN_ATTEMPT": "3",
               "ARTIFACT_ID": "9", "BUILD_RUN_ID": "7", "BUILD_RUN_ATTEMPT": "3",
               "PACKAGE_SHA256": "e" * 64,
               "GITHUB_WORKFLOW_REF": "ditrois/gumchord-code/.github/workflows/deployment-preparation.yml@refs/heads/main"}
    return repo, run, jobs, context


class FakeGitHub:
    def __init__(self, repo, run, jobs, main=COMMIT):
        self.repo, self.run, self.jobs, self.main = repo, run, jobs, main
        self.calls = []

    def get(self, path):
        self.calls.append(path)
        root = "repos/" + self.repo["full_name"]
        if path == "repositories/1489463633":
            return self.repo
        if path == root + "/git/ref/heads/main":
            return {"object": {"sha": self.main}}
        if path == root + "/actions/runs/42":
            return self.run
        if path.startswith(root + "/actions/runs/42/attempts/2/jobs?per_page=100&page="):
            page = int(path.rsplit("=", 1)[1])
            return {"total_count": self.jobs["total_count"], "jobs": self.jobs["jobs"][(page - 1) * 100:page * 100]}
        raise AssertionError("Unexpected read-only API request")


class FakeReceiver:
    def __init__(self, responses):
        self.responses, self.calls = iter(responses), []

    def request(self, action, candidate, **arguments):
        self.calls.append((action, candidate, arguments))
        value = next(self.responses)
        if isinstance(value, Exception):
            raise value
        return value


def receipt(stage, ok=False, **changes):
    return {"commit": COMMIT, "stage": stage, "ok": ok, "receiver_guard": release.RECEIVER_GUARD, **changes}


class ProvenanceTests(unittest.TestCase):
    def test_cli_refuses_missing_manual_authority_before_credentials_or_any_subprocess(self):
        with patch.object(release.subprocess, "run", side_effect=AssertionError("execution forbidden")), \
                patch.object(release, "receiver_credentials", side_effect=AssertionError("credentials forbidden")):
            with self.assertRaisesRegex(ValueError, "mode required"):
                release.main(["deploy", COMMIT, "42", "/not-read"], {})
        result = subprocess.run([sys.executable, "-B", str(Path(release.__file__)), "select", COMMIT, "42"],
                                env={}, capture_output=True, text=True, timeout=5)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, "")
        self.assertNotIn("Traceback", result.stderr)

    def test_build_only_checks_trusted_main_and_ci_without_deployment_confirmations(self):
        repo, run, jobs, context = fixture()
        context.update(BUILD_ONLY="true", CONFIRM_APPLICATION_CUTOVER="false",
                       CONFIRM_SCHEMA_UPGRADE="false", CONFIRM_WRITER_COORDINATION="false")
        client = FakeGitHub(repo, run, jobs)
        out = io.StringIO()
        with patch.object(release, "GitHub", return_value=client), patch.object(release, "clean_checkout") as clean, \
                patch.object(release, "receiver_credentials", side_effect=AssertionError("No SSH")), redirect_stdout(out):
            release.main(["select", COMMIT, "42"], context)
        clean.assert_called_once_with(COMMIT, ".")
        self.assertEqual(json.loads(out.getvalue())["commit"], COMMIT)
        for change in [{"GITHUB_REF": "refs/heads/feature"}, {"GITHUB_ACTOR": "other"}, {"GITHUB_TRIGGERING_ACTOR": "other"},
                       {"CONFIRM_APPLICATION_CUTOVER": "true"}, {"CONFIRM_SCHEMA_UPGRADE": "true"},
                       {"CONFIRM_WRITER_COORDINATION": "true"}, {"BUILD_ONLY": None}, {"BUILD_ONLY": "TRUE"}]:
            broken = FakeGitHub(repo, run, jobs)
            with self.subTest(change=change), self.assertRaises(ValueError):
                release.select_candidate(broken, COMMIT, "42", context | change)
            self.assertEqual(broken.calls, [])

    def test_build_only_refuses_all_upload_modes_before_file_api_or_credentials(self):
        *_, context = fixture()
        context.update(BUILD_ONLY="true", CONFIRM_APPLICATION_CUTOVER="false",
                       CONFIRM_SCHEMA_UPGRADE="false", CONFIRM_WRITER_COORDINATION="false")
        with patch.object(release, "GitHub", side_effect=AssertionError("No API")), \
                patch.object(release, "receiver_credentials", side_effect=AssertionError("No SSH")), \
                patch.object(release, "verify_package", side_effect=AssertionError("No package read")):
            for args in (["verify-transfer", COMMIT, "42"], ["verify-package", COMMIT, "42", "/not-read"],
                         ["deploy", COMMIT, "42", "/not-read"]):
                with self.subTest(mode=args[0]), self.assertRaisesRegex(ValueError, "Build-only cannot"):
                    release.main(args, context)

    def test_current_and_planned_public_identity(self):
        for name in ("gumchord-code", "gumchord"):
            repo, run, jobs, context = fixture()
            for metadata in [repo, run["repository"], run["head_repository"]]:
                metadata.update(name=name, full_name="ditrois/" + name)
            context.update(GITHUB_REPOSITORY="ditrois/" + name,
                           GITHUB_WORKFLOW_REF=f"ditrois/{name}/.github/workflows/deployment-preparation.yml@refs/heads/main")
            client = FakeGitHub(repo, run, jobs)
            self.assertEqual(release.select_candidate(client, COMMIT, "42", context),
                             {"commit": COMMIT, "ci_run_id": 42, "ci_attempt": 2})

    def test_untrusted_invocation_refused_before_api_reads(self):
        for change in [{"GITHUB_EVENT_NAME": "pull_request"}, {"GITHUB_EVENT_NAME": "workflow_run"},
                       {"GITHUB_REF": "refs/heads/feature"}, {"GITHUB_REPOSITORY_ID": "1485844407"}, {"GITHUB_SHA": OLD},
                       {"GITHUB_ACTOR_ID": "1"}, {"GITHUB_ACTOR": "other"}, {"GITHUB_TRIGGERING_ACTOR": "other"}]:
            repo, run, jobs, context = fixture()
            context.update(change)
            client = FakeGitHub(repo, run, jobs)
            with self.assertRaises(ValueError):
                release.select_candidate(client, COMMIT, "42", context)
            self.assertEqual(client.calls, [])
        for value in ["../42", "-1", "1;echo x", "0", "42\n", "9" * 21]:
            with self.subTest(value=value), self.assertRaises(ValueError):
                release.positive_id(value)

    def test_each_explicit_cutover_schema_and_writer_confirmation_is_required(self):
        for name in ["CONFIRM_APPLICATION_CUTOVER", "CONFIRM_SCHEMA_UPGRADE", "CONFIRM_WRITER_COORDINATION"]:
            for value in [None, "", "false", True, "TRUE"]:
                repo, run, jobs, context = fixture()
                context[name] = value
                client = FakeGitHub(repo, run, jobs)
                with self.subTest(name=name, value=value), self.assertRaises(ValueError):
                    release.select_candidate(client, COMMIT, "42", context)
                self.assertEqual(client.calls, [])

    def test_metadata_and_workflow_source_drift_refused(self):
        for change in [{"id": 1485844407}, {"id": "1489463633"}, {"private": True}, {"archived": True},
                       {"owner": {"login": "other"}}, {"name": "gumchord-private"}]:
            repo, run, jobs, context = fixture()
            repo.update(change)
            with self.assertRaises(ValueError):
                release.select_candidate(FakeGitHub(repo, run, jobs), COMMIT, "42", context)
        for change in [{"GITHUB_WORKFLOW_SHA": OLD}, {"GITHUB_WORKFLOW_REF": "foreign/file@main"}, {"GITHUB_REPOSITORY": "foreign/repo"}]:
            repo, run, jobs, context = fixture()
            context.update(change)
            with self.assertRaises(ValueError):
                release.select_candidate(FakeGitHub(repo, run, jobs), COMMIT, "42", context)

    def test_wrong_workflow_event_branch_commit_repo_attempt_or_result_refused(self):
        for change in [{"event": "pull_request"}, {"head_branch": "feature"}, {"head_sha": OLD},
                       {"workflow_id": 1}, {"path": "wrong.yml"}, {"head_repository": {"id": 1}},
                       {"repository": None}, {"run_attempt": True}, {"run_attempt": 0}, {"status": "queued"},
                       *[{"conclusion": value} for value in [None, "failure", "cancelled", "skipped", "neutral", "timed_out"]]]:
            repo, run, jobs, _ = fixture()
            run.update(change)
            with self.subTest(change=change), self.assertRaises(ValueError):
                release.verify_ci(repo, run, jobs, COMMIT, COMMIT)
        repo, run, jobs, _ = fixture()
        with self.assertRaises(ValueError):
            release.verify_ci(repo, run, jobs, OLD, COMMIT)

    def test_complete_job_pagination_and_no_duplicate_page(self):
        repo, run, jobs, context = fixture()
        jobs["jobs"] = [{**jobs["jobs"][0], "id": i + 1} for i in range(101)]
        jobs["total_count"] = 101
        client = FakeGitHub(repo, run, jobs)
        release.select_candidate(client, COMMIT, "42", context)
        self.assertTrue(any(path.endswith("page=2") for path in client.calls))
        jobs["jobs"][-1]["id"] = 1
        with self.assertRaises(ValueError):
            release.select_candidate(FakeGitHub(repo, run, jobs), COMMIT, "42", context)
        jobs["jobs"] = jobs["jobs"][:1]
        with self.assertRaises(ValueError):
            release.select_candidate(FakeGitHub(repo, run, jobs), COMMIT, "42", context)

    def test_missing_skipped_incomplete_or_wrong_attempt_jobs_refused(self):
        for change in [{"jobs": [], "total_count": 0}, {"total_count": 2}, {"total_count": True}]:
            repo, run, jobs, _ = fixture()
            jobs.update(change)
            with self.assertRaises(ValueError):
                release.verify_ci(repo, run, jobs, COMMIT, COMMIT)

    def test_new_ci_attempt_or_main_update_during_pagination_refused(self):
        for drift in ["attempt", "main"]:
            repo, run, jobs, context = fixture()
            client = FakeGitHub(repo, run, jobs)
            original = client.get
            counts = {"run": 0, "main": 0}
            def changed(path):
                result = copy.deepcopy(original(path))
                if path.endswith("/actions/runs/42"):
                    counts["run"] += 1
                    if drift == "attempt" and counts["run"] == 2:
                        result["run_attempt"] = 3
                if path.endswith("/git/ref/heads/main"):
                    counts["main"] += 1
                    if drift == "main" and counts["main"] == 2:
                        result["object"]["sha"] = OLD
                return result
            client.get = changed
            with self.subTest(drift=drift), self.assertRaises(ValueError):
                release.select_candidate(client, COMMIT, "42", context)
        for change in [{"name": "unrelated"}, {"conclusion": "skipped"}, {"status": "in_progress"},
                       {"head_sha": OLD}, {"run_id": 1}, {"run_attempt": 1}, {"run_attempt": True}, {"id": None}]:
            repo, run, jobs, _ = fixture()
            jobs["jobs"][0].update(change)
            with self.assertRaises(ValueError):
                release.verify_ci(repo, run, jobs, COMMIT, COMMIT)

    def test_github_adapter_uses_only_get_without_printing_error_payloads(self):
        result = subprocess.CompletedProcess([], 0, stdout=b'{"safe":true}', stderr=b"")
        with patch.object(release.subprocess, "run", return_value=result) as mocked:
            self.assertEqual(release.GitHub().get("repositories/1489463633"), {"safe": True})
        self.assertEqual(mocked.call_args.args[0][:6], ["gh", "api", "--hostname", "github.com", "--method", "GET"])
        result.returncode, result.stderr = 1, b"do not print diagnostic payload"
        with patch.object(release.subprocess, "run", return_value=result), self.assertRaises(ValueError) as error:
            release.GitHub().get("repositories/1489463633")
        self.assertNotIn("payload", str(error.exception))


class SubmissionTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="gumchord-synthetic-submit-")
        self.addCleanup(self.temporary.cleanup)
        self.package = Path(self.temporary.name) / "release.tgz"
        self.package.write_bytes(b"synthetic package; fake receiver never executes it")
        self.digest = hashlib.sha256(self.package.read_bytes()).hexdigest()

    def submit(self, receiver, recheck=lambda: None, **options):
        return release.submit_release(COMMIT, self.package, self.digest, receiver, recheck, sleep=lambda _: None, **options)

    def test_one_upload_only_after_two_fresh_checks_then_poll(self):
        receiver = FakeReceiver([receipt("unknown"), receipt("queued"), receipt("migrations"), receipt("active", True)])
        checks = []
        result = self.submit(receiver, lambda: checks.append("verified"))
        self.assertEqual(checks, ["verified", "verified"])
        self.assertEqual([call[0] for call in receiver.calls], ["status", "deploy", "status", "status"])
        self.assertEqual(result["action"], "receiver_completed")
        self.assertRegex(result["sha256"], r"^[a-f0-9]{64}$")
        self.assertEqual(receiver.calls[1][2]["digest"], self.digest)
        self.assertEqual(receiver.calls[1][2]["package"].read_bytes(), self.package.read_bytes())

    def test_transfer_requires_id_run_attempt_and_checksum_before_download(self):
        *_, context = fixture()
        for change in [{"ARTIFACT_ID": ""}, {"ARTIFACT_ID": "9,10"}, {"ARTIFACT_ID": "0"},
                       {"BUILD_RUN_ID": "10"}, {"BUILD_RUN_ATTEMPT": "2"},
                       {"GITHUB_RUN_ID": None}, {"PACKAGE_SHA256": ""}, {"PACKAGE_SHA256": "F" * 64}]:
            with self.subTest(change=change), self.assertRaises(ValueError):
                release.main(["verify-transfer", COMMIT, "42"], context | change)
        with patch.object(release, "GitHub", side_effect=AssertionError("No API")), \
                patch.object(release, "receiver_credentials", side_effect=AssertionError("No SSH")):
            release.main(["verify-transfer", COMMIT, "42"], context)
            release.main(["verify-package", COMMIT, "42", str(self.package)], context | {"PACKAGE_SHA256": self.digest})

    def test_checksum_mismatch_stops_before_api_or_credentials(self):
        *_, context = fixture()
        with patch.object(release, "GitHub", side_effect=AssertionError("No API")), \
                patch.object(release, "receiver_credentials", side_effect=AssertionError("No SSH")):
            for mode in ("verify-package", "deploy"):
                with self.assertRaisesRegex(ValueError, "reviewed checksum"):
                    release.main([mode, COMMIT, "42", str(self.package)], context)

    def test_modified_package_after_status_is_never_uploaded(self):
        receiver = FakeReceiver([receipt("unknown")])
        calls = []
        def recheck():
            calls.append(True)
            if len(calls) == 2:
                self.package.write_bytes(b"changed since approval")
        with self.assertRaisesRegex(ValueError, "reviewed checksum"):
            self.submit(receiver, recheck)
        self.assertEqual([call[0] for call in receiver.calls], ["status"])

    def test_existing_receipt_never_replayed_or_claimed_current_live(self):
        receiver = FakeReceiver([receipt("active", True)])
        with self.assertRaisesRegex(ValueError, "already recorded"):
            self.submit(receiver)
        self.assertEqual([call[0] for call in receiver.calls], ["status"])

    def test_missing_or_changed_receiver_coordination_contract_stops_before_upload(self):
        for value in [None, "", "old-receiver", True]:
            receiver = FakeReceiver([receipt("unknown", receiver_guard=value)])
            with self.subTest(value=value), self.assertRaisesRegex(ValueError, "coordination is not verified"):
                self.submit(receiver)
            self.assertEqual([call[0] for call in receiver.calls], ["status"])

    def test_lost_receiver_coordination_during_poll_stops_without_replay(self):
        receiver = FakeReceiver([receipt("unknown"), receipt("queued"), receipt("active", True, receiver_guard=None)])
        with self.assertRaises(ValueError):
            self.submit(receiver)
        self.assertEqual(sum(call[0] == "deploy" for call in receiver.calls), 1)

    def test_all_inflight_failed_uncertain_and_cleanup_states_prevent_upload(self):
        values = [receipt(stage) for stage in [*release.IN_FLIGHT, "failed", "interrupted", "uncertain"]]
        values += [receipt("active", True, cleanup_pending=True), receipt("active", True, requires_operator=True),
                   receipt("unknown", commit=OLD), receipt("unknown", ok=None)]
        for value in values:
            receiver = FakeReceiver([value])
            with self.subTest(value=value), self.assertRaises(ValueError):
                self.submit(receiver)
            self.assertEqual([call[0] for call in receiver.calls], ["status"])

    def test_main_drift_after_status_prevents_upload(self):
        receiver = FakeReceiver([receipt("unknown")])
        with patch.object(release, "select_candidate", side_effect=[True, ValueError("main changed")]) as verify:
            with self.assertRaises(ValueError):
                self.submit(receiver, lambda: verify())
        self.assertEqual([call[0] for call in receiver.calls], ["status"])

    def test_recorded_failure_is_distinct_and_does_not_replay(self):
        receiver = FakeReceiver([receipt("unknown"), receipt("queued"), receipt("failed")])
        with self.assertRaises(release.RecordedFailure):
            self.submit(receiver)
        self.assertEqual([call[0] for call in receiver.calls], ["status", "deploy", "status"])

    def test_uncertain_write_or_failed_poll_never_causes_second_upload(self):
        for responses in [[receipt("unknown"), ValueError("timeout")],
                          [receipt("unknown"), receipt("queued"), receipt("failed", requires_operator=True)],
                          [receipt("unknown"), receipt("unknown")]]:
            receiver = FakeReceiver(responses)
            with self.assertRaises(ValueError):
                self.submit(receiver)
            self.assertEqual(sum(call[0] == "deploy" for call in receiver.calls), 1)

    def test_polling_deadline_does_not_retry_upload(self):
        receiver = FakeReceiver([receipt("unknown"), receipt("queued")])
        ticks = iter([0, 1801])
        with self.assertRaises(ValueError):
            self.submit(receiver, monotonic=lambda: next(ticks))
        self.assertEqual([call[0] for call in receiver.calls], ["status", "deploy"])

    def test_bad_package_or_symlink_refused_before_any_connection(self):
        receiver = FakeReceiver([])
        self.package.unlink()
        self.package.symlink_to(Path(self.temporary.name) / "absent")
        with self.assertRaises(ValueError):
            self.submit(receiver)
        self.assertEqual(receiver.calls, [])

    def test_ssh_is_pinned_noninteractive_and_only_scoped_protocol_commands(self):
        result = subprocess.CompletedProcess([], 0, stdout=json.dumps(receipt("unknown")).encode(), stderr=b"")
        receiver = release.Receiver("example.invalid", "/synthetic/key", "/synthetic/known_hosts")
        with patch.object(release.subprocess, "run", return_value=result) as mocked:
            receiver.request("status", COMMIT)
        arguments = mocked.call_args.args[0]
        self.assertIn("BatchMode=yes", arguments)
        self.assertIn("StrictHostKeyChecking=yes", arguments)
        self.assertIn("UpdateHostKeys=no", arguments)
        self.assertEqual(arguments[:4], ["/usr/bin/ssh", "-F", "/dev/null", "-T"])
        for option in ["ProxyCommand=none", "ProxyJump=none", "ForwardAgent=no", "PermitLocalCommand=no", "IdentityAgent=none", "PreferredAuthentications=publickey"]:
            self.assertIn(option, arguments)
        self.assertEqual(arguments[-2:], ["gumchord-deploy@example.invalid", "status " + COMMIT])
        with self.assertRaises(ValueError):
            receiver.request("rollback", COMMIT)
        for host in ["-oProxyCommand=bad", "example.invalid;bad", "name\nname", "user@host"]:
            with self.assertRaises(ValueError):
                release.Receiver(host, "/synthetic/key", "/synthetic/known_hosts")

    def test_confirmed_cli_uses_fake_provenance_and_receiver_once(self):
        repo, run, jobs, context = fixture()
        context["PACKAGE_SHA256"] = self.digest
        receiver = FakeReceiver([receipt("unknown"), receipt("queued"), receipt("active", True)])
        @contextmanager
        def credentials(_):
            yield receiver
        out = io.StringIO()
        with patch.object(release, "GitHub", return_value=FakeGitHub(repo, run, jobs)), \
                patch.object(release, "clean_checkout") as clean, patch.object(release, "receiver_credentials", credentials), redirect_stdout(out):
            release.main(["deploy", COMMIT, "42", str(self.package)], context)
        clean.assert_called_once_with(COMMIT, ".")
        self.assertEqual(json.loads(out.getvalue())["action"], "receiver_completed")
        self.assertEqual(sum(call[0] == "deploy" for call in receiver.calls), 1)

    def test_host_pin_credentials_and_child_environment_are_strict(self):
        context = {"OVH_DEPLOY_HOST": "example.invalid", "OVH_DEPLOY_SSH_KEY": "synthetic-private-material",
                   "OVH_DEPLOY_KNOWN_HOSTS": "example.invalid ssh-ed25519 YQ==\n"}
        paths = []
        with release.receiver_credentials(context) as receiver:
            paths.extend([receiver.key, receiver.known_hosts])
            self.assertEqual(receiver.key.stat().st_mode & 0o777, 0o600)
        self.assertTrue(all(not path.exists() for path in paths))
        for hosts in ["* ssh-ed25519 YQ==", "other.invalid ssh-ed25519 YQ==", "example.invalid ssh-rsa YQ==", "example.invalid ssh-ed25519 !!!"]:
            with self.assertRaises(ValueError), release.receiver_credentials({**context, "OVH_DEPLOY_KNOWN_HOSTS": hosts}):
                self.fail("invalid pin accepted")
        with patch.dict(os.environ, {"OVH_DEPLOY_SSH_KEY": "synthetic-private-material", "GH_TOKEN": "job-token", "GITHUB_TOKEN": "unused-token"}):
            self.assertNotIn("OVH_DEPLOY_SSH_KEY", release.child_environment(github=True))
            self.assertEqual(release.child_environment(github=True)["GH_TOKEN"], "job-token")
            for name in ["OVH_DEPLOY_SSH_KEY", "GH_TOKEN", "GITHUB_TOKEN"]:
                self.assertNotIn(name, release.child_environment())


if __name__ == "__main__":
    unittest.main()
