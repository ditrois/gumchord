import test from 'node:test';
import assert from 'node:assert/strict';
import {chordTaskDraftKey, cleanExpiredChordTaskDrafts, initializeChordTaskAutosave, readChordTaskDraft, writeChordTaskDraft} from '../../public/assets/chord-task-autosave.mjs';

function storage() {
  const values = new Map();
  return {
    getItem: key => values.get(key) ?? null,
    setItem: (key, value) => values.set(key, value),
    removeItem: key => values.delete(key),
    has: key => values.has(key),
    get length() { return values.size; },
    key: index => [...values.keys()][index] ?? null,
  };
}

class Control extends EventTarget {
  hidden = true;
  textContent = '';
  focus() {}
}

class TaskForm extends EventTarget {
  reference = {value: ''};
  raw = {value: '', focus() {}};
  status = new Control();
  restore = new Control();
  clear = new Control();
  dataset = {autosaveUser: '12', autosaveSong: '34', autosaveTask: '56', autosaveRevision: '7'};
  elements = {namedItem: name => name === 'reference_url' ? this.reference : this.raw};
  querySelector = selector => selector.includes('status') ? this.status : selector.includes('restore') ? this.restore : this.clear;
}

function browser(t, draftStorage) {
  const session = storage();
  const win = Object.assign(new EventTarget(), {localStorage: draftStorage, sessionStorage: session, confirm: () => true});
  const doc = Object.assign(new EventTarget(), {hidden: false, querySelector: () => null, querySelectorAll: () => []});
  const oldWindow = Object.getOwnPropertyDescriptor(globalThis, 'window');
  const oldDocument = Object.getOwnPropertyDescriptor(globalThis, 'document');
  Object.defineProperty(globalThis, 'window', {configurable: true, value: win});
  Object.defineProperty(globalThis, 'document', {configurable: true, value: doc});
  t.after(() => {
    if (oldWindow) Object.defineProperty(globalThis, 'window', oldWindow); else delete globalThis.window;
    if (oldDocument) Object.defineProperty(globalThis, 'document', oldDocument); else delete globalThis.document;
  });
  return {win, doc};
}

test('draft keys isolate contributor, song, task and revision', () => {
  const base = {userId: 12, songId: 34, taskId: 56, revision: 7};
  const key = chordTaskDraftKey(base);
  for (const change of [{userId: 13}, {songId: 35}, {taskId: 57}, {revision: 8}]) {
    assert.notEqual(chordTaskDraftKey({...base, ...change}), key);
  }
});

test('reference and raw text survive a browser reload in local storage', () => {
  const firstPage = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(firstPage, key, {referenceUrl: 'https://example.test/song', rawChords: '[C]fixture lyrics'}, 1000);
  const reopenedPage = readChordTaskDraft(firstPage, key, 2000);
  assert.deepEqual(reopenedPage, {version: 1, updatedAt: 1000, referenceUrl: 'https://example.test/song', rawChords: '[C]fixture lyrics'});
});

test('blank progress removes the local draft', () => {
  const local = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(local, key, {referenceUrl: '', rawChords: 'fixture'});
  writeChordTaskDraft(local, key, {referenceUrl: ' \n', rawChords: ' \n'});
  assert.equal(local.has(key), false);
});

test('expired or invalid drafts are removed rather than restored', () => {
  const local = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(local, key, {referenceUrl: '', rawChords: 'old fixture'}, 1);
  assert.equal(readChordTaskDraft(local, key, 31 * 24 * 60 * 60 * 1000), null);
  local.setItem(key, '{invalid');
  assert.equal(readChordTaskDraft(local, key), null);
  assert.equal(local.has(key), false);
});

test('expired progress from old task revisions is cleaned up on page load', () => {
  const local = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(local, key, {referenceUrl: '', rawChords: 'old fixture'}, 1);
  cleanExpiredChordTaskDrafts(local, 31 * 24 * 60 * 60 * 1000);
  assert.equal(local.has(key), false);
});

test('form recovers the same device draft after navigation without clearing an untouched draft', async t => {
  const local = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(local, key, {referenceUrl: 'https://example.test/song', rawChords: '[C]saved fixture'});
  const {win, doc} = browser(t, local);
  const form = new TaskForm();
  doc.querySelectorAll = () => [form];
  initializeChordTaskAutosave(doc);
  win.dispatchEvent(new Event('pagehide'));
  assert.equal(readChordTaskDraft(local, key)?.rawChords, '[C]saved fixture', 'closing an untouched page must not replace an existing saved draft');
  assert.equal(form.restore.hidden, false);
  form.restore.dispatchEvent(new Event('click'));
  assert.equal(form.raw.value, '[C]saved fixture');
  form.raw.value = '[G]updated fixture';
  form.dispatchEvent(new Event('input'));
  await new Promise(resolve => setTimeout(resolve, 450));
  assert.equal(readChordTaskDraft(local, key)?.rawChords, '[G]updated fixture');
});
