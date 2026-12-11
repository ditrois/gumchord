"""Offline regression tests: no network calls, credentials, or production writes."""
import base64
import copy
import importlib.util
import json
import os
from pathlib import Path
import unittest
from unittest.mock import patch


def load(filename):
    spec = importlib.util.spec_from_file_location(filename, Path(__file__).with_name(filename + ".py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


gate, client = load("gumchord-auto-ssh"), load("auto-release")
COMMIT, DIGEST, CI = "a" * 40, "b" * 64, "123"
NOW = 1700000000
CLAIMS = {
    "iss": gate.ISSUER, "aud": f"urn:ditrois:gumchord:auto:v1:check:{COMMIT}:{DIGEST}:{CI}",
    "repository": gate.REPO, "repository_id": str(gate.REPO_ID), "repository_owner": "ditrois",
    "repository_owner_id": str(gate.OWNER_ID), "repository_visibility": "public", "event_name": "workflow_run",
    "ref": "refs/heads/main", "workflow_ref": gate.WORKFLOW, "workflow_sha": COMMIT, "sha": COMMIT,
    "environment": gate.ENVIRONMENT, "runner_environment": "github-hosted", "run_attempt": "1", "run_id": "234",
    "sub": f"repo:{gate.REPO}:environment:{gate.ENVIRONMENT}", "iat": NOW - 5, "nbf": NOW - 605, "exp": NOW + 180,
}


class ServerTest(unittest.TestCase):
    def test_claims_bind_every_identity_field_and_package_digest(self):
        gate.validate_claims(CLAIMS, "check", COMMIT, DIGEST, CI, NOW)
        immutable = f"repo:ditrois@{gate.OWNER_ID}/gumchord-code@{gate.REPO_ID}:environment:{gate.ENVIRONMENT}"
        gate.validate_claims(dict(CLAIMS, sub=immutable), "check", COMMIT, DIGEST, CI, NOW)
        for key in CLAIMS:
            with self.subTest(key=key), self.assertRaises(gate.Denied):
                gate.validate_claims(dict(CLAIMS, **{key: "unexpected"}), "check", COMMIT, DIGEST, CI, NOW)
        for args in (("deploy", COMMIT, DIGEST, CI, NOW), ("check", COMMIT, "d" * 64, CI, NOW),
                     ("check", COMMIT, DIGEST, "999", NOW), ("check", COMMIT, DIGEST, CI, NOW + 180)):
            with self.assertRaises(gate.Denied):
                gate.validate_claims(CLAIMS, *args)
        for time_fields in ({"nbf": NOW + 31}, {"iat": NOW + 31}, {"exp": NOW + 601}):
            with self.assertRaises(gate.Denied):
                gate.validate_claims(dict(CLAIMS, **time_fields), "check", COMMIT, DIGEST, CI, NOW)

    def test_probes_never_submit_and_disabled_deploy_never_reads_a_token(self):
        with patch.object(gate, "execute") as execute, patch.object(gate, "enabled", return_value=False), \
                patch.object(gate, "framed_token", return_value="mock-frame") as frame, \
                patch.object(gate, "decode_identity", return_value=CLAIMS), patch.object(gate, "validate_main_ci"), \
                patch.object(gate.time, "time", return_value=NOW), patch("builtins.print") as output:
            with self.assertRaises(gate.Denied):
                gate.main(f"auto-deploy {COMMIT} {DIGEST} {CI}")
            frame.assert_not_called()
            for invalid in ("", "sh", "rollback", f"deploy {COMMIT} {DIGEST}", f"auto-check {COMMIT} {DIGEST} {CI};sh"):
                with self.assertRaises(gate.Denied):
                    gate.main(invalid)
            gate.main(f"auto-check {COMMIT} {DIGEST} {CI}")
            execute.assert_not_called()
            self.assertEqual(json.loads(output.call_args.args[0])["uploaded"], False)

    def test_authenticated_deploy_uses_only_existing_receiver(self):
        approved = dict(CLAIMS, aud=CLAIMS["aud"].replace(":check:", ":deploy:"))
        with patch.object(gate, "execute") as execute, patch.object(gate, "enabled", return_value=True), \
                patch.object(gate, "framed_token"), patch.object(gate, "decode_identity", return_value=approved), \
                patch.object(gate, "validate_main_ci") as verify, patch.object(gate.time, "time", return_value=NOW):
            gate.main(f"auto-deploy {COMMIT} {DIGEST} {CI}")
            verify.assert_called_once_with(COMMIT, CI, gate.REPO)
            execute.assert_called_once_with(f"deploy {COMMIT} {DIGEST}")

    def test_frame_does_not_consume_archive(self):
        read_fd, write_fd = os.pipe()
        try:
            os.write(write_fd, b"jwt\n\x1f\x8brest")
            original = os.read
            with patch.object(gate.os, "read", side_effect=lambda fd, n: original(read_fd, n)):
                self.assertEqual(gate.framed_token(), "jwt")
            self.assertEqual(os.read(read_fd, 6), b"\x1f\x8brest")
        finally:
            os.close(read_fd)
            os.close(write_fd)

    def test_independent_ci_refuses_wrong_jobs_stale_main_and_foreign_run(self):
        repo = {"id":gate.REPO_ID, "full_name":gate.REPO, "private":False,
                "name":"gumchord-code", "archived":False, "owner":{"id":gate.OWNER_ID, "login":"ditrois"}}
        run = {"id":int(CI), "workflow_id":client.release.CI_WORKFLOW_ID, "path":".github/workflows/ci.yml",
               "event":"push", "head_branch":"main", "head_sha":COMMIT, "status":"completed", "conclusion":"success",
               "repository":repo, "head_repository":repo, "run_attempt":1}
        job = {"name":"Application tests and build", "run_id":int(CI), "run_attempt":1, "head_sha":COMMIT,
               "status":"completed", "conclusion":"success"}
        def check(ci_run=run, jobs=[job], total=1, latest=COMMIT, identity=repo, name=gate.REPO):
            responses = iter((identity, ci_run, {"jobs":jobs, "total_count":total}, ci_run, {"object":{"sha":latest}}))
            return gate.validate_main_ci(COMMIT, CI, name, lambda _: next(responses))
        check()
        renamed = dict(repo, name="gumchord", full_name="ditrois/gumchord")
        check(dict(run, repository=renamed, head_repository=renamed), identity=renamed, name="ditrois/gumchord")
        for kwargs in ({"ci_run":dict(run, event="pull_request")}, {"jobs":[dict(job, conclusion="skipped")]},
                       {"total":2}, {"latest":"c" * 40}, {"identity":dict(repo, id=1485844407)},
                       {"identity":renamed}, {"identity":dict(repo, private=True)}):
            with self.subTest(kwargs=kwargs), self.assertRaises(gate.Denied):
                check(**kwargs)

    def test_renamed_signed_identity_still_requires_exact_workflow_and_public_id(self):
        name = "ditrois/gumchord"
        new = dict(CLAIMS, repository=name, workflow_ref=name + gate.WORKFLOW_SUFFIX,
                   sub=f"repo:ditrois@{gate.OWNER_ID}/gumchord@{gate.REPO_ID}:environment:{gate.ENVIRONMENT}")
        gate.validate_claims(new, "check", COMMIT, DIGEST, CI, NOW)
        for changes in ({"repository_id":"1485844407"}, {"repository":"ditrois/gumchord-private"},
                        {"workflow_ref":gate.WORKFLOW}, {"repository_visibility":"private"}):
            with self.assertRaises(gate.Denied):
                gate.validate_claims(dict(new, **changes), "check", COMMIT, DIGEST, CI, NOW)

    def test_rsa_signature_must_match_github_key(self):
        try:
            from cryptography.hazmat.primitives import hashes
            from cryptography.hazmat.primitives.asymmetric import padding, rsa
        except ImportError:
            self.skipTest("RSA dependency installed on receiver, not on this test runner")
        b64 = lambda payload: base64.urlsafe_b64encode(payload).decode().rstrip("=")
        private = rsa.generate_private_key(public_exponent=65537, key_size=2048)
        modulus = private.public_key().public_numbers().n
        jwks = {"keys":[{"kid":"test", "kty":"RSA", "alg":"RS256", "n":b64(modulus.to_bytes(256,"big")), "e":"AQAB"}]}
        message = ".".join(b64(json.dumps(doc).encode()) for doc in ({"kid":"test","alg":"RS256"}, CLAIMS))
        signature = b64(private.sign(message.encode(), padding.PKCS1v15(), hashes.SHA256()))
        with patch.object(gate, "read_json", return_value=jwks):
            self.assertEqual(gate.decode_identity(message + "." + signature), CLAIMS)
            changed = message.split(".")[0] + "." + b64(b'{"sha":"wrong"}')
            with self.assertRaises(gate.Denied):
                gate.decode_identity(changed + "." + signature)


class ClientTest(unittest.TestCase):
    def test_oidc_endpoint_only_accepts_https_github_actions_hosts(self):
        self.assertEqual(client.token_request_url("https://pipelinesghubeus12.actions.githubusercontent.com/idtoken", "test:42"),
                         "https://pipelinesghubeus12.actions.githubusercontent.com/idtoken?audience=test%3A42")
        url = "https://token.actions.githubusercontent.com:443/idtoken?api-version=2.0"
        self.assertEqual(client.token_request_url(url, "audience"), url + "&audience=audience")
        for unsafe in ("http://token.actions.githubusercontent.com/idtoken",
                       "https://token.actions.githubusercontent.com.bad.example",
                       "https://token.actions.githubusercontent.com@another.example",
                       "https://another.example/?host=token.actions.githubusercontent.com",
                       "https://token.actions.githubusercontent.com:8080/idtoken",
                       "https://token.actions.githubusercontent.com/idtoken?audience=elsewhere"):
            with self.subTest(endpoint=unsafe), self.assertRaises(client.AutomaticReleaseError):
                client.token_request_url(unsafe, "test:42")

    def test_trigger_must_match_push_run_attempt_and_checkout(self):
        context = {"GITHUB_REPOSITORY":gate.REPO,"GITHUB_REPOSITORY_ID":str(gate.REPO_ID),
                   "GITHUB_EVENT_NAME":"workflow_run","GITHUB_REF":"refs/heads/main","GITHUB_SHA":COMMIT,
                   "GITHUB_RUN_ATTEMPT":"1","GITHUB_WORKFLOW_SHA":COMMIT,"GITHUB_WORKFLOW_REF":gate.WORKFLOW}
        run = {"id":int(CI),"head_sha":COMMIT,"event":"push","head_branch":"main","status":"completed",
               "conclusion":"success","workflow_id":client.release.CI_WORKFLOW_ID,
               "head_repository":{"id":gate.REPO_ID},"run_attempt":2}
        self.assertEqual(client.validate_context(context, COMMIT, CI, {"workflow_run":run}), 2)
        new = dict(context, GITHUB_REPOSITORY="ditrois/gumchord",
                   GITHUB_WORKFLOW_REF="ditrois/gumchord" + gate.WORKFLOW_SUFFIX)
        self.assertEqual(client.validate_context(new, COMMIT, CI, {"workflow_run":run}), 2)
        with self.assertRaises(ValueError):
            client.validate_context(dict(new, GITHUB_REPOSITORY_ID="1485844407"), COMMIT, CI, {"workflow_run":run})
        for key, value in (("head_sha", "9"*40), ("conclusion","failure"), ("event","pull_request"), ("workflow_id",777)):
            changed = copy.deepcopy(run)
            changed[key] = value
            with self.assertRaises(ValueError):
                client.validate_context(context, COMMIT, CI, {"workflow_run":changed})
        with self.assertRaises(ValueError):
            client.validate_context(dict(context, GITHUB_RUN_ATTEMPT="2"), COMMIT, CI, {"workflow_run":run})


if __name__ == "__main__":
    unittest.main()
