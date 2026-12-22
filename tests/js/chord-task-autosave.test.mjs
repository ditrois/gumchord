import test from 'node:test';
import assert from 'node:assert/strict';
import {chordTaskDraftKey, cleanExpiredChordTaskDrafts, initializeChordTaskAutosave, moveChordTaskHistory, readChordTaskDraft, writeChordTaskDraft} from '../../public/assets/chord-task-autosave.mjs';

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
  disabled = false;
  focus() {}
}

class TaskForm extends EventTarget {
  reference = {value: ''};
  raw = {value: '', focus() {}};
  status = new Control();
  restore = new Control();
  clear = new Control();
  undo = new Control();
  redo = new Control();
  dataset = {autosaveUser: '12', autosaveSong: '34', autosaveTask: '56', autosaveRevision: '7'};
  elements = {namedItem: name => name === 'reference_url' ? this.reference : this.raw};
  querySelector = selector => selector.includes('status') ? this.status : selector.includes('restore') ? this.restore : selector.includes('clear') ? this.clear : selector.includes('undo') ? this.undo : this.redo;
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
  assert.deepEqual(reopenedPage, {version: 2, updatedAt: 1000, referenceUrl: 'https://example.test/song', rawChords: '[C]fixture lyrics', history: {snapshots: [{referenceUrl: 'https://example.test/song', rawChords: '[C]fixture lyrics'}], index: 0}});
});

test('v1 autosaved drafts migrate to the history-enabled format', t => {
  const local = storage();
  const context = {userId: 12, songId: 34, taskId: 56, revision: 7};
  const legacyKey = chordTaskDraftKey(context, 1);
  const currentKey = chordTaskDraftKey(context);
  local.setItem(legacyKey, JSON.stringify({version: 1, updatedAt: Date.now(), referenceUrl: 'https://example.test/old', rawChords: 'old saved text'}));
  const {doc} = browser(t, local);
  const form = new TaskForm();
  doc.querySelectorAll = () => [form];
  initializeChordTaskAutosave(doc);
  assert.equal(form.reference.value, 'https://example.test/old');
  assert.equal(form.raw.value, 'old saved text');
  assert.equal(local.has(legacyKey), false);
  assert.equal(readChordTaskDraft(local, currentKey)?.history.snapshots.length, 1);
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

test('undo and redo move through complete form snapshots and a new edit discards redo history', () => {
  let history = {snapshots: [{referenceUrl: '', rawChords: ''}, {referenceUrl: '', rawChords: 'first'}, {referenceUrl: 'https://example.test', rawChords: 'second'}], index: 2};
  let result = moveChordTaskHistory(history, history.snapshots[history.index], 'undo');
  assert.equal(result.current.rawChords, 'first');
  result = moveChordTaskHistory(result.history, result.current, 'redo');
  assert.equal(result.current.referenceUrl, 'https://example.test');
  result = moveChordTaskHistory(result.history, result.current, 'undo');
  result.history.snapshots = result.history.snapshots.slice(0, result.history.index + 1);
  const branch = {referenceUrl: '', rawChords: 'new branch'};
  result.history.snapshots.push(branch);
  result.history.index++;
  assert.equal(moveChordTaskHistory(result.history, branch, 'redo').history.index, result.history.index, 'redo must be unavailable after a new edit');
});

test('form restores a saved draft automatically without clearing it on navigation', async t => {
  const local = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(local, key, {referenceUrl: 'https://example.test/song', rawChords: '[C]saved fixture'});
  const {win, doc} = browser(t, local);
  const form = new TaskForm();
  doc.querySelectorAll = () => [form];
  initializeChordTaskAutosave(doc);
  win.dispatchEvent(new Event('pagehide'));
  assert.equal(readChordTaskDraft(local, key)?.rawChords, '[C]saved fixture', 'closing an untouched page must not replace an existing saved draft');
  assert.equal(form.restore.hidden, true, 'an empty task form should restore without another click');
  assert.equal(form.raw.value, '[C]saved fixture');
  form.raw.value = '[G]updated fixture';
  form.dispatchEvent(new Event('input'));
  await new Promise(resolve => setTimeout(resolve, 450));
  assert.equal(readChordTaskDraft(local, key)?.rawChords, '[G]updated fixture');
  assert.equal(form.undo.disabled, false);
  form.undo.dispatchEvent(new Event('click'));
  assert.equal(form.raw.value, '[C]saved fixture');
  assert.equal(readChordTaskDraft(local, key)?.rawChords, '[C]saved fixture');
  form.redo.dispatchEvent(new Event('click'));
  assert.equal(form.raw.value, '[G]updated fixture');
  assert.equal(readChordTaskDraft(local, key)?.rawChords, '[G]updated fixture');
});

test('saved progress never overwrites text already present in the form', t => {
  const local = storage();
  const key = chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7});
  writeChordTaskDraft(local, key, {referenceUrl: '', rawChords: '[C]saved fixture'});
  const {doc} = browser(t, local);
  const form = new TaskForm();
  form.raw.value = '[G]current form text';
  doc.querySelectorAll = () => [form];
  initializeChordTaskAutosave(doc);
  assert.equal(form.raw.value, '[G]current form text');
  assert.equal(form.restore.hidden, false, 'manual recovery is offered when it would replace existing form text');
});

test('continuous typing is one undo step and new edits discard the redo path', async t => {
  const local = storage();
  const {doc} = browser(t, local);
  const form = new TaskForm();
  doc.querySelectorAll = () => [form];
  initializeChordTaskAutosave(doc);
  const type = () => {
    const event = new Event('input');
    Object.defineProperty(event, 'inputType', {value: 'insertText'});
    form.dispatchEvent(event);
  };
  form.raw.value = 'a';
  type();
  form.raw.value = 'ab';
  type();
  await new Promise(resolve => setTimeout(resolve, 450));
  assert.equal(readChordTaskDraft(local, chordTaskDraftKey({userId: 12, songId: 34, taskId: 56, revision: 7}))?.history.snapshots.length, 2);
  form.undo.dispatchEvent(new Event('click'));
  assert.equal(form.raw.value, '');
  form.redo.dispatchEvent(new Event('click'));
  assert.equal(form.raw.value, 'ab');
  form.undo.dispatchEvent(new Event('click'));
  form.raw.value = 'new branch';
  type();
  assert.equal(form.redo.disabled, true);
});
