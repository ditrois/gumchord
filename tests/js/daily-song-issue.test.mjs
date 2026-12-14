import test from 'node:test';
import assert from 'node:assert/strict';
import {ASSIGNEE, MAX_SONGS, REPOSITORY, catalogueCount, existingIssue, generate, githubCLI, issuePayload, main, songCount, witaDate} from '../../.github/scripts/create-daily-song-issue.mjs';

const now = new Date('2026-12-07T01:00:00Z');
const xml = '<urlset><url><loc>https://gumchord.com/</loc></url><url><loc>https://gumchord.com/chord/test-song</loc></url></urlset>';
const issue = (date = '2026-12-07', state = 'open') => ({
  number: 3, html_url: `https://github.com/${REPOSITORY}/issues/3`,
  state, ...issuePayload(date, 20), assignees: [{login: ASSIGNEE}],
});
test('future artist work carries the safe labelled-reference format and verification boundaries',()=>{
 const {body}=issuePayload('2026-12-08',91);
 for(const instruction of ['Referensi artis yang bisa dibuka','satu sumber per paragraf','deskripsi karya/klaim dan versi','URL HTTP(S)','Tanpa HTML/Markdown','Bedakan kanal, video, katalog, kumpulan tautan dan website','akses keyboard','Jangan mengarang kutipan, kepakaran, izin atau review rekaman'])assert.ok(body.includes(instruction),instruction);
});
test('future batches distinguish chart shapes, capo sound and actual recording evidence',()=>{
 const {body}=issuePayload('2026-12-08',106);
 for(const instruction of ['Dasar kunci bagan, capo dan nada rekaman','musical_key','bukan nada rekaman terverifikasi','C + capo 5 berbunyi F','Tombol −/+ dapat mengembalikan kunci bagan awal','belum diperiksa tetap tidak diketahui','pertahankan bukti/ketidakpastian'])assert.ok(body.includes(instruction),instruction);
});
test('future batches require private read-only publication checks without claiming indexing',()=>{
 const {body}=issuePayload('2026-12-08',110);
 for(const instruction of ['Read-only publication verification','manifest batch privat','storage/seo/','satu Draft, satu Ready dan satu placeholder','checker GET-only','benar-benar terindeks Google','Search Console bertanggal','Jangan kirim indexing otomatis','mengubah status lagu','data traffic/query pemilik'])assert.ok(body.includes(instruction),instruction);
});
test('future batches preserve trustworthy dates instead of inventing freshness',()=>{
 const {body}=issuePayload('2026-12-08',110);
 for(const instruction of ['Tanggal perubahan konten dan lastmod','tanggal rilis, unggah video, impor arsip, views dan review musikal berbeda','Jangan menyegarkan lagu yang tidak berubah','riwayat tidak diketahui tetap tanpa tanggal','jangan memaksa tanggal baru'])assert.ok(body.includes(instruction),instruction);
});
function fakeGithub(issues = []) {
  const calls = [];
  return {calls, listIssues() { calls.push('list'); return issues; },
    checkAssignee() { calls.push('assignee'); },
    createIssue(payload) { calls.push(payload); const created = {...issue(), ...payload, assignees: [{login: ASSIGNEE}]}; issues.push(created); return created; },
  };
}

