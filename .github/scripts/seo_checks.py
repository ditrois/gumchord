"""Read-only publication checks; Google indexing is a separate observation."""

import argparse
from datetime import datetime, timezone
from email.utils import parsedate_to_datetime
from html.parser import HTMLParser
import json
import os
from pathlib import Path
import re
import time
import urllib.error
import urllib.parse
import urllib.request
import urllib.robotparser
import xml.etree.ElementTree as ET

MAX_BYTES = 4 * 1024 * 1024
MAX_TARGETS = 500
ROLES = ("published", "draft", "ready", "placeholders")


def utc_now():
    return datetime.now(timezone.utc).isoformat()


def origin(value):
    if not isinstance(value, str) or re.search(r"\s|[\x00-\x1f\x7f]", value):
        raise ValueError("Origin must not contain whitespace or control characters")
    parsed = urllib.parse.urlsplit(value)
    if (parsed.scheme != "https" and not (parsed.scheme == "http" and parsed.hostname in ("localhost", "127.0.0.1", "::1"))) or not parsed.hostname or parsed.username or parsed.password or parsed.path not in ("", "/") or parsed.query or parsed.fragment:
        raise ValueError("Use an HTTPS site origin, or an HTTP loopback origin for tests")
    return value.rstrip("/")


def page_url(value, base, prefix):
    if not isinstance(value, str) or not re.fullmatch(re.escape(base + prefix) + r"[a-z0-9]+(?:-[a-z0-9]+)*", value):
        raise ValueError("Targets must be same-origin canonical song URLs without credentials, queries or fragments")
    return value


def validate_manifest(manifest):
    if not isinstance(manifest, dict) or manifest.get("version") != 1 or manifest.get("scope") not in ("batch", "release_sample"):
        raise ValueError("Unsupported manifest version or scope")
    base = origin(manifest["base_url"])
    if not isinstance(manifest.get("captured_at"), str):
        raise ValueError("Manifest needs a capture timestamp")
    captured = datetime.fromisoformat(manifest["captured_at"])
    if captured.tzinfo is None:
        raise ValueError("Manifest capture time must include a timezone")
    seen = set()
    for role in ROLES:
        values = manifest.get(role, [])
        if not isinstance(values, list):
            raise ValueError("Manifest targets must be arrays")
        for value in values:
            page_url(value, base, "/lagu/" if role == "placeholders" else "/chord/")
            if value in seen:
                raise ValueError("Duplicate or conflicting manifest targets")
            seen.add(value)
    if not manifest.get("published") or len(seen) > MAX_TARGETS:
        raise ValueError("A check needs published targets and at most 500 total targets")
    if manifest["scope"] == "batch" and any(not manifest.get(role) for role in ROLES):
        raise ValueError("A complete batch needs a draft, Ready and placeholder probe")
    if manifest["scope"] == "release_sample" and any(manifest.get(role) for role in ROLES[1:]):
        raise ValueError("Release samples contain public URLs only; use a private batch manifest for privacy probes")
    return base


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class Client:
    def __init__(self, base, timeout=10, gap=0.25, budget=300, sleep=time.sleep, clock=time.monotonic):
        self.base = origin(base)
        self.timeout, self.gap = timeout, gap
        self.sleep, self.clock = sleep, clock
        self.deadline = clock() + budget
        self.requests = 0
        self.opener = urllib.request.build_opener(NoRedirect())

    def get(self, url):
        if not url.startswith(self.base + "/") or urllib.parse.urlsplit(url).netloc != urllib.parse.urlsplit(self.base).netloc:
            raise ValueError("Cross-origin requests are forbidden")
        for attempt in range(2):
            if self.clock() + self.timeout + self.gap >= self.deadline or self.requests >= 2 * (MAX_TARGETS + 2):
                raise RuntimeError("Request/time budget exhausted; verification is incomplete")
            self.sleep(self.gap)
            self.requests += 1
            request = urllib.request.Request(url, headers={"User-Agent": "GumChordSEO/1.0", "Accept": "text/html, application/xml, text/plain"}, method="GET")
            try:
                try:
                    response = self.opener.open(request, timeout=self.timeout)
                except urllib.error.HTTPError as error:
                    response = error
                with response:
                    chunks, size = [], 0
                    while True:
                        if self.clock() >= self.deadline:
                            raise RuntimeError("Response exceeded the time budget; verification is incomplete")
                        chunk = response.read(min(65536, MAX_BYTES + 1 - size))
                        if not chunk:
                            break
                        chunks.append(chunk)
                        size += len(chunk)
                        if size > MAX_BYTES:
                            raise RuntimeError("Response exceeds 4 MiB; verification is incomplete")
                    body = b"".join(chunks)
                    status, headers = response.status, response.headers
            except (urllib.error.URLError, TimeoutError, OSError):
                if attempt:
                    raise RuntimeError("GET failed twice; verification is incomplete") from None
                self.sleep(1)
                continue
            if status not in (429, 500, 502, 503, 504):
                return status, headers, body
            if attempt:
                raise RuntimeError("Server remains rate-limited/unavailable; stopped without continuing the crawl")
            delay = 1.0
            retry = headers.get("Retry-After")
            if retry:
                try:
                    delay = float(retry) if retry.isdigit() else max(0, (parsedate_to_datetime(retry) - datetime.now(timezone.utc)).total_seconds())
                except (TypeError, ValueError, OverflowError):
                    raise RuntimeError("Invalid Retry-After; stopped for operator review") from None
            if delay > 30 or self.clock() + delay + self.timeout >= self.deadline:
                raise RuntimeError("Retry-After exceeds this check's budget; stopped rather than retrying early")
            self.sleep(max(1, delay))


