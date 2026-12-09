from contextlib import redirect_stdout
from datetime import datetime, timedelta, timezone
from email.message import Message
from email.utils import format_datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import Mock, patch

spec = importlib.util.spec_from_file_location("seo_checks", Path(__file__).with_name("seo_checks.py"))
seo = importlib.util.module_from_spec(spec)
spec.loader.exec_module(seo)
BASE = "https://gumchord.com"


def manifest(base=BASE):
    return {"version": 1, "scope": "batch", "base_url": base, "captured_at": "2026-12-08T14:00:00+00:00", "published": [base + "/chord/original-song"], "draft": [base + "/chord/private-draft"], "ready": [base + "/chord/private-ready"], "placeholders": [base + "/lagu/original-placeholder"]}


def sitemap(urls):
    return ('<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">' + ''.join('<url><loc>' + url + '</loc></url>' for url in urls) + '</urlset>').encode()


def song_page(url):
    return ('<!doctype html><html><head><link rel="canonical" href="' + url + '"></head><body><main><h1>Original song</h1><div id="chord-sheet"><b class="chord" data-original="C">C</b>Original practice line</div></main></body></html>').encode()


class FixtureClient:
    def __init__(self, base=BASE):
        self.calls = []
        self.responses = {
            base + "/sitemap.xml": (200, {}, sitemap([base + "/", base + "/chord/original-song"])),
            base + "/robots.txt": (200, {}, b"User-agent: *\nAllow: /\nDisallow: /admin\nUser-agent: Google-Extended\nDisallow: /\n"),
            base + "/chord/original-song": (200, {"Content-Type": "text/html; charset=utf-8"}, song_page(base + "/chord/original-song")),
            base + "/chord/private-draft": (404, {}, b"<main><h1>Not found</h1></main>"),
            base + "/chord/private-ready": (410, {}, b"<main><h1>Not found</h1></main>"),
            base + "/lagu/original-placeholder": (200, {"X-Robots-Tag": "noindex, follow"}, b"<main><h1>Original placeholder</h1>Chord unavailable</main>"),
        }

    def get(self, url):
        self.calls.append(url)
        return self.responses[url]


