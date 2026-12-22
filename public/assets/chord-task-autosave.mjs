const draftVersion = 2;
const legacyDraftVersion = 1;
const draftMaxAge = 30 * 24 * 60 * 60 * 1000;
const historyLimit = 10;
const historyGroupDelay = 900;
const pendingSubmissionKey = 'gumchord.chord-task.pending-submission.v1';
const draftPrefixes = [`gumchord.chord-task.v${draftVersion}.`, `gumchord.chord-task.v${legacyDraftVersion}.`];

export function chordTaskDraftKey({userId, songId, taskId, revision}, version = draftVersion) {
  return `gumchord.chord-task.v${version}.${userId}.${songId}.${taskId}.${revision}`;
}

export function readChordTaskDraft(storage, key, now = Date.now()) {
  try {
    const value = storage.getItem(key);
    if (!value) return null;
    const draft = JSON.parse(value);
    if (![legacyDraftVersion, draftVersion].includes(draft.version) || !Number.isFinite(draft.updatedAt) || now - draft.updatedAt > draftMaxAge || draft.updatedAt > now + 60_000 || typeof draft.referenceUrl !== 'string' || typeof draft.rawChords !== 'string') {
      storage.removeItem(key);
      return null;
    }
    draft.history = normalizedHistory(draft.history, {referenceUrl: draft.referenceUrl, rawChords: draft.rawChords});
    return draft;
  } catch {
    try { storage.removeItem(key); } catch {}
    return null;
  }
}

export function writeChordTaskDraft(storage, key, {referenceUrl, rawChords}, now = Date.now(), history = null) {
  const current = {referenceUrl, rawChords};
  const nextHistory = normalizedHistory(history, current);
  const hasContent = [current, ...nextHistory.snapshots].some(snapshot => snapshot.referenceUrl.trim() || snapshot.rawChords.trim());
  if (!hasContent) {
    storage.removeItem(key);
    return null;
  }
  const draft = {version: draftVersion, updatedAt: now, referenceUrl, rawChords, history: nextHistory};
  storage.setItem(key, JSON.stringify(draft));
  return draft;
}

export function moveChordTaskHistory(history, current, direction) {
  const next = normalizedHistory(history, current);
  if (direction === 'undo' && next.index > 0) next.index--;
  else if (direction === 'redo' && next.index < next.snapshots.length - 1) next.index++;
  return {history: next, current: {...next.snapshots[next.index]}};
}

function normalizedHistory(history, current) {
  if (!history || !Array.isArray(history.snapshots) || history.snapshots.length < 1 || history.snapshots.length > historyLimit + 1 || !Number.isInteger(history.index) || history.index < 0 || history.index >= history.snapshots.length || history.snapshots.some(snapshot => !snapshot || typeof snapshot.referenceUrl !== 'string' || typeof snapshot.rawChords !== 'string')) {
    return {snapshots: [{...current}], index: 0};
  }
  const snapshots = history.snapshots.map(snapshot => ({referenceUrl: snapshot.referenceUrl, rawChords: snapshot.rawChords}));
  const present = snapshots[history.index];
  if (present.referenceUrl !== current.referenceUrl || present.rawChords !== current.rawChords) return {snapshots: [{...current}], index: 0};
  return {snapshots, index: history.index};
}

export function cleanExpiredChordTaskDrafts(storage, now = Date.now()) {
  try {
    for (let index = storage.length - 1; index >= 0; index--) {
      const key = storage.key(index);
      if (key && draftPrefixes.some(prefix => key.startsWith(prefix))) readChordTaskDraft(storage, key, now);
    }
  } catch {}
}