def sitemap_urls(body, base):
    if b"<!DOCTYPE" in body.upper() or b"<!ENTITY" in body.upper():
        raise ValueError("DTD/entity declarations are not supported")
    root = ET.fromstring(body)
    if root.tag not in ("urlset", "{http://www.sitemaps.org/schemas/sitemap/0.9}urlset"):
        raise ValueError("Expected one bounded sitemap URL set")
    values = [node.text or "" for node in root.iter() if node.tag in ("loc", "{http://www.sitemaps.org/schemas/sitemap/0.9}loc")]
    if not values or len(values) > 10000 or len(values) != len(set(values)):
        raise ValueError("Empty, oversized or duplicate sitemap entries")
    for value in values:
        parsed = urllib.parse.urlsplit(value)
        if not value.startswith(base + "/") or parsed.netloc != urllib.parse.urlsplit(base).netloc or parsed.query or parsed.fragment or parsed.username or parsed.password or parsed.path.startswith("/lagu/"):
            raise ValueError("Sitemap contains a noncanonical URL or noindex placeholder")
    return set(values)


class Page(HTMLParser):
    VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}

    def __init__(self, body):
        super().__init__(convert_charrefs=True)
        self.canonicals, self.robots, self.stack = [], [], []
        self.main_text = self.heading = self.sheet_text = ""
        self.chords = 0
        self.feed(body.decode("utf-8"))

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        if tag == "link" and "canonical" in attrs.get("rel", "").lower().split():
            self.canonicals.append(attrs.get("href", ""))
        if tag == "meta" and attrs.get("name", "").lower() in ("robots", "googlebot"):
            self.robots.append(attrs.get("content", ""))
        hidden = "hidden" in attrs or attrs.get("aria-hidden") == "true" or bool(re.search(r"display\s*:\s*none|visibility\s*:\s*hidden", attrs.get("style", ""), re.I))
        if tag not in self.VOID:
            self.stack.append((tag, attrs.get("id", ""), hidden))
        if tag == "b" and self.visible_main() and "chord" in attrs.get("class", "").split() and attrs.get("data-original") and any(node[1] == "chord-sheet" for node in self.stack):
            self.chords += 1

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i][0] == tag:
                del self.stack[i:]
                break

    def handle_data(self, text):
        if not self.visible_main():
            return
        self.main_text += text.strip()
        if any(node[0] == "h1" for node in self.stack):
            self.heading += text.strip()
        if any(node[1] == "chord-sheet" for node in self.stack):
            self.sheet_text += text.strip()

    def visible_main(self):
        return any(node[0] == "main" for node in self.stack) and not any(node[2] or node[0] in ("script", "style", "template", "noscript") for node in self.stack)


def noindex(headers, page):
    values = (headers.get_all("X-Robots-Tag", []) if hasattr(headers, "get_all") else [headers.get("X-Robots-Tag", "")]) + page.robots
    return any(re.search(r"\b(noindex|none)\b", value, re.I) for value in values)