test('daily keys follow WITA, including the UTC date boundary', () => {
  assert.equal(witaDate(new Date('2026-12-06T15:59:59Z')), '2026-12-06');
  assert.equal(witaDate(new Date('2026-12-06T16:00:00Z')), '2026-12-07');
  assert.equal(witaDate(new Date('2026-12-31T16:00:00Z')), '2027-01-01');
  assert.throws(() => witaDate(new Date('invalid')));
});
test('the issue prepares reviewed Ready songs for the approved scheduler and forbids manual batch publishing', () => {
  const p = issuePayload('2026-12-07', 20);
  assert.deepEqual(p.assignees, ['nyomanjyotisa']);
  assert.match(p.title, /Siapkan hingga 50 lagu Ready to Publish.*2026-12-07/);
  assert.match(p.body, /sitemap memuat \*\*20 lagu terbit\*\*/);
  assert.equal(p.body.match(/^- \[ \] \d{2}\./gm).length, 50);
  for (const text of ['EDITORIAL_RULES.md', 'https://gumchord.com/admin/songs', 'https://gumchord.com/admin/artists', 'https://gumchord.com/sitemap.xml', 'URL baru yang benar-benar terbit', 'Persetujuan jadwal otomatis 8 Desember 2026', 'Status ini tetap privat', 'tidak mengubah atau memublikasikan konten website secara otomatis']) assert.ok(p.body.includes(text), text);
  assert.ok(p.body.includes('Jangan memublikasikan batch secara manual'));
  assert.ok(p.body.includes('https://gumchord.com/admin/publications'));
  assert.equal(MAX_SONGS, 50);
  assert.ok(p.body.includes('50 adalah batas atas, bukan kuota wajib') || p.body.includes('**50 adalah batas atas, bukan kuota wajib.**'));
  for (const policy of ['Jika hanya 12 lagu lolos review, tandai 12 sebagai Ready to Publish', 'lagu yang belum siap tetap sebagai draft', 'Tidak wajib mencapai 50 untuk menutup issue', 'Jika hasilnya nol, catat alasan', 'Hapus slot yang tidak dipakai', 'jangan memparafrase lirik', 'Jangan mengarang nama peninjau', 'Jangan menambah teks sekadar mengejar panjang halaman', 'status penggunaan materi', 'preview, transpose dan autoscroll', 'keterlambatan indeks saja bukan bukti penalti']) assert.ok(p.body.toLowerCase().includes(policy.toLowerCase()), policy);
  assert.ok(!p.body.includes('seluruh 50 chord selesai'));
  assert.ok(!p.body.includes('20 chord baru'));
  assert.ok(!p.body.includes('{{'));
  for (const date of ['2026-02-30', 'not-a-date', '2026-12-07\nmalicious']) assert.throws(() => issuePayload(date, 20));
  for (const count of [-1, 1.5, NaN]) assert.throws(() => issuePayload('2026-12-07', count));
});
test('every future song slot requires editorial evidence and the task carries the richer review policy', () => {
  const {body} = issuePayload('2026-12-08', 70);
  const slots = body.split('\n').filter(line => /^- \[ \] \d{2}\./.test(line));
  assert.equal(slots.length, MAX_SONGS);
  assert.ok(slots.every(line => line.includes('Bukti review cerita/catatan/kredit')));
  for (const requirement of ['Cerita di balik lagu', 'Metadata rilis saja tidak cukup', 'Catatan bermain', 'cara mengecek hasil', 'Kredit lagu', 'sumber primer per lagu', 'Review silang dalam batch', 'mengganti judul/artis/akor', 'tidak ada jumlah kata minimum', 'Jangan menebak nama']) {
    assert.ok(body.includes(requirement), requirement);
  }
});

test('open and closed issues prevent same-day duplicates, even after a title edit', () => {
  for (const state of ['open', 'closed']) {
    const original = {...issue('2026-12-07', state), title: 'Edited title'};
    assert.equal(existingIssue([original], '2026-12-07'), original);
  }
  const titleOnly = {...issue(), body: 'User edited the whole body'};
  assert.equal(existingIssue([titleOnly], '2026-12-07'), titleOnly);
  assert.equal(existingIssue([{...issue(), pull_request: {}}], '2026-12-07'), null);
  assert.equal(existingIssue([issue('2026-12-06')], '2026-12-07'), null);
});

test('legacy daily tasks are recognized after the quota change without rewriting or creating issues', async () => {
  for (const state of ['open', 'closed']) {
    for (const legacy of [
      {...issue('2026-12-07', state), title: 'Edited historical title', body: '<!-- gumchord:daily-publish-20:2026-12-07 -->'},
      {...issue('2026-12-07', state), title: '[Daily Chord] Terbitkan 20 chord baru — 2026-12-07', body: 'Edited historical body'},
      {...issue('2026-12-07', state), title: '[Daily Chord] Review dan terbitkan hingga 50 lagu baru — 2026-12-07', body: 'Edited historical body'},
    ]) {
      assert.equal(existingIssue([legacy], '2026-12-07'), legacy);
      assert.equal(existingIssue([legacy], '2026-12-08'), null);
      const github = fakeGithub([legacy]);
      const result = await generate({now, github, readCatalogue: async () => { throw Error('must skip'); }});
      assert.equal(result.action, 'exists');
      assert.deepEqual(github.calls, ['list']);
      assert.equal(existingIssue([{...legacy, pull_request: {}}], '2026-12-07'), null);
    }
  }
});

