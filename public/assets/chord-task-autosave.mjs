const draftVersion = 1;
const draftMaxAge = 30 * 24 * 60 * 60 * 1000;
const pendingSubmissionKey = 'gumchord.chord-task.pending-submission.v1';
const draftPrefix = `gumchord.chord-task.v${draftVersion}.`;

export function chordTaskDraftKey({userId, songId, taskId, revision}) {
  return `gumchord.chord-task.v${draftVersion}.${userId}.${songId}.${taskId}.${revision}`;
}

export function readChordTaskDraft(storage, key, now = Date.now()) {
  try {
    const value = storage.getItem(key);
    if (!value) return null;
    const draft = JSON.parse(value);
    if (draft.version !== draftVersion || !Number.isFinite(draft.updatedAt) || now - draft.updatedAt > draftMaxAge || draft.updatedAt > now + 60_000 || typeof draft.referenceUrl !== 'string' || typeof draft.rawChords !== 'string') {
      storage.removeItem(key);
      return null;
    }
    return draft;
  } catch {
    try { storage.removeItem(key); } catch {}
    return null;
  }
}

export function writeChordTaskDraft(storage, key, {referenceUrl, rawChords}, now = Date.now()) {
  const draft = {version: draftVersion, updatedAt: now, referenceUrl, rawChords};
  if (!referenceUrl.trim() && !rawChords.trim()) {
    storage.removeItem(key);
    return null;
  }
  storage.setItem(key, JSON.stringify(draft));
  return draft;
}

export function cleanExpiredChordTaskDrafts(storage, now = Date.now()) {
  try {
    for (let index = storage.length - 1; index >= 0; index--) {
      const key = storage.key(index);
      if (key?.startsWith(draftPrefix)) readChordTaskDraft(storage, key, now);
    }
  } catch {}
}

function initializeForm(form) {
  const reference = form.elements.namedItem('reference_url');
  const raw = form.elements.namedItem('raw_chords');
  const status = form.querySelector('[data-autosave-status]');
  const restore = form.querySelector('[data-autosave-restore]');
  const clear = form.querySelector('[data-autosave-clear]');
  const key = chordTaskDraftKey({
    userId: form.dataset.autosaveUser,
    songId: form.dataset.autosaveSong,
    taskId: form.dataset.autosaveTask,
    revision: form.dataset.autosaveRevision,
  });
  let storage;
  let sessionStorage;
  let timer;
  try {
    storage = window.localStorage;
  } catch {
    status.textContent = 'Penyimpanan otomatis tidak tersedia. Simpan isian sebelum menutup halaman.';
    return;
  }
  try { sessionStorage = window.sessionStorage; } catch {}

  const values = () => ({referenceUrl: reference.value, rawChords: raw.value});
  let dirty = false;
  const showSaved = draft => {
    const time = new Date(draft.updatedAt).toLocaleTimeString('id-ID', {hour: '2-digit', minute: '2-digit'});
    status.textContent = `Draf lokal tersimpan di perangkat ini pukul ${time}. Belum dikirim ke server.`;
    restore.hidden = true;
    clear.hidden = false;
  };
  const save = () => {
    clearTimeout(timer);
    try {
      const draft = writeChordTaskDraft(storage, key, values());
      if (draft) showSaved(draft);
      else {
        status.textContent = 'Draf lokal dihapus. Isian belum disimpan.';
        restore.hidden = true;
        clear.hidden = true;
      }
    } catch {
      status.textContent = 'Penyimpanan otomatis gagal. Simpan isian sebelum menutup halaman.';
    }
  };
  const existing = readChordTaskDraft(storage, key);
  if (existing) {
    if (!reference.value && !raw.value) {
      reference.value = existing.referenceUrl;
      raw.value = existing.rawChords;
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
    dirty = true;
    showSaved(draft);
    raw.focus();
  });
  clear.addEventListener('click', () => {
    if (!window.confirm('Hapus draf lokal dan kosongkan kedua isian?')) return;
    try { storage.removeItem(key); } catch {}
    reference.value = '';
    raw.value = '';
    status.textContent = 'Draf lokal dihapus. Isian belum disimpan.';
    restore.hidden = true;
    clear.hidden = true;
  });
  form.addEventListener('input', () => {
    dirty = true;
    clearTimeout(timer);
    status.textContent = 'Menyimpan progres di perangkat ini…';
    timer = setTimeout(save, 400);
  });
  window.addEventListener('pagehide', () => { if (dirty) save(); });
  document.addEventListener('visibilitychange', () => { if (document.hidden && dirty) save(); });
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
      window.sessionStorage.removeItem(pendingSubmissionKey);
    }
  } catch {}
  for (const form of documentRef.querySelectorAll('[data-chord-task-autosave]')) initializeForm(form);
}
