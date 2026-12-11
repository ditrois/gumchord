import {execFileSync} from 'node:child_process';
import {readFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {REPOSITORIES, verifiedRepository} from './repository-identity.mjs';

export const REPOSITORY = 'ditrois/gumchord-private';
const TRACKER = `repositories/${REPOSITORIES.issues.id}`;
export const ASSIGNEE = 'nyomanjyotisa';
export const MAX_SONGS = 50;
const SITE = 'https://gumchord.com';
const PREFIX = `[Daily Chord] Siapkan hingga ${MAX_SONGS} lagu Ready to Publish`;
const PREVIOUS_PREFIX = `[Daily Chord] Review dan terbitkan hingga ${MAX_SONGS} lagu baru`;
const LEGACY_PREFIX = '[Daily Chord] Terbitkan 20 chord baru';
const template = readFileSync(new URL('../templates/daily-song-publication.md', import.meta.url), 'utf8');

export function witaDate(now = new Date()) {
  if (!Number.isFinite(now.getTime())) throw new Error('Invalid date');
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Makassar', year: 'numeric', month: '2-digit', day: '2-digit',
  }).formatToParts(now);
  return ['year', 'month', 'day'].map(type => parts.find(part => part.type === type).value).join('-');
}

export function issuePayload(date, publishedCount) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || new Date(date).toISOString().slice(0, 10) !== date) {
    throw new Error('Invalid publication date');
  }
  if (!Number.isSafeInteger(publishedCount) || publishedCount < 0) throw new Error('Invalid catalogue count');
  const marker = `<!-- gumchord:daily-publish:${date} -->`;
  const checklist = Array.from({length: MAX_SONGS}, (_, i) =>
    `- [ ] ${String(i + 1).padStart(2, '0')}. Judul — Artis — URL Studio — Status — Referensi — Bukti review cerita/catatan/kredit`,
  ).join('\n');
  const body = template
    .replaceAll('{{DATE}}', date)
    .replaceAll('{{MAX_SONGS}}', String(MAX_SONGS))
    .replaceAll('{{PUBLISHED_COUNT}}', String(publishedCount))
    .replaceAll('{{SONG_CHECKLIST}}', checklist);
  return {title: `${PREFIX} — ${date}`, body: `${marker}\n\n${body}`, assignees: [ASSIGNEE]};
}

export function existingIssue(issues, date) {
  const markers = [`<!-- gumchord:daily-publish:${date} -->`, `<!-- gumchord:daily-publish-20:${date} -->`];
  const titles = [`${PREFIX} — ${date}`, `${PREVIOUS_PREFIX} — ${date}`, `${LEGACY_PREFIX} — ${date}`];
  return issues.find(issue => !issue.pull_request && (
    markers.some(marker => issue.body?.includes(marker)) || titles.includes(issue.title)
  )) ?? null;
}

export function songCount(xml) {
  if (typeof xml !== 'string' || !xml.includes('<urlset') || !xml.includes('</urlset>')) {
    throw new Error('Sitemap is not a URL set');
  }
  const songs = new Set();
  for (const match of xml.matchAll(/<loc>\s*([^<]+?)\s*<\/loc>/g)) {
    const url = new URL(match[1]);
    if (url.origin !== SITE || url.search || url.hash) throw new Error('Unexpected sitemap URL');
    if (url.pathname.startsWith('/chord/')) {
      if (!/^\/chord\/[a-z0-9]+(?:-[a-z0-9]+)*$/.test(url.pathname)) throw new Error('Invalid song URL');
      songs.add(url.href);
    }
  }
  if (!songs.size) throw new Error('Sitemap has no published songs; check the site before creating a task');
  return songs.size;
}

export async function catalogueCount(request = fetch) {
  const response = await request(`${SITE}/sitemap.xml`, {
    signal: AbortSignal.timeout(15000), redirect: 'error',
    headers: {'User-Agent': 'GumChordDailyIssue/1.0'},
  });
  if (!response.ok) throw new Error(`Sitemap returned HTTP ${response.status}`);
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let bytes = 0, text = '';
  try {
    for (;;) {
      const {done, value} = await reader.read();
      if (done) break;
      bytes += value.byteLength;
      if (bytes > 1024 * 1024) throw new Error('Sitemap exceeds 1 MiB');
      text += decoder.decode(value, {stream: true});
    }
    text += decoder.decode();
  } finally {
    await reader.cancel();
  }
  return songCount(text);
}

export function githubCLI(run = execFileSync) {
  const api = (args, input) => run('gh', ['api', ...args], {
    encoding: 'utf8', input: input === undefined ? undefined : JSON.stringify(input),
    timeout: 45000, maxBuffer: 16 * 1024 * 1024,
  });
  const requirePrivate = () => verifiedRepository('issues', JSON.parse(api([TRACKER])));
  return {
    listIssues() {
      requirePrivate();
      const pages = JSON.parse(api([
        `${TRACKER}/issues?state=all&per_page=100`, '--paginate', '--slurp',
      ]));
      if (!Array.isArray(pages) || pages.some(page => !Array.isArray(page))) throw new Error('Invalid issue list');
      return pages.flat();
    },
    checkAssignee() { requirePrivate(); api([`${TRACKER}/assignees/${ASSIGNEE}`, '--silent']); },
  };
}

export async function generate({now = new Date(), github = githubCLI(), readCatalogue = catalogueCount, dryRun = false} = {}) {
  const date = witaDate(now);
  const found = existingIssue(await github.listIssues(), date);
  if (found) return {action: 'exists', date, number: found.number, url: found.html_url};
  if (!dryRun) throw new Error('Retired creator: use the web chord-tasks:sync workflow; preview only');
  await github.checkAssignee();
  const publishedCount = await readCatalogue();
  const payload = issuePayload(date, publishedCount);
  return {action: 'preview', date, publishedCount, payload};
}

export async function main(env = process.env) {
  if (env.GITHUB_REPOSITORY && ![REPOSITORY, 'ditrois/gumchord', 'ditrois/gumchord-code'].includes(env.GITHUB_REPOSITORY)) throw new Error('Unexpected repository');
  if (env.GITHUB_REF && env.GITHUB_REF !== 'refs/heads/main') throw new Error('Only main may create daily tasks');
  if (env.DRY_RUN && !['true', 'false'].includes(env.DRY_RUN)) throw new Error('Invalid DRY_RUN');
  if (env.DRY_RUN !== 'true') throw new Error('Retired creator: use the web chord-tasks:sync workflow; this script supports preview only');
  const result = await generate({dryRun: env.DRY_RUN === 'true'});
  console.log(JSON.stringify(result, null, 2));
  return result;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