def check(manifest, client=None):
    base = validate_manifest(manifest)
    client = client or Client(base)
    report = {"version": 1, "scope": manifest["scope"], "captured_at": manifest["captured_at"], "checked_at": utc_now(), "technical_passed": False, "google_indexing": "not_measured_by_this_checker", "private_boundaries_checked": False, "results": [], "errors": []}
    try:
        status, _, body = client.get(base + "/sitemap.xml")
        if status != 200:
            raise ValueError("Sitemap did not return 200")
        urls = sitemap_urls(body, base)
        status, _, body = client.get(base + "/robots.txt")
        if status != 200:
            raise ValueError("robots.txt could not be checked")
        robots = urllib.robotparser.RobotFileParser()
        robots.parse(body.decode("utf-8").splitlines())
        for role in ROLES:
            for url in manifest.get(role, []):
                status, headers, body = client.get(url)
                issues = []
                page = Page(body)
                if 300 <= status < 400 or headers.get("Location"):
                    issues.append("redirect_requires_review")
                if role == "published":
                    if status != 200:
                        issues.append("published_status_not_200")
                    if "text/html" not in headers.get("Content-Type", "").lower():
                        issues.append("published_response_not_html")
                    if page.canonicals != [url]:
                        issues.append("canonical_missing_duplicate_or_not_self")
                    if noindex(headers, page):
                        issues.append("unexpected_noindex")
                    if not robots.can_fetch("Googlebot", url):
                        issues.append("robots_disallows_googlebot")
                    if not page.main_text or not page.heading or not page.sheet_text or not page.chords:
                        issues.append("initial_song_content_missing")
                    if url not in urls:
                        issues.append("published_url_missing_from_sitemap")
                else:
                    if url in urls:
                        issues.append("unpublished_or_placeholder_url_in_sitemap")
                    if role in ("draft", "ready"):
                        if status not in (404, 410) or page.chords or page.canonicals:
                            issues.append("private_reader_not_proven_inaccessible")
                    elif status != 200 or not noindex(headers, page) or page.chords:
                        issues.append("placeholder_not_proven_noindex_without_chart")
                report["results"].append({"role": role, "url": url, "status": status, "passed": not issues, "issues": issues})
    except (ValueError, RuntimeError, ET.ParseError, UnicodeError) as error:
        report["errors"].append(str(error))
    expected = sum(len(manifest.get(role, [])) for role in ROLES)
    report["private_boundaries_checked"] = manifest["scope"] == "batch" and all(any(row["role"] == role for row in report["results"]) for role in ROLES[1:])
    report["technical_passed"] = not report["errors"] and len(report["results"]) == expected and all(row["passed"] for row in report["results"])
    return report


def save_private(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as output:
        json.dump(value, output, ensure_ascii=False, indent=2)
        output.write("\n")


def load_json(path):
    with open(path, "rb") as source:
        raw = source.read(MAX_BYTES + 1)
    if len(raw) > MAX_BYTES:
        raise ValueError("Manifest exceeds 4 MiB")
    return json.loads(raw)


def capture(base, draft, ready, placeholder, previous=None, client=None):
    base = origin(base)
    client = client or Client(base)
    status, _, body = client.get(base + "/sitemap.xml")
    if status != 200:
        raise ValueError("Cannot capture a failed sitemap")
    urls = sitemap_urls(body, base)
    prior = set()
    if previous:
        validate_manifest(previous)
        if previous["base_url"] != base:
            raise ValueError("Previous snapshot belongs to a different origin")
        prior = set(previous["sitemap_snapshot"])
    manifest = {"version": 1, "scope": "batch", "base_url": base, "captured_at": utc_now(), "published": sorted(url for url in urls - prior if url.startswith(base + "/chord/")), "draft": [draft], "ready": [ready], "placeholders": [placeholder], "sitemap_snapshot": sorted(urls)}
    validate_manifest(manifest)
    return manifest


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    create = commands.add_parser("capture", help="Save a private dated batch manifest; no database or site writes")
    create.add_argument("--base", default="https://gumchord.com")
    for role in ("draft", "ready", "placeholder", "output"):
        create.add_argument("--" + role, required=True)
    create.add_argument("--previous", help="Previous capture; selects only new sitemap song URLs")
    verify = commands.add_parser("check", help="Only GETs the supplied manifest URLs, sitemap and robots.txt")
    verify.add_argument("manifest")
    verify.add_argument("--report", required=True)
    args = parser.parse_args(argv)
    try:
        if args.command == "capture":
            previous = load_json(args.previous) if args.previous else None
            manifest = capture(args.base, args.draft, args.ready, args.placeholder, previous)
            save_private(args.output, manifest)
            print(f"Saved private batch manifest: {len(manifest['published'])} published targets plus three privacy probes. No site changes.")
            return 0
        report = check(load_json(args.manifest))
        save_private(args.report, report)
        print(json.dumps({key: report[key] for key in ("scope", "checked_at", "technical_passed", "google_indexing", "private_boundaries_checked")}))
        print(f"Checked {len(report['results'])} targets. Full results are private; review before sharing.")
        return 0 if report["technical_passed"] else 1
    except (OSError, ValueError, RuntimeError, KeyError) as error:
        print(f"Check not completed: {error}")
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