class PublicationTests(unittest.TestCase):
    def test_full_batch_passes_without_claiming_google_indexing(self):
        client = FixtureClient()
        report = seo.check(manifest(), client)
        self.assertTrue(report["technical_passed"])
        self.assertTrue(report["private_boundaries_checked"])
        self.assertEqual(report["google_indexing"], "not_measured_by_this_checker")
        self.assertEqual(len(client.calls), 6)
        self.assertEqual(len(report["results"]), 4)

    def test_release_sample_does_not_claim_private_coverage(self):
        sample = manifest()
        sample["scope"] = "release_sample"
        for role in seo.ROLES[1:]:
            sample[role] = []
        report = seo.check(sample, FixtureClient())
        self.assertTrue(report["technical_passed"])
        self.assertFalse(report["private_boundaries_checked"])

    def test_repeated_robot_headers_cannot_hide_noindex(self):
        headers = Message()
        headers.add_header('Content-Type', 'text/html')
        headers.add_header('X-Robots-Tag', 'index, follow')
        headers.add_header('X-Robots-Tag', 'googlebot: noindex')
        client = FixtureClient()
        url = manifest()['published'][0]
        client.responses[url] = (200, headers, song_page(url))
        report = seo.check(manifest(), client)
        self.assertFalse(report['technical_passed'])
        self.assertIn('unexpected_noindex', report['results'][0]['issues'])

    def test_canonical_indexability_and_initial_content_failures(self):
        url = BASE + "/chord/original-song"
        valid = song_page(url)
        cases = [
            ({}, valid.replace(b'<link rel="canonical" href="' + url.encode() + b'">', b''), "canonical_missing_duplicate_or_not_self"),
            ({}, valid.replace(b'</head>', b'<link rel="canonical" href="' + url.encode() + b'"></head>'), "canonical_missing_duplicate_or_not_self"),
            ({}, valid.replace(url.encode(), b'https://other.test/chord/original-song'), "canonical_missing_duplicate_or_not_self"),
            ({}, valid.replace(url.encode(), b'/chord/original-song'), "canonical_missing_duplicate_or_not_self"),
            ({"X-Robots-Tag": "Googlebot: noindex"}, valid, "unexpected_noindex"),
            ({}, valid.replace(b'</head>', b'<meta name="robots" content="none"></head>'), "unexpected_noindex"),
            ({}, valid.replace(b'</head>', b'<meta name="googlebot" content="noindex,follow"></head>'), "unexpected_noindex"),
            ({}, valid.replace(b'<div id="chord-sheet">', b'<div hidden id="chord-sheet">'), "initial_song_content_missing"),
            ({}, valid.replace(b'<div id="chord-sheet">', b'<template id="chord-sheet">').replace(b'</div>', b'</template>'), "initial_song_content_missing"),
            ({}, valid.replace(b'<main>', b'<main><script type="text/plain">').replace(b'</main>', b'</script></main>'), "initial_song_content_missing"),
            ({"Location": "https://other.test/"}, valid, "redirect_requires_review"),
        ]
        for headers, body, expected in cases:
            with self.subTest(expected=expected, body=body):
                client = FixtureClient()
                client.responses[url] = (200, {"Content-Type": "text/html", **headers}, body)
                report = seo.check(manifest(), client)
                self.assertFalse(report["technical_passed"])
                self.assertIn(expected, report["results"][0]["issues"])

    def test_missing_sitemap_and_robots_block_are_distinct_failures(self):
        client = FixtureClient()
        client.responses[BASE + "/sitemap.xml"] = (200, {}, sitemap([BASE + "/"]))
        client.responses[BASE + "/robots.txt"] = (200, {}, b"User-agent: Googlebot\nDisallow: /chord/\n")
        issues = seo.check(manifest(), client)["results"][0]["issues"]
        self.assertIn("published_url_missing_from_sitemap", issues)
        self.assertIn("robots_disallows_googlebot", issues)

    def test_private_leak_and_placeholder_noindex_are_checked_separately(self):
        for role in ("draft", "ready", "placeholders"):
            client = FixtureClient()
            url = manifest()[role][0]
            client.responses[url] = (200, {"Content-Type": "text/html"}, song_page(url))
            report = seo.check(manifest(), client)
            row = next(row for row in report["results"] if row["role"] == role)
            self.assertFalse(row["passed"])
            self.assertFalse(report["technical_passed"])
        client = FixtureClient()
        client.responses[BASE + "/sitemap.xml"] = (200, {}, sitemap([BASE + "/", *manifest()["published"], *manifest()["ready"]]))
        row = next(row for row in seo.check(manifest(), client)["results"] if row["role"] == "ready")
        self.assertIn("unpublished_or_placeholder_url_in_sitemap", row["issues"])

    def test_malformed_or_unsafe_sitemaps_cannot_pass(self):
        for body in [b'<sitemapindex/>', b'<urlset>', b'<!DOCTYPE x [<!ENTITY y "z">]><urlset/>', sitemap([BASE + "/lagu/placeholder"]), sitemap(['https://evil.test/song']), sitemap([BASE + '/?tracking=1']), sitemap([BASE + '/', BASE + '/'])]:
            with self.subTest(body=body):
                client = FixtureClient()
                client.responses[BASE + "/sitemap.xml"] = (200, {}, body)
                report = seo.check(manifest(), client)
                self.assertFalse(report["technical_passed"])
                self.assertFalse(report["private_boundaries_checked"])
                self.assertTrue(report["errors"])

    def test_validation_rejects_conflicts_off_origin_and_excess_targets_before_requests(self):
        for change in [{"published": ['https://evil.test/chord/test']}, {"published": [BASE + '/chord/a?token=secret']}, {"ready": manifest()['draft']}, {"draft": []}, {"captured_at": '2026-12-08'}, {"published": [BASE + '/chord/a'] * 501}]:
            client = FixtureClient()
            value = {**manifest(), **change}
            with self.subTest(change=change), self.assertRaises(ValueError):
                seo.check(value, client)
            self.assertEqual(client.calls, [])
        with self.assertRaises(ValueError):
            seo.origin('https://gumchord.com\n')

    def test_capture_tracks_new_public_urls_without_inventing_a_new_batch(self):
        client = FixtureClient()
        targets = manifest()
        args = (BASE, targets['draft'][0], targets['ready'][0], targets['placeholders'][0])
        previous = seo.capture(*args, client=client)
        self.assertEqual(previous['published'], targets['published'])
        with self.assertRaises(ValueError):
            seo.capture(*args, previous=previous, client=client)
        client.responses[BASE + '/sitemap.xml'] = (200, {}, sitemap([BASE + '/', *targets['published'], BASE + '/chord/new-song']))
        current = seo.capture(*args, previous=previous, client=client)
        self.assertEqual(current['published'], [BASE + '/chord/new-song'])
        self.assertIn(BASE + '/chord/original-song', current['sitemap_snapshot'])

    def test_private_evidence_is_mode_600_and_never_overwritten(self):
        with tempfile.TemporaryDirectory() as root:
            path = Path(root) / 'private' / 'manifest.json'
            seo.save_private(path, manifest())
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            with self.assertRaises(FileExistsError):
                seo.save_private(path, {})
            self.assertEqual(json.loads(path.read_text()), manifest())

    def test_cli_summary_keeps_private_probe_urls_out_of_console_logs(self):
        with tempfile.TemporaryDirectory() as root:
            path, output = Path(root) / 'manifest.json', Path(root) / 'report.json'
            path.write_text(json.dumps(manifest()))
            stdout = io.StringIO()
            with patch.object(seo, 'Client', return_value=FixtureClient()), redirect_stdout(stdout):
                code = seo.main(['check', str(path), '--report', str(output)])
            self.assertEqual(code, 0)
            self.assertNotIn('private-draft', stdout.getvalue())
            self.assertNotIn('private-ready', stdout.getvalue())
            self.assertTrue(json.loads(output.read_text())['technical_passed'])
            self.assertEqual(output.stat().st_mode & 0o777, 0o600)

    def test_incomplete_network_check_is_not_a_success_or_private_coverage(self):
        client = FixtureClient()
        client.get = Mock(side_effect=RuntimeError('GET failed twice; verification is incomplete'))
        report = seo.check(manifest(), client)
        self.assertFalse(report['technical_passed'])
        self.assertFalse(report['private_boundaries_checked'])
        self.assertEqual(report['results'], [])
        self.assertTrue(report['errors'])


