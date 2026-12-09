import test from 'node:test';
import assert from 'node:assert/strict';
import {execFile,spawn} from 'node:child_process';
import {promisify} from 'node:util';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {createServer} from 'node:net';
import {setTimeout as delay} from 'node:timers/promises';
import {chrome} from './helpers/chrome.mjs';

test('rendered tuner works on mobile/desktop and releases synthetic microphone audio', {timeout:60000},async t=>{
 const url=await app(t),browser=await chrome(t);
 const {targetId}=await browser.send('Target.createTarget',{url:'about:blank'});
 const {sessionId}=await browser.send('Target.attachToTarget',{targetId,flatten:true});
 const send=(method,params={})=>browser.send(method,params,sessionId);
 const evaluate=async expression=>{
  const {result,exceptionDetails}=await send('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});
  assert.equal(exceptionDetails,undefined,JSON.stringify(exceptionDetails));return result.value;
 };
 const wait=async expression=>{
  for(let i=0;i<100;i++){if(await evaluate(expression))return;await delay(30);}
  assert.fail(`Browser condition did not settle: ${expression}`);
 };
 await send('Page.enable');
 await send('Page.bringToFront');
 await send('Page.addScriptToEvaluateOnNewDocument',{source:`(${syntheticAudio.toString()})()`});
 await send('Page.navigate',{url:url+'/tools/tuner'});
 await wait(`document.querySelector('#tuner-controls')?.hidden===false`);
 assert.deepEqual(await evaluate('({requests:window.testAudio.requests,contexts:window.testAudio.contexts.length})'),{requests:0,contexts:0});
 for(const width of [390,1440])for(const theme of ['light','dark']){
  await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:false});
  await evaluate(`document.documentElement.dataset.theme=${JSON.stringify(theme)}`);
  const layout=await evaluate(`({overflow:document.documentElement.scrollWidth>innerWidth,buttons:[...document.querySelectorAll('.tuner-strings button,.tuner-actions button')].map(el=>({width:el.getBoundingClientRect().width,height:el.getBoundingClientRect().height})),h1:document.querySelectorAll('h1').length})`);
  assert.equal(layout.overflow,false,`${width}px ${theme} must not overflow`);assert.equal(layout.h1,1);
  for(const button of layout.buttons){assert.ok(button.width>=44&&button.height>=44,'touch controls must remain usable');}
 }
 await evaluate(`document.querySelector('#tuner-instrument').value='ukulele';document.querySelector('#tuner-instrument').dispatchEvent(new Event('change'))`);
 assert.deepEqual(await evaluate(`[...document.querySelectorAll('#tuner-strings button')].map(button=>button.textContent)`),['4 · G4','3 · C4','2 · E4','1 · A4']);
 assert.match(await evaluate(`document.querySelector('#tuner-target').textContent`),/G4 · 392.0 Hz/);
 await evaluate(`document.querySelector('[data-string="1"]').focus()`);await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Enter',code:'Enter',windowsVirtualKeyCode:13,text:'\r'});await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Enter',code:'Enter',windowsVirtualKeyCode:13});
 assert.equal(await evaluate(`document.querySelector('[data-string="1"]').getAttribute('aria-pressed')`),'true');
 await evaluate(`document.querySelector('#tuner-tone').click()`);
 await wait(`testAudio.contexts.some(context=>context.toneFrequency===440)`);
 assert.equal(await evaluate('testAudio.requests'),0);
 await wait(`document.querySelector('#tuner-stop').disabled`);
 assert.equal(await evaluate(`testAudio.contexts.every(context=>context.state==='closed')`),true);
 await evaluate(`document.querySelector('#tuner-mic').click()`);
 await wait(`document.querySelector('#instrument-tuner').dataset.tuning==='in-tune'`);
 assert.match(await evaluate(`document.querySelector('#tuner-reading').textContent`),/A4 · 440/);
 assert.equal(await evaluate('testAudio.requests'),1);
 assert.equal(await evaluate(`document.querySelector('#tuner-meter').hidden`),false);
 assert.ok(Math.abs(parseFloat(await evaluate(`document.querySelector('#tuner-needle').style.left`))-50)<2);
 await evaluate(`testAudio.oscillator.frequency.value=440*2**(-20/1200)`);
 await wait(`document.querySelector('#instrument-tuner').dataset.tuning==='flat'&&Math.abs(parseFloat(document.querySelector('#tuner-needle').style.left)-30)<2`);
 assert.ok(Math.abs(parseFloat(await evaluate(`document.querySelector('#tuner-needle').style.left`))-30)<2);
 await evaluate(`testAudio.volume.gain.value=0`);
 await wait(`document.querySelector('#tuner-reading').textContent==='—'`);
 assert.equal(await evaluate(`document.querySelector('#tuner-meter').hidden`),true);
 assert.equal(await evaluate(`document.querySelector('#instrument-tuner').dataset.tuning`),'waiting','silence must clear a stale in-tune result');
 await evaluate(`document.querySelector('#tuner-stop').click()`);
 assert.equal(await evaluate(`testAudio.streams.every(stream=>stream.getTracks().every(track=>track.readyState==='ended'))`),true);
 await evaluate(`testAudio.deny=true;document.querySelector('#tuner-mic').click()`);
 await wait(`document.querySelector('#tuner-status').textContent.includes('ditolak')`);
 await evaluate(`testAudio.deny=false;testAudio.pending=true;document.querySelector('#tuner-mic').click()`);
 await wait(`typeof testAudio.approve==='function'`);
 await evaluate(`document.querySelector('#tuner-mic').click();testAudio.approve()`);
 await wait(`testAudio.streams.every(stream=>stream.getTracks().every(track=>track.readyState==='ended'))`);
 assert.equal(await evaluate(`document.querySelector('#tuner-mic').getAttribute('aria-pressed')`),'false');
 await evaluate(`testAudio.pending=false;document.querySelector('#tuner-mic').click()`);
 await wait(`document.querySelector('#tuner-mic').textContent==='Hentikan mikrofon'`);
 await evaluate(`Object.defineProperty(document,'hidden',{configurable:true,value:true});document.dispatchEvent(new Event('visibilitychange'))`);
 assert.equal(await evaluate(`testAudio.streams.every(stream=>stream.getTracks().every(track=>track.readyState==='ended'))`),true);
 assert.match(await evaluate(`document.querySelector('#tuner-status').textContent`),/halaman tidak aktif/);
 await evaluate(`Object.defineProperty(document,'hidden',{configurable:true,value:false});document.dispatchEvent(new Event('visibilitychange'))`);
 assert.equal(await evaluate(`document.querySelector('#tuner-mic').getAttribute('aria-pressed')`),'false','foreground must not restart microphone');
 await evaluate(`document.querySelector('#tuner-mic').click()`);await wait(`document.querySelector('#tuner-mic').textContent==='Hentikan mikrofon'`);
 await evaluate(`window.dispatchEvent(new Event('pagehide'))`);
 assert.equal(await evaluate(`testAudio.contexts.every(context=>context.state==='closed')`),true);
 assert.equal(await evaluate(`testAudio.streams.every(stream=>stream.getTracks().every(track=>track.readyState==='ended'))`),true);
});

