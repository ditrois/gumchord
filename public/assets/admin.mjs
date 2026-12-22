import {slugify,formSnapshot} from './editor.mjs?v=20261207';
import {initializeChordTaskAutosave} from './chord-task-autosave.mjs?v=20261224-autosave-history';
const $=selector=>document.querySelector(selector);
const source=$('[data-slug-source]'),target=$('[data-slug-target]');
if(source&&target){let manual=target.value!=='';target.addEventListener('input',()=>{manual=true;});source.addEventListener('input',()=>{if(!manual)target.value=slugify(source.value);});}
const password=$('#password');$('#show-password')?.addEventListener('click',event=>{const show=password.type==='password';password.type=show?'text':'password';event.currentTarget.textContent=show?'Sembunyikan':'Tampilkan';event.currentTarget.setAttribute('aria-pressed',String(show));});
const dirtyForm=$('[data-dirty-form]:not([data-chord-task-autosave])');if(dirtyForm){const baseline=formSnapshot(dirtyForm);let submitted=false;dirtyForm.addEventListener('submit',()=>{submitted=true;});window.addEventListener('beforeunload',event=>{if(!submitted&&formSnapshot(dirtyForm)!==baseline){event.preventDefault();event.returnValue='';}});}
initializeChordTaskAutosave();
const editorialNumber = new Intl.NumberFormat('id-ID');
for (const counter of document.querySelectorAll('[data-editorial-field]')) {
  const field = counter.closest('form').elements.namedItem(counter.dataset.editorialField);
  const minimum = editorialNumber.format(Number(counter.dataset.minimum));
  const updateCount = () => {
    const content = field.value.replace(/\r\n/g, '\n').replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '');
    counter.textContent = `${editorialNumber.format(Array.from(content).length)} / ${minimum} karakter sebelum Ready atau terbit pertama kali.`;
  };
  field.addEventListener('input', updateCount);
  updateCount();
}
const editor=$('#song-editor');let controller,timer,sequence=0;
const previewFields = ['title', 'chordpro', 'musical_key', 'capo', 'alternate_capo', 'arrangement_note', 'listening_url', 'listening_start', 'listening_note'];
function previewValues() {
  const fields = editor.elements;
  const integer = name => fields.namedItem(name).value === '' ? null : fields.namedItem(name).valueAsNumber;
  return {
    title: fields.title.value,
    chordpro: fields.chordpro.value,
    musical_key: fields.musical_key.value,
    capo: integer('capo') ?? 0,
    alternate_capo: integer('alternate_capo'),
    arrangement_note: fields.arrangement_note.value,
    listening_url: fields.listening_url.value,
    listening_start: integer('listening_start'),
    listening_note: fields.listening_note.value,
  };
}

async function preview(){
 if(!editor)return;clearTimeout(timer);controller?.abort();controller=new AbortController();const current=++sequence;const status=$('#preview-status');status.textContent='Memuat pratinjau…';
 try{
  const response=await fetch('/admin/chord-preview',{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json','Accept':'application/json','X-CSRF-TOKEN':$('meta[name="csrf-token"]').content},body:JSON.stringify(previewValues()),signal:controller.signal});
  if(!response.ok){if(current===sequence)status.textContent=response.status===401||response.status===419?'Sesi berakhir. Salin perubahan sebelum masuk kembali.':response.status===429?'Terlalu banyak preview. Tunggu sebentar lalu coba lagi.':'Preview belum tersedia. Periksa isian bagan dan panduan.';return;}
  const html=await response.text();if(current!==sequence)return;
  // This fragment is rendered and escaped by our authenticated Go template endpoint.
  $('#preview-content').innerHTML=html;status.textContent='Pratinjau terbaru · belum menyimpan perubahan.';
 }catch(error){if(error.name!=='AbortError'&&current===sequence)status.textContent='Koneksi preview gagal. Isianmu tetap ada di editor.';}
}
if(editor){for(const name of previewFields)editor.elements.namedItem(name).addEventListener('input',()=>{controller?.abort();sequence++;clearTimeout(timer);$('#preview-status').textContent='Ada perubahan. Menyiapkan pratinjau…';timer=setTimeout(preview,450);});$('#refresh-preview').addEventListener('click',preview);editor.addEventListener('submit',()=>{clearTimeout(timer);controller?.abort();sequence++;});preview();}
