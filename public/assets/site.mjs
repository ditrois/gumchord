import './copy.mjs?v=20261208-inspection';
import {transposeChord, transposeText} from './chords.mjs?v=20261207';
const $ = selector => document.querySelector(selector);
const store = {
 get(key,fallback) { try {return JSON.parse(localStorage.getItem(key)) ?? fallback;} catch {return fallback;} },
 set(key,value) {try {localStorage.setItem(key,JSON.stringify(value));return true;} catch {return false;} }
};
function notify(message) {const el=$('#toast');el.textContent=message;el.classList.add('visible');setTimeout(()=>el.classList.remove('visible'),2400);}
const themeButton=$('.theme-toggle');
function theme(dark){document.documentElement.dataset.theme=dark?'dark':'light';themeButton?.setAttribute('aria-pressed',String(dark));themeButton?.setAttribute('aria-label',dark?'Aktifkan mode terang':'Aktifkan mode gelap');}
theme(document.documentElement.dataset.theme==='dark');
themeButton?.addEventListener('click',()=>{const dark=document.documentElement.dataset.theme!=='dark';theme(dark);store.set('gumchord:dark',dark);});
const savedKey='gumchord:saved';
const readSaved=()=>{const data=store.get(savedKey,[]);return Array.isArray(data)?data.filter(s=>s&&typeof s.slug==='string'&&/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(s.slug)&&typeof s.title==='string'&&typeof s.artist==='string').slice(0,500):[];};
const save=$('.save-song');
function refreshSave(){if(!save)return;const active=readSaved().some(s=>s.slug===save.dataset.slug);save.setAttribute('aria-pressed',String(active));save.textContent=active?'♥ Tersimpan':'♡ Simpan chord';}
refreshSave();
save?.addEventListener('click',()=>{let all=readSaved();const slug=save.dataset.slug;if(all.some(s=>s.slug===slug)){all=all.filter(s=>s.slug!==slug);}else{all.unshift({slug,title:save.dataset.title,artist:save.dataset.artist});}const ok=store.set(savedKey,all.slice(0,500));refreshSave();notify(ok?'Favorit diperbarui.':'Browser tidak mengizinkan penyimpanan favorit.');});
const savedList=$('#saved-songs');
if(savedList){const songs=readSaved();if(!songs.length){const empty=document.createElement('div');empty.className='empty-state';const title=document.createElement('h2');title.textContent='Belum ada chord tersimpan.';const text=document.createElement('p');text.textContent='Buka lagu dan tekan Simpan chord untuk menambahkannya di sini.';const link=document.createElement('a');link.className='button';link.href='/chord';link.textContent='Jelajahi chord ↗';empty.append(title,text,link);savedList.append(empty);}for(const song of songs){const card=document.createElement('article');card.className='saved-song';const link=document.createElement('a');link.className='song-card';link.href='/chord/'+song.slug;const title=document.createElement('span');title.className='song-title';title.textContent=song.title;const artist=document.createElement('span');artist.className='artist-name';artist.textContent=song.artist;const separator=document.createElement('span');separator.setAttribute('aria-hidden','true');separator.textContent=' - ';link.append(artist,separator,title);const remove=document.createElement('button');remove.className='reset-button';remove.textContent='Hapus dari favorit';remove.addEventListener('click',()=>{if(store.set(savedKey,readSaved().filter(s=>s.slug!==song.slug))){location.reload();}else{notify('Favorit tidak dapat diperbarui.');}});card.append(link,remove);savedList.append(card);}}
let steps=0;
function updateChords(){document.querySelectorAll('.chord[data-original]').forEach(el=>{el.textContent=transposeChord(el.dataset.original,steps);});const key=$('#key-output');if(key)key.textContent=transposeChord(key.dataset.original,steps);}
document.querySelectorAll('[data-transpose]').forEach(el=>el.addEventListener('click',()=>{steps+=Number(el.dataset.transpose);updateChords();}));
const font=$('#font-size');if(font){font.value=String(Math.max(14,Math.min(26,Number(store.get('gumchord:font',16))||16)));const update=()=>{$('#chord-sheet').style.fontSize=font.value+'px';store.set('gumchord:font',Number(font.value));};update();font.addEventListener('input',update);}
const speed=$('#scroll-speed'),speedOutput=$('#scroll-speed-output');
function scrollSpeedValue(){const value=Number(speed?.value);return Number.isFinite(value)&&value>0?Math.max(5,Math.min(100,value)):20;}
function updateSpeed(){if(speedOutput&&speed)speedOutput.textContent=(scrollSpeedValue()/100).toFixed(2).replace(/0$/,'');}
document.querySelectorAll('[data-scroll-speed]').forEach(button=>button.addEventListener('click',()=>{if(!speed)return;speed.value=String(Math.max(5,Math.min(100,scrollSpeedValue()+Number(button.dataset.scrollSpeed)*5)));updateSpeed();}));
updateSpeed();
let scrolling=false,frame=0,lastTime=0,position=0,appliedY=0,touching=false;
const scrollButton=$('#autoscroll');
function stopScroll(){scrolling=false;touching=false;cancelAnimationFrame(frame);if(scrollButton){scrollButton.setAttribute('aria-pressed','false');scrollButton.textContent='▶︎ Autoscroll';}}
function tick(time){
 if(!scrolling)return;
 if(touching||window.scrollY!==appliedY){position=appliedY=window.scrollY;lastTime=0;frame=requestAnimationFrame(tick);return;}
 const elapsed=lastTime?Math.min(time-lastTime,100):0;lastTime=time;
 // Keep the familiar labels; 0.2 now moves at the former 0.1 pace (10px/s).
 position+=scrollSpeedValue()/2*elapsed/1000;
 window.scrollTo({top:position,behavior:'instant'});appliedY=window.scrollY;
 const reader=$('#reader');
 if(window.innerHeight+window.scrollY>=document.documentElement.scrollHeight-2||(reader&&window.scrollY>=reader.offsetTop+reader.offsetHeight-180)){stopScroll();return;}
 frame=requestAnimationFrame(tick);
}
scrollButton?.addEventListener('click',()=>{if(scrolling){stopScroll();return;}scrolling=true;position=appliedY=window.scrollY;lastTime=0;scrollButton.setAttribute('aria-pressed','true');scrollButton.textContent='Ⅱ Jeda autoscroll';frame=requestAnimationFrame(tick);});
$('#song-map')?.addEventListener('click', event => {
 if (event.target.closest('a[href^="#bagian-lagu-"]')) stopScroll();
});
document.addEventListener('visibilitychange',()=>{if(document.hidden)stopScroll();});
window.addEventListener('touchstart',()=>{touching=true;},{passive:true});
for(const name of ['touchend','touchcancel'])window.addEventListener(name,event=>{touching=event.touches?.length>0;},{passive:true});
window.addEventListener('keydown',event=>{if(event.key==='Escape')stopScroll();});
const readerSettings=$('#reader-settings');
$('#reader-settings-open')?.addEventListener('click',()=>{stopScroll();readerSettings?.showModal();});
$('#reader-settings-close')?.addEventListener('click',()=>readerSettings?.close());
readerSettings?.addEventListener('click',event=>{if(event.target===readerSettings){const box=readerSettings.getBoundingClientRect();if(event.clientX<box.left||event.clientX>box.right||event.clientY<box.top||event.clientY>box.bottom)readerSettings.close();}});
$('#print-song')?.addEventListener('click',()=>{stopScroll();readerSettings?.close();window.print();});

