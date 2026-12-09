import {createTunerAudio} from './tuner-audio.mjs?v=20261208-tuner';
import {midiFrequency,tuningReading} from './tuner-pitch.mjs?v=20261208-tuner';

const mounted=new WeakMap();
export function mountTuner(root,env=globalThis){
 if(mounted.has(root))return mounted.get(root);
 const doc=root.ownerDocument;
 const presets=JSON.parse(doc.getElementById('tuner-presets').textContent);
 const select=root.querySelector('#tuner-instrument'),strings=root.querySelector('#tuner-strings');
 const mic=root.querySelector('#tuner-mic'),tone=root.querySelector('#tuner-tone'),stop=root.querySelector('#tuner-stop');
 const status=root.querySelector('#tuner-status'),target=root.querySelector('#tuner-target');
 const output=root.querySelector('#tuner-reading'),meter=root.querySelector('#tuner-meter'),needle=root.querySelector('#tuner-needle');
 let instrument=presets[0],selected=instrument.strings[0],readings=[];
 const messages={stopped:'Dihentikan. Mikrofon tidak aktif.',background:'Dihentikan karena halaman tidak aktif. Tekan Mulai untuk melanjutkan.',denied:'Izin mikrofon ditolak. Periksa izin situs di browser, lalu coba lagi.','no-device':'Mikrofon tidak ditemukan. Kamu tetap bisa memakai nada acuan.','unsupported-mic':'Mikrofon memerlukan HTTPS dan browser yang mendukungnya. Gunakan nada acuan atau browser lain.',unsupported:'Audio tidak didukung oleh browser ini.','audio-error':'Audio tidak bisa dimulai. Periksa mikrofon atau aplikasi audio lain, lalu coba lagi.',interrupted:'Audio terputus. Tekan Mulai untuk mencoba lagi.','tone-ended':'Nada acuan selesai. Mikrofon tidak aktif.'};
 const announce=text=>{if(status.textContent!==text)status.textContent=text;};
 function resetReading(){
  readings=[];output.textContent='—';meter.value=0;meter.hidden=true;needle.hidden=true;root.dataset.tuning='waiting';
 }
 function signal(detection){
  if(!detection){resetReading();if(audio.mode==='listening')announce('Petik satu senar terbuka. Dekatkan instrumen ke mikrofon.');return;}
  const reading=tuningReading(detection.frequency,selected.midi);
  if(readings.length&&Math.abs(1200*Math.log2(reading.frequency/readings.at(-1)))>25)readings=[];
  readings.push(reading.frequency);readings=readings.slice(-3);
  if(readings.length<3){meter.hidden=true;needle.hidden=true;output.textContent='Membaca nada…';root.dataset.tuning='waiting';meter.value=0;announce('Tunggu nada stabil. Petik satu senar saja.');return;}
  const stable=tuningReading([...readings].sort((a,b)=>a-b)[1],selected.midi);
  output.textContent=`${stable.note} · ${stable.frequency.toFixed(1)} Hz · ${stable.cents>0?'+':''}${Math.round(stable.cents)} cent`;
  meter.value=Math.max(-50,Math.min(50,stable.cents));meter.hidden=false;needle.hidden=false;needle.style.left=`${50+meter.value}%`;root.dataset.tuning=stable.direction;
  announce(stable.direction==='far'?'Nada jauh dari target. Periksa pilihan senar dan oktaf sebelum memutar peg.':stable.direction==='in-tune'?'Pas dengan target (±5 cent).':stable.direction==='flat'?'Terlalu rendah. Naikkan nada sedikit.':'Terlalu tinggi. Turunkan nada sedikit.');
 }
 const audio=createTunerAudio({env,onSignal:signal,onState(mode,reason){
  mic.textContent=mode==='requesting'?'Batalkan mikrofon':mode==='listening'?'Hentikan mikrofon':'Mulai mikrofon';
  mic.setAttribute('aria-pressed',String(mode==='listening'||mode==='requesting'));
  stop.disabled=mode==='idle';
  if(mode==='requesting')announce('Izinkan mikrofon di browser. Kamu bisa membatalkan kapan saja.');
  else if(mode==='listening')announce('Petik satu senar terbuka. Dengarkan satu instrumen saja.');
  else if(mode==='tone')announce('Memainkan nada acuan. Mikrofon tidak aktif.');
  else if(messages[reason])announce(messages[reason]);
 }});
 function chooseString(string){
  if(audio.mode==='tone')audio.stop('');
  selected=string;resetReading();
  target.textContent=`Senar ${string.number} · ${string.note} · ${midiFrequency(string.midi).toFixed(1)} Hz`;
  for(const button of strings.querySelectorAll('button'))button.setAttribute('aria-pressed',String(Number(button.dataset.string)===string.number));
  announce(audio.mode==='listening'?'Petik senar yang dipilih.':'Pilih nada acuan atau mulai mikrofon.');
 }
 function chooseInstrument(){
  audio.stop('');instrument=presets.find(item=>item.id===select.value)||presets[0];
  root.querySelector('#tuner-description').textContent=instrument.description;
  strings.replaceChildren(...instrument.strings.map(string=>{
   const button=doc.createElement('button');button.type='button';button.dataset.string=string.number;
   button.textContent=`${string.number} · ${string.note}`;button.setAttribute('aria-label',`Senar ${string.number}, ${string.note}`);
   button.addEventListener('click',()=>chooseString(string));return button;
  }));chooseString(instrument.strings[0]);
 }
 select.addEventListener('change',chooseInstrument);
 mic.addEventListener('click',()=>{if(audio.mode==='requesting'||audio.mode==='listening')audio.stop();else void audio.startMic();});
 tone.addEventListener('click',()=>void audio.playTone(midiFrequency(selected.midi)));
 stop.addEventListener('click',()=>audio.stop());
 doc.addEventListener('visibilitychange',()=>{if(doc.hidden&&audio.mode!=='idle')audio.stop('background');});
 env.addEventListener('pagehide',()=>audio.stop('background'));
 chooseInstrument();root.querySelector('#tuner-controls').hidden=false;
 mounted.set(root,audio);return audio;
}
if(typeof document!=='undefined'){
 const root=document.querySelector('#instrument-tuner');if(root)mountTuner(root);
}
