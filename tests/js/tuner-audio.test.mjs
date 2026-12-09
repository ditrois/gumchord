import test from 'node:test';
import assert from 'node:assert/strict';
import {createTunerAudio} from '../../public/assets/tuner-audio.mjs';

function setup({permission,resumeError=false}={}){
 const contexts=[],streams=[],states=[],signals=[],timers=new Map();let requests=0,timerID=0;
 class Track extends EventTarget{
  readyState='live';stops=0;
  stop(){this.stops++;this.readyState='ended';}
 }
 const stream=()=>{const track=new Track(),other=new Track();const value={getTracks:()=>[track,other],getAudioTracks:()=>[track]};streams.push(value);return value;};
 const node=()=>({connections:[],disconnected:false,connect(to){this.connections.push(to);},disconnect(){this.disconnected=true;}});
 class Context{
  state='suspended';sampleRate=48000;currentTime=0;destination={output:true};nodes=[];closed=0;
  constructor(){contexts.push(this);}
  async resume(){if(resumeError)throw new Error('resume failed');this.state='running';}
  async close(){this.closed++;this.state='closed';}
  createMediaStreamSource(){const value=node();this.nodes.push(value);return value;}
  createAnalyser(){const value={...node(),fftSize:0,getFloatTimeDomainData(samples){for(let i=0;i<samples.length;i++)samples[i]=.3*Math.sin(2*Math.PI*110*i/48000);}};this.nodes.push(value);return value;}
  createOscillator(){const value={...node(),frequency:{setValueAtTime(hz){value.hz=hz;}},start(){value.started=true;},stop(){value.stopped=true;}};this.nodes.push(value);return value;}
  createGain(){const value={...node(),gain:{setValueAtTime(){},linearRampToValueAtTime(){}}};this.nodes.push(value);return value;}
 }
 const env={AudioContext:Context,isSecureContext:true,navigator:{mediaDevices:{getUserMedia:async constraints=>{requests++;assert.equal(constraints.video,false);return permission?permission():stream();}}},setTimeout(fn){timers.set(++timerID,fn);return timerID;},clearTimeout(id){timers.delete(id);}};
 const audio=createTunerAudio({env,onState:(mode,reason)=>states.push([mode,reason]),onSignal:value=>signals.push(value)});
 return {audio,env,contexts,streams,states,signals,timers,stream,get requests(){return requests;}};
}

test('construction is silent; microphone connects only to analyser and stops every track',async()=>{
 const s=setup();assert.equal(s.contexts.length,0);assert.equal(s.requests,0);
 await s.audio.startMic();assert.equal(s.requests,1);assert.equal(s.audio.mode,'listening');
 const context=s.contexts[0];assert.equal(context.nodes[0].connections[0],context.nodes[1]);
 assert.deepEqual(context.nodes[1].connections,[],'microphone must never feed the speakers');
 assert.ok(Math.abs(s.signals.at(-1).frequency-110)<.2);
 await s.audio.startMic();assert.equal(s.requests,1,'double start reuses the active session');
 s.audio.stop();assert.equal(s.audio.mode,'idle');assert.equal(s.timers.size,0);assert.equal(context.closed,1);
 for(const track of s.streams[0].getTracks())assert.equal(track.stops,1);
 assert.equal(s.signals.at(-1),null);
 for(const node of context.nodes)assert.equal(node.disconnected,true);
});

test('late permission after cancellation stops its tracks without starting analysis',async()=>{
 let resolve;const s=setup({permission:()=>new Promise(done=>{resolve=done;})});
 const pending=s.audio.startMic();await Promise.resolve();await Promise.resolve();
 assert.equal(s.audio.mode,'requesting');s.audio.stop('background');
 const stream=s.stream();resolve(stream);await pending;
 assert.equal(s.audio.mode,'idle');assert.equal(s.contexts[0].closed,1);assert.equal(s.contexts[0].nodes.length,0);
 for(const track of stream.getTracks())assert.equal(track.stops,1);
 assert.equal(s.timers.size,0);
});

test('cancellation between audio resume and the next continuation cannot request or play audio',async()=>{
 for(const operation of ['microphone','tone']){
  const s=setup();
  const pending=operation==='microphone'?s.audio.startMic():s.audio.playTone(440);
  queueMicrotask(()=>s.audio.stop());await pending;
  assert.equal(s.requests,0);assert.equal(s.contexts[0].nodes.length,0);
  assert.equal(s.contexts[0].closed,1);assert.equal(s.audio.mode,'idle');
 }
});

test('a stale permission result cannot replace a newer listening session',async()=>{
 const approvals=[];const s=setup({permission:()=>new Promise(done=>approvals.push(done))});
 const first=s.audio.startMic();await Promise.resolve();await Promise.resolve();s.audio.stop();
 const second=s.audio.startMic();await Promise.resolve();await Promise.resolve();
 const fresh=s.stream();approvals[1](fresh);await second;
 const stale=s.stream();approvals[0](stale);await first;
 assert.equal(s.audio.mode,'listening');assert.equal(fresh.getTracks()[0].stops,0);assert.equal(stale.getTracks()[0].stops,1);
 s.audio.stop();
});

test('permission denial, missing hardware, interrupted audio and unsupported browsers fail cleanly',async()=>{
 for(const [name,reason] of [['NotAllowedError','denied'],['NotFoundError','no-device'],['NotReadableError','audio-error']]){
  const s=setup({permission:()=>Promise.reject(Object.assign(new Error('private device information'),{name}))});
  await s.audio.startMic();assert.deepEqual(s.states.at(-1),['idle',reason]);assert.equal(s.contexts[0].closed,1);assert.equal(s.timers.size,0);
 }
 const s=setup();await s.audio.startMic();s.streams[0].getTracks()[0].dispatchEvent(new Event('ended'));
 assert.deepEqual(s.states.at(-1),['idle','interrupted']);assert.equal(s.contexts[0].closed,1);
 await s.audio.startMic();const ctx=s.contexts.at(-1);ctx.state='suspended';ctx.onstatechange();
 assert.deepEqual(s.states.at(-1),['idle','interrupted']);assert.equal(ctx.closed,1);
 s.env.isSecureContext=false;await s.audio.startMic();assert.deepEqual(s.states.at(-1),['idle','unsupported-mic']);
 assert.equal(s.requests,2);
 const failed=setup({resumeError:true});await failed.audio.startMic();assert.equal(failed.requests,0);assert.equal(failed.contexts[0].closed,1);
});

test('reference tone uses the chosen frequency and releases audio on completion or replacement',async()=>{
 const s=setup();await s.audio.playTone(440);
 const ctx=s.contexts[0],oscillator=ctx.nodes[0];assert.equal(s.requests,0);assert.equal(oscillator.hz,440);assert.equal(oscillator.started,true);
 assert.equal(s.audio.mode,'tone');oscillator.onended();assert.equal(ctx.closed,1);assert.equal(s.timers.size,0);
 await s.audio.startMic();const stream=s.streams[0];await s.audio.playTone(110);
 assert.equal(stream.getTracks()[0].stops,1);assert.equal(s.audio.mode,'tone');
 await s.audio.startMic();assert.equal(s.contexts[2].closed,1);assert.equal(s.audio.mode,'listening');s.audio.stop();
 const count=s.contexts.length;await s.audio.playTone(NaN);await s.audio.playTone(2000);assert.equal(s.contexts.length,count);
});