class NetworkTests(unittest.TestCase):
    def client(self, responses):
        sleeps = []
        client = seo.Client(BASE, sleep=sleeps.append)
        def response(status, headers, body):
            result = io.BytesIO(body)
            result.status = status
            result.headers = headers
            return result
        client.opener.open = Mock(side_effect=[response(*item) for item in responses])
        return client, sleeps

    def test_retry_after_is_honored_once_and_only_gets_are_sent(self):
        client, sleeps = self.client([(429, {'Retry-After': '2'}, b'limited'), (200, {}, b'ok')])
        self.assertEqual(client.get(BASE + '/robots.txt')[0], 200)
        self.assertIn(2, sleeps)
        self.assertEqual(client.requests, 2)
        for call in client.opener.open.call_args_list:
            request = call.args[0]
            self.assertEqual(request.get_method(), 'GET')
            self.assertIsNone(request.data)
            self.assertIsNone(request.get_header('Authorization'))
            self.assertIsNone(request.get_header('Cookie'))

    def test_absent_retry_after_uses_backoff_but_repeated_503_stops(self):
        client, sleeps = self.client([(503, {}, b'busy'), (503, {}, b'busy')])
        with self.assertRaisesRegex(RuntimeError, 'stopped'):
            client.get(BASE + '/robots.txt')
        self.assertIn(1, sleeps)
        self.assertEqual(client.requests, 2)

    def test_long_or_invalid_retry_after_does_not_retry_early(self):
        for value in ['120', 'invalid', format_datetime(datetime.now(timezone.utc) + timedelta(hours=1))]:
            client, _ = self.client([(429, {'Retry-After': value}, b'limited')])
            with self.subTest(value=value), self.assertRaises(RuntimeError):
                client.get(BASE + '/robots.txt')
            self.assertEqual(client.requests, 1)

    def test_size_deadline_and_cross_origin_bounds(self):
        client, _ = self.client([(200, {}, b'x' * (seo.MAX_BYTES + 1))])
        with self.assertRaisesRegex(RuntimeError, '4 MiB'):
            client.get(BASE + '/robots.txt')
        with self.assertRaises(ValueError):
            client.get('https://evil.test/robots.txt')
        client, _ = self.client([])
        client.deadline = client.clock()
        with self.assertRaisesRegex(RuntimeError, 'budget'):
            client.get(BASE + '/robots.txt')
        self.assertEqual(client.requests, 0)

    def test_real_http_redirect_is_not_followed(self):
        requests = []
        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                requests.append(self.path)
                self.send_response(302)
                self.send_header('Location', '/must-not-follow')
                self.end_headers()
            def log_message(self, *args):
                pass
        server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            base = f'http://127.0.0.1:{server.server_port}'
            self.assertEqual(seo.Client(base, gap=0).get(base + '/redirect')[0], 302)
            self.assertEqual(requests, ['/redirect'])
        finally:
            server.shutdown()
            server.server_close()
            thread.join(timeout=2)


if __name__ == '__main__':
    unittest.main()