test('sitemap counting only accepts distinct canonical published song URLs', () => {
  assert.equal(songCount(xml), 1);
  assert.equal(songCount(xml.replace('</urlset>', '<url><loc>https://gumchord.com/chord/test-song</loc></url></urlset>')), 1);
  for (const text of ['<html>Login</html>', '<urlset></urlset>', '<sitemapindex></sitemapindex>', xml.replace('test-song', 'wrong%2fslug'), xml.replace('https://gumchord.com/chord', 'https://evil.example/chord'), xml.replace('test-song', 'test-song?draft=1')]) assert.throws(() => songCount(text));
});
test('catalogue requests are bounded, do not follow redirects, and reject failures', async () => {
  assert.equal(await catalogueCount(async (url, options) => {
    assert.equal(url, 'https://gumchord.com/sitemap.xml');
    assert.equal(options.redirect, 'error');
    assert.ok(options.signal instanceof AbortSignal);
    return new Response(xml);
  }), 1);
  await assert.rejects(catalogueCount(async () => new Response('Unavailable', {status: 503})), /503/);
  await assert.rejects(catalogueCount(async () => new Response('x'.repeat(1024 * 1024 + 1))), /1 MiB/);
  await assert.rejects(catalogueCount(async () => new Response('<html>Challenge</html>')), /URL set/);
});
test('retired creator can preview but cannot create a parallel issue', async () => {
  const github = fakeGithub(); let reads = 0;
  const result = await generate({now, github, readCatalogue: async () => { reads++; return 20; },dryRun:true});
  assert.equal(result.action, 'preview'); assert.equal(result.publishedCount, 20);
  assert.deepEqual(github.calls, ['list', 'assignee']); assert.equal(reads, 1);
  await assert.rejects(generate({now,github,readCatalogue:async()=>20}),/Retired creator/);
  assert.equal(github.calls.filter(x => typeof x === 'object').length, 0);
});
test('a closed daily task is skipped without altering it or depending on the website', async () => {
  const github = fakeGithub([issue('2026-12-07', 'closed')]);
  assert.equal((await generate({now, github, readCatalogue: async () => { throw Error('unavailable'); }})).action, 'exists');
  assert.deepEqual(github.calls, ['list']);
});
test('a previous unfinished day cannot restart the retired daily creator', async () => {
  const github = fakeGithub([issue('2026-12-06')]);
  await assert.rejects(generate({now, github, readCatalogue: async () => 40}),/Retired creator/);
});
test('dry runs render the complete task but never write', async () => {
  const github = fakeGithub(); const result = await generate({now, github, readCatalogue: async () => 20, dryRun: true});
  assert.equal(result.action, 'preview'); assert.ok(result.payload.body.includes('01. Judul'));
  assert.deepEqual(github.calls, ['list', 'assignee']);
});
test('read or assignment failures cannot result in an unassigned or partial task', async () => {
  for (const step of ['listIssues', 'checkAssignee']) {
    const github = fakeGithub(); github[step] = () => { throw Error(step); };
    await assert.rejects(generate({now, github, readCatalogue: async () => 20,dryRun:true}), new RegExp(step));
    assert.ok(!github.calls.some(x => typeof x === 'object'));
  }
  const github = fakeGithub();
  await assert.rejects(generate({now, github, readCatalogue: async () => { throw Error('sitemap failed'); },dryRun:true}), /sitemap failed/);
  assert.ok(!github.calls.some(x => typeof x === 'object'));
});
test('retired generation never invokes a supplied POST hook', async () => {
  const persisted = []; const github = fakeGithub(persisted); let writes = 0;
  github.createIssue = payload => { writes++; persisted.push({...issue(), ...payload}); throw Error('response lost'); };
  await assert.rejects(generate({now, github, readCatalogue: async () => 20}), /Retired creator/);
  assert.equal(writes, 0);
});
test('unexpected issue responses demand inspection instead of a blind retry', async () => {
  for (const bad of [{...issue(), html_url: 'https://github.com/other/repo/issues/3'}, {...issue(), assignees: []}]) {
    const github = fakeGithub(); github.createIssue = () => bad;
    await assert.rejects(generate({now, github, readCatalogue: async () => 20}), /Retired creator/);
  }
});
test('the retired CLI retains paginated reads but exposes no POST writer', () => {
  const calls = []; const cli = githubCLI((command, args, options) => {
    calls.push({command, args, options});
    if (args[1] === 'repositories/1485844407') return JSON.stringify({
      id: 1485844407, name: 'gumchord-private', full_name: REPOSITORY,
      private: true, archived: false, owner: {login: 'ditrois'},
    });
    if (args.includes('--slurp')) return JSON.stringify([[{...issue('2026-12-06')}], [issue('2026-12-07', 'closed')]]);
    if (args.includes('--silent')) return '';
    return JSON.stringify(issue());
  });
  assert.equal(cli.listIssues().length, 2); cli.checkAssignee();
  assert.equal(cli.createIssue,undefined);
  for (const call of calls) { assert.equal(call.command, 'gh'); assert.equal(call.options.shell, undefined); }
  assert.deepEqual(calls.map(call => call.args[1]), [
    'repositories/1485844407', 'repositories/1485844407/issues?state=all&per_page=100',
    'repositories/1485844407', `repositories/1485844407/assignees/${ASSIGNEE}`,
  ]);
});
test('the preview refuses public tracker metadata before any issue read', () => {
  const calls = [];
  const cli = githubCLI((_, args) => {
    calls.push(args[1]);
    return JSON.stringify({id: 1489463633, full_name: 'ditrois/gumchord', name: 'gumchord',
      private: false, archived: false, owner: {login: 'ditrois'}});
  });
  assert.throws(() => cli.listIssues(), /identity or visibility mismatch/);
  assert.deepEqual(calls, ['repositories/1485844407']);
});
test('forks and non-main refs cannot create production tasks', async () => {
  await assert.rejects(main({GITHUB_REPOSITORY: 'other/repo'}), /Unexpected repository/);
  await assert.rejects(main({GITHUB_REF: 'refs/heads/feature'}), /Only main/);
  await assert.rejects(main({DRY_RUN: 'maybe'}), /Invalid DRY_RUN/);
  await assert.rejects(main({DRY_RUN: 'false'}), /Retired creator/);
});