const keepScreenAwake = $('#keep-screen-awake');
if (keepScreenAwake) {
 const status = $('#wake-lock-status');
 const preference = 'gumchord:keep-screen-awake';
 const wakeLock = navigator.wakeLock;
 let lock;
 let requesting = false;
 let retryWhenSettled = false;
 let pageActive = true;

 const shouldStayAwake = () => keepScreenAwake.checked && pageActive && !document.hidden;
 const updateStatus = () => {
  if (!wakeLock) status.textContent = 'Browser ini tidak mendukung fitur layar tetap menyala.';
  else if (!keepScreenAwake.checked) status.textContent = 'Layar mengikuti pengaturan perangkat.';
  else if (lock && !lock.released) status.textContent = 'Layar tetap menyala selama halaman ini terlihat.';
  else if (requesting) status.textContent = 'Mengaktifkan layar tetap menyala…';
  else status.textContent = 'Layar mengikuti pengaturan perangkat. Ketuk halaman untuk mencoba lagi.';
 };

 async function syncWakeLock() {
  if (!shouldStayAwake()) {
   const previous = lock;
   lock = undefined;
   updateStatus();
   if (previous && !previous.released) await previous.release();
   return;
  }
  if (lock && !lock.released) return;
  if (requesting) {
   retryWhenSettled = true;
   return;
  }

  requesting = true;
  updateStatus();
  try {
   const next = await wakeLock.request('screen');
   if (!shouldStayAwake()) {
    await next.release();
    return;
   }
   lock = next;
   next.addEventListener('release', () => {
    if (lock === next) {
     lock = undefined;
     updateStatus();
    }
   }, {once: true});
  } catch {
   // Browsers can deny this request, for example in low-power mode.
  } finally {
   requesting = false;
   updateStatus();
   if (retryWhenSettled) {
    retryWhenSettled = false;
    syncWakeLock();
   }
  }
 }

 keepScreenAwake.disabled = !wakeLock;
 keepScreenAwake.checked = !!wakeLock && store.get(preference, true) !== false;
 $('#reader-wake-lock').hidden = false;
 updateStatus();
 if (wakeLock) {
  // Safari can require a direct user gesture after a load or a tab switch.
  // The preference itself is handled by the checkbox's change event.
  function retryOnInteraction(event) {
   if (!event.isTrusted || !shouldStayAwake()) return;
   if (event.target === keepScreenAwake || event.target.closest?.('label')?.control === keepScreenAwake) return;
   if (requesting && !navigator.userActivation?.isActive) return;
   syncWakeLock();
  }

  document.addEventListener('pointerup', retryOnInteraction, {capture: true, passive: true});
  document.addEventListener('click', retryOnInteraction, {capture: true, passive: true});
  keepScreenAwake.addEventListener('change', () => {
   store.set(preference, keepScreenAwake.checked);
   syncWakeLock();
  });
  document.addEventListener('visibilitychange', syncWakeLock);
  window.addEventListener('pagehide', () => {
   pageActive = false;
   syncWakeLock();
  });
  window.addEventListener('pageshow', () => {
   pageActive = true;
   syncWakeLock();
  });
  syncWakeLock();
 }
}

const input=$('#transpose-input');let toolSteps=0;
function updateTool(){if(!input)return;$('#transpose-result').textContent=transposeText(input.value,toolSteps);$('#tool-offset').textContent=(toolSteps>0?'+':'')+toolSteps;}
input?.addEventListener('input',updateTool);$('#tool-up')?.addEventListener('click',()=>{toolSteps++;updateTool();});$('#tool-down')?.addEventListener('click',()=>{toolSteps--;updateTool();});$('#tool-reset')?.addEventListener('click',()=>{toolSteps=0;updateTool();});updateTool();