function syntheticAudio(){
 const NativeAudioContext=window.AudioContext;
 window.testAudio={requests:0,contexts:[],streams:[],deny:false,pending:false};
 window.AudioContext=class extends NativeAudioContext{
  constructor(...args){super(...args);testAudio.contexts.push(this);}
  createOscillator(){
   const oscillator=super.createOscillator(),set=oscillator.frequency.setValueAtTime.bind(oscillator.frequency);
   oscillator.frequency.setValueAtTime=(hz,time)=>{this.toneFrequency=hz;return set(hz,time);};return oscillator;
  }
 };
 Object.defineProperty(navigator.mediaDevices,'getUserMedia',{value:async()=>{
  testAudio.requests++;
  if(testAudio.deny)throw new DOMException('Test denial','NotAllowedError');
  if(testAudio.pending)await new Promise(resolve=>{testAudio.approve=resolve;});
  const context=new NativeAudioContext(),oscillator=context.createOscillator(),volume=context.createGain(),destination=context.createMediaStreamDestination();
  oscillator.frequency.value=440;volume.gain.value=.25;oscillator.connect(volume);volume.connect(destination);oscillator.start();await context.resume();
  const stream=destination.stream;
  for(const track of stream.getTracks()){
   const stop=track.stop.bind(track);track.stop=()=>{stop();oscillator.stop();void context.close();};
  }
  testAudio.oscillator=oscillator;testAudio.volume=volume;testAudio.streams.push(stream);return stream;
 }});
}

async function app(t){
 const directory=await mkdtemp(join(tmpdir(),'gumchord-tuner-test-'));
 let child;
 t.after(async()=>{if(child){const closed=new Promise(resolve=>{if(child.exitCode!==null||child.signalCode)resolve();else child.once('close',resolve);});child.kill();await closed;}await rm(directory,{recursive:true,force:true});});
 const binary=join(directory,'gumchord');
 await promisify(execFile)('go',['build','-o',binary,'.'],{cwd:new URL('../../',import.meta.url),timeout:30000});
 const listener=createServer();await new Promise(resolve=>listener.listen(0,'127.0.0.1',resolve));const port=listener.address().port;await new Promise(resolve=>listener.close(resolve));
 const url=`http://127.0.0.1:${port}`;
 child=spawn(binary,['serve'],{cwd:new URL('../../',import.meta.url),env:{...process.env,APP_ENV:'testing',APP_DEBUG:'false',APP_KEY:'base64:'+Buffer.alloc(32,1).toString('base64'),APP_URL:url,SERVER_HOST:'127.0.0.1',SERVER_PORT:String(port),DATABASE_URL:'sqlite:'+join(directory,'test.sqlite'),SESSION_DRIVER:'memory',CACHE_STORE:'memory',QUEUE_CONNECTION:'sync',GA_MEASUREMENT_ID:'',OTEL_SDK_DISABLED:'true'},stdio:'ignore'});
 for(let i=0;i<100;i++){
  if(child.exitCode!==null)assert.fail('Tuner test server exited');
  try{const response=await fetch(url+'/tools/tuner');if(response.ok)return url;}catch{}
  await delay(30);
 }
 assert.fail('Tuner test server did not start');
}