function initializeForm(form) {
  const reference = form.elements.namedItem('reference_url');
  const raw = form.elements.namedItem('raw_chords');
  const status = form.querySelector('[data-autosave-status]');
  const restore = form.querySelector('[data-autosave-restore]');
  const clear = form.querySelector('[data-autosave-clear]');
  const undo = form.querySelector('[data-autosave-undo]');
  const redo = form.querySelector('[data-autosave-redo]');
  const key = chordTaskDraftKey({
    userId: form.dataset.autosaveUser,
    songId: form.dataset.autosaveSong,
    taskId: form.dataset.autosaveTask,
    revision: form.dataset.autosaveRevision,
  });
  let storage;
  let sessionStorage;
  let timer;
  let groupCloseTimer;
  try {
    storage = window.localStorage;
  } catch {
    status.textContent = 'Penyimpanan otomatis tidak tersedia. Simpan isian sebelum menutup halaman.';
    return;
  }
  try { sessionStorage = window.sessionStorage; } catch {}

  const values = () => ({referenceUrl: reference.value, rawChords: raw.value});
  let dirty = false;
  let groupOpen = false;
  let groupField = '';
  let groupTime = 0;
  let history = normalizedHistory(null, values());
  const updateHistoryButtons = () => {
    undo.disabled = history.index === 0;
    redo.disabled = history.index === history.snapshots.length - 1;
  };
  const showSaved = draft => {
    const time = new Date(draft.updatedAt).toLocaleTimeString('id-ID', {hour: '2-digit', minute: '2-digit'});
    status.textContent = `Draf lokal tersimpan di perangkat ini pukul ${time}. Belum dikirim ke server.`;
    restore.hidden = true;
    clear.hidden = false;
  };
  const save = () => {
    clearTimeout(timer);
    try {
      const draft = writeChordTaskDraft(storage, key, values(), Date.now(), history);
      if (draft) showSaved(draft);
      else {
        status.textContent = 'Draf lokal dihapus. Isian belum disimpan.';
        restore.hidden = true;
        clear.hidden = true;
      }
      updateHistoryButtons();
    } catch {
      status.textContent = 'Penyimpanan otomatis gagal. Simpan isian sebelum menutup halaman.';
    }
  };
  let existing = readChordTaskDraft(storage, key);
  if (!existing) {
    const legacyKey = chordTaskDraftKey({
      userId: form.dataset.autosaveUser,
      songId: form.dataset.autosaveSong,
      taskId: form.dataset.autosaveTask,
      revision: form.dataset.autosaveRevision,
    }, legacyDraftVersion);
    existing = readChordTaskDraft(storage, legacyKey);
    if (existing) {
      try {
        writeChordTaskDraft(storage, key, {referenceUrl: existing.referenceUrl, rawChords: existing.rawChords}, existing.updatedAt, existing.history);
        storage.removeItem(legacyKey);
      } catch {}
    }
  }
  if (existing) {
    if (!reference.value && !raw.value) {
      reference.value = existing.referenceUrl;
      raw.value = existing.rawChords;
      history = normalizedHistory(existing.history, values());
      status.textContent = 'Progres lokal dipulihkan otomatis dari perangkat ini. Belum dikirim ke server.';
      restore.hidden = true;
    } else {
      status.textContent = 'Ada progres tersimpan di perangkat ini. Pulihkan jika ingin mengganti isian yang tampil; belum ada yang dikirim ke server.';
      restore.hidden = false;
    }
    clear.hidden = false;
  } else {
    status.textContent = 'Progres disimpan otomatis di perangkat ini dan baru dikirim setelah tombol simpan ditekan.';
    restore.hidden = true;
    clear.hidden = true;
  }
  updateHistoryButtons();

  restore.addEventListener('click', () => {
    const draft = readChordTaskDraft(storage, key);
    if (!draft) {
      status.textContent = 'Draf lokal tidak tersedia lagi.';
      restore.hidden = true;
      clear.hidden = true;
      return;
    }
    reference.value = draft.referenceUrl;
    raw.value = draft.rawChords;
    history = normalizedHistory(draft.history, values());
    dirty = true;
    groupOpen = false;
    showSaved(draft);
    updateHistoryButtons();
    raw.focus();
  });
  clear.addEventListener('click', () => {
    if (!window.confirm('Hapus draf lokal dan kosongkan kedua isian?')) return;
    try { storage.removeItem(key); } catch {}
    try { storage.removeItem(key.replace(`.v${draftVersion}.`, `.v${legacyDraftVersion}.`)); } catch {}
    reference.value = '';
    raw.value = '';
    history = normalizedHistory(null, values());
    dirty = false;
    groupOpen = false;
    status.textContent = 'Draf lokal dihapus. Isian belum disimpan.';
    restore.hidden = true;
    clear.hidden = true;
    updateHistoryButtons();
  });
  undo.addEventListener('click', () => {
    const result = moveChordTaskHistory(history, values(), 'undo');
    if (result.history.index === history.index) return;
    history = result.history;
    reference.value = result.current.referenceUrl;
    raw.value = result.current.rawChords;
    groupOpen = false;
    dirty = true;
    status.textContent = 'Perubahan dibatalkan.';
    save();
  });
  redo.addEventListener('click', () => {
    const result = moveChordTaskHistory(history, values(), 'redo');
    if (result.history.index === history.index) return;
    history = result.history;
    reference.value = result.current.referenceUrl;
    raw.value = result.current.rawChords;
    groupOpen = false;
    dirty = true;
    status.textContent = 'Perubahan dipulihkan kembali.';
    save();
  });
  form.addEventListener('input', event => {
    dirty = true;
    const next = values();
    const current = history.snapshots[history.index];
    if (next.referenceUrl !== current.referenceUrl || next.rawChords !== current.rawChords) {
      const inputType = event.inputType || '';
      const groupable = inputType === '' || inputType === 'insertText' || inputType === 'deleteContentBackward' || inputType === 'deleteContentForward' || inputType === 'insertCompositionText';
      const field = event.target?.name || '';
      const continuesGroup = groupOpen && groupable && field === groupField && Date.now() - groupTime <= historyGroupDelay;
      if (continuesGroup) {
        history.snapshots[history.index] = next;
      } else {
        history.snapshots = history.snapshots.slice(0, history.index + 1);
        history.snapshots.push(next);
        history.index++;
        if (history.snapshots.length > historyLimit + 1) {
          history.snapshots.shift();
          history.index--;
        }
      }
      groupOpen = groupable;
      groupField = field;
      groupTime = Date.now();
    }
    updateHistoryButtons();
    clearTimeout(timer);
    status.textContent = 'Menyimpan progres di perangkat ini…';
    timer = setTimeout(save, 400);
  });
  window.addEventListener('pagehide', () => { if (dirty) save(); });
  document.addEventListener('visibilitychange', () => { if (document.hidden && dirty) save(); });
  const closeHistoryGroup = () => { groupOpen = false; };
  form.addEventListener('focusout', () => { clearTimeout(groupCloseTimer); groupCloseTimer = setTimeout(closeHistoryGroup, 100); });
  form.addEventListener('focusin', () => { clearTimeout(groupCloseTimer); });
  form.addEventListener('submit', () => {
    save();
    try { sessionStorage?.setItem(pendingSubmissionKey, key); } catch {}
  });
}

export function initializeChordTaskAutosave(documentRef = document) {
  try {
    cleanExpiredChordTaskDrafts(window.localStorage);
    const pendingKey = window.sessionStorage.getItem(pendingSubmissionKey);
    const notice = documentRef.querySelector('.notice.success');
    if (pendingKey && notice && /(?:chord dan lirik mentah|referensi chord) tersimpan/i.test(notice.textContent)) {
      window.localStorage.removeItem(pendingKey);
      window.localStorage.removeItem(pendingKey.replace(`.v${draftVersion}.`, `.v${legacyDraftVersion}.`));
      window.sessionStorage.removeItem(pendingSubmissionKey);
    }
  } catch {}
  for (const form of documentRef.querySelectorAll('[data-chord-task-autosave]')) initializeForm(form);
}
