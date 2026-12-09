import {detectPitch} from './tuner-pitch.mjs?v=20261208-tuner';

export function createTunerAudio({env=globalThis,onState=()=>{},onSignal=()=>{}}={}){
 let epoch=0,session=null,mode='idle';
 const state=(next,reason='')=>{mode=next;onState(next,reason);};
 function stop(reason='stopped'){
  epoch++;
  const old=session;session=null;
  if(old){
   env.clearTimeout(old.timer);
   for(const track of old.stream?.getTracks()||[])track.stop();
   if(old.oscillator){old.oscillator.onended=null;try{old.oscillator.stop();}catch{}}
   old.context.onstatechange=null;
   for(const node of [old.source,old.analyser,old.oscillator,old.gain])node?.disconnect();
   Promise.resolve(old.context.close()).catch(()=>{});
  }
  onSignal(null);state('idle',reason);
 }
 const current=token=>token===epoch;
 const AudioContext=env.AudioContext||env.webkitAudioContext;
 async function begin(next){
  stop('');
  if(!AudioContext){state('idle','unsupported');return null;}
  const token=epoch;
  try{
   const context=new AudioContext();session={context};state(next);
   await context.resume();
   if(!current(token))return null;
   if(context.state!=='running')throw new Error('Audio unavailable');
   return {token,context};
  }catch{if(current(token))stop('audio-error');return null;}
 }
 async function startMic(){
  if(mode==='requesting'||mode==='listening')return;
  if(!env.isSecureContext||!env.navigator?.mediaDevices?.getUserMedia){stop('unsupported-mic');return;}
  const active=await begin('requesting');
  if(!active||!current(active.token))return;
  const {token,context}=active;
  try{
   const stream=await env.navigator.mediaDevices.getUserMedia({audio:{echoCancellation:false,noiseSuppression:false,autoGainControl:false},video:false});
   if(!current(token)){for(const track of stream.getTracks())track.stop();return;}
   session.stream=stream;
   if(!stream.getAudioTracks().some(track=>track.readyState==='live'))throw new Error('No live audio track');
   if(context.state!=='running')throw new Error('Audio interrupted');
   session.source=context.createMediaStreamSource(stream);
   session.analyser=context.createAnalyser();
   session.analyser.fftSize=Math.min(32768,2**Math.max(12,Math.ceil(Math.log2(context.sampleRate/12))));session.analyser.smoothingTimeConstant=0;
   session.source.connect(session.analyser);
   for(const track of stream.getTracks())track.addEventListener('ended',()=>{if(current(token))stop('interrupted');},{once:true});
   context.onstatechange=()=>{if(current(token)&&context.state!=='running')stop('interrupted');};
   const samples=new Float32Array(session.analyser.fftSize);
   const read=()=>{
    if(!current(token))return;
    session.analyser.getFloatTimeDomainData(samples);
    onSignal(detectPitch(samples,context.sampleRate));
    if(current(token))session.timer=env.setTimeout(read,120);
   };
   state('listening');read();
  }catch(error){
   if(current(token))stop(error.name==='NotAllowedError'?'denied':error.name==='NotFoundError'?'no-device':'audio-error');
  }
 }
 async function playTone(frequency){
  if(!Number.isFinite(frequency)||frequency<60||frequency>600)return;
  const active=await begin('tone');
  if(!active||!current(active.token))return;
  const {token,context}=active;
  try{
   const oscillator=context.createOscillator(),gain=context.createGain();
   session.oscillator=oscillator;session.gain=gain;
   oscillator.type='sine';oscillator.frequency.setValueAtTime(frequency,context.currentTime);
   gain.gain.setValueAtTime(0,context.currentTime);
   gain.gain.linearRampToValueAtTime(.06,context.currentTime+.03);
   gain.gain.setValueAtTime(.06,context.currentTime+1.4);
   gain.gain.linearRampToValueAtTime(0,context.currentTime+1.6);
   oscillator.connect(gain);gain.connect(context.destination);
   oscillator.onended=()=>{if(current(token))stop('tone-ended');};
   oscillator.start();oscillator.stop(context.currentTime+1.65);
   session.timer=env.setTimeout(()=>{if(current(token))stop('tone-ended');},2000);
  }catch{if(current(token))stop('audio-error');}
 }
 return {startMic,playTone,stop,get mode(){return mode;}};
}
