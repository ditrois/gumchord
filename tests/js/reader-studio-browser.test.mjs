import test from 'node:test';
import assert from 'node:assert/strict';
import {mkdir,writeFile} from 'node:fs/promises';
import {join} from 'node:path';
import {setTimeout as delay} from 'node:timers/promises';
import {chrome} from './helpers/chrome.mjs';
import {app} from './helpers/app.mjs';

test('reader controls stay usable while scrolling, and Studio navigation fits both viewports',{timeout:60000},async t=>{
 const url=await app(t,{seed:true,admin:true}),browser=await chrome(t);
 const {targetId}=await browser.send('Target.createTarget',{url:'about:blank'});
 const {sessionId}=await browser.send('Target.attachToTarget',{targetId,flatten:true});
 const send=(method,params={})=>browser.send(method,params,sessionId);
 const evaluate=async expression=>{const {result,exceptionDetails}=await send('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true});assert.equal(exceptionDetails,undefined,JSON.stringify(exceptionDetails));return result.value;};
 const wait=async expression=>{for(let i=0;i<100;i++){if(await evaluate(expression))return;await delay(30);}assert.fail(`Browser condition did not settle: ${expression}`);};
 const screenshot=async name=>{if(!process.env.GUMCHORD_UI_EVIDENCE_DIR)return;await mkdir(process.env.GUMCHORD_UI_EVIDENCE_DIR,{recursive:true});const {data}=await send('Page.captureScreenshot',{format:'png'});await writeFile(join(process.env.GUMCHORD_UI_EVIDENCE_DIR,name+'.png'),Buffer.from(data,'base64'));};
 await send('Page.enable');await send('Page.bringToFront');
 await send('Page.addScriptToEvaluateOnNewDocument',{source:`
  window.wakeLockRequests = [];
  Object.defineProperty(navigator, 'wakeLock', {value: {
   async request(type) {
    if (sessionStorage.requireWakeLockGesture && !navigator.userActivation.isActive) {
     throw new DOMException('A user gesture is required', 'NotAllowedError');
    }
    const lock = new EventTarget();
    lock.type = type;
    lock.released = false;
    lock.release = async () => {
     lock.released = true;
     lock.dispatchEvent(new Event('release'));
    };
    window.wakeLockRequests.push(lock);
    return lock;
   }
  }});
 `});
 await send('Page.navigate',{url:url+'/chord/pulang-pelan-pelan'});
 await wait(`document.readyState==='complete'&&document.querySelector('#chord-sheet')?.style.fontSize==='16px'`);
 assert.equal(await evaluate(`document.querySelector('#scroll-speed-output').textContent`),'0.2');
 assert.equal(await evaluate(`document.querySelector('#reader-settings').open`),false);
 assert.equal(await evaluate(`document.querySelector('#font-size').checkVisibility()`),false);
 assert.equal(await evaluate(`document.querySelector('#reset-transpose')`),null);
 await evaluate(`document.querySelector('[data-transpose="1"]').click()`);
 assert.equal(await evaluate(`document.querySelector('#key-output').textContent`),'C#');
 await evaluate(`document.querySelector('[data-transpose="-1"]').click()`);
 assert.equal(await evaluate(`document.querySelector('#key-output').textContent`),'C');
 await evaluate(`document.querySelector('[data-scroll-speed="1"]').click()`);
 assert.equal(await evaluate(`document.querySelector('#scroll-speed-output').textContent`),'0.25');
 await evaluate(`for(let i=0;i<40;i++)document.querySelector('[data-scroll-speed="-1"]').click()`);
 assert.equal(await evaluate(`document.querySelector('#scroll-speed').value`),'5');
 await evaluate(`for(let i=0;i<40;i++)document.querySelector('[data-scroll-speed="1"]').click()`);
 assert.equal(await evaluate(`document.querySelector('#scroll-speed').value`),'100');
 await evaluate(`document.querySelector('#chord-sheet').insertAdjacentHTML('beforeend','<div class="lyric-line">Original browser fixture</div>'.repeat(150))`);
 for(const width of [390,1440])for(const theme of ['light','dark']){
  await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:false});
  await evaluate(`document.documentElement.dataset.theme='${theme}';window.scrollTo(0,1100)`);
  await delay(50);
  const layout=await evaluate(`({overflow:document.documentElement.scrollWidth>innerWidth,top:document.querySelector('.reader-toolbar').getBoundingClientRect().top,gear:document.querySelector('#reader-settings-open').getBoundingClientRect().right,reader:document.querySelector('#reader').getBoundingClientRect().right})`);
  assert.equal(layout.overflow,false,`${width}px ${theme} overflow`);assert.ok(Math.abs(layout.top)<2,'toolbar must stick to viewport');assert.ok(layout.gear<=layout.reader,'settings must fit inside reader');
  await screenshot(`reader-${width}-${theme}`);
 }
 for (const width of [390, 1440]) {
  await send('Emulation.setDeviceMetricsOverride', {width, height:900, deviceScaleFactor:1, mobile:false});
  await evaluate(`window.scrollTo({top:0,behavior:'instant'});document.querySelector('#autoscroll').click();`);
  const label = width === 390 ? 'Reff (2)' : 'Reff';
  const target = await evaluate(`(() => {
   const link = [...document.querySelectorAll('#song-map a')].find(link => link.textContent === '${label}');
   link.focus({preventScroll:true});
   return link.hash;
  })()`);
  await send('Input.dispatchKeyEvent', {type:'keyDown', key:'Enter', code:'Enter'});
  await send('Input.dispatchKeyEvent', {type:'keyUp', key:'Enter', code:'Enter'});
  await wait(`location.hash === '${target}' && document.activeElement === document.querySelector('${target}') &&
    document.querySelector('${target}').getBoundingClientRect().top >= document.querySelector('.reader-toolbar').getBoundingClientRect().bottom &&
    document.querySelector('${target}').getBoundingClientRect().top < innerHeight`);
  assert.equal(await evaluate(`document.querySelector('#autoscroll').getAttribute('aria-pressed')`), 'false');
 }
 await evaluate(`document.querySelector('#autoscroll').click();document.querySelector('#reader-settings-open').focus();document.querySelector('#reader-settings-open').click()`);
 assert.equal(await evaluate(`document.querySelector('#autoscroll').getAttribute('aria-pressed')`),'false');
 assert.equal(await evaluate(`document.querySelector('#reader-settings').open`),true);
 assert.equal(await evaluate(`document.querySelector('#font-size').checkVisibility()`),true);
 await wait(`document.querySelector('#wake-lock-status').textContent.includes('selama halaman')`);
 assert.equal(await evaluate(`document.querySelector('#keep-screen-awake').checked`),true);
 assert.deepEqual(await evaluate(`wakeLockRequests.map(lock => [lock.type, lock.released])`),[['screen',false]]);
 await evaluate(`Object.defineProperty(document,'hidden',{configurable:true,value:true});document.dispatchEvent(new Event('visibilitychange'))`);
 await wait(`wakeLockRequests[0].released`);
 await evaluate(`delete document.hidden;document.dispatchEvent(new Event('visibilitychange'))`);
 await wait(`wakeLockRequests.length===2&&!wakeLockRequests[1].released`);
 await evaluate(`document.querySelector('#keep-screen-awake').click()`);
 await wait(`wakeLockRequests[1].released`);
 assert.equal(await evaluate(`localStorage.getItem('gumchord:keep-screen-awake')`),'false');
 await evaluate(`document.querySelector('#font-size').value='22';document.querySelector('#font-size').dispatchEvent(new Event('input'))`);
 assert.equal(await evaluate(`document.querySelector('#chord-sheet').style.fontSize`),'22px');
 await screenshot('reader-settings');
 await send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});await send('Input.dispatchKeyEvent',{type:'keyUp',key:'Escape',code:'Escape',windowsVirtualKeyCode:27});
 await wait(`!document.querySelector('#reader-settings').open`);
 assert.equal(await evaluate(`document.activeElement.id`),'reader-settings-open');
 await evaluate(`window.fixturePrinted=false;window.print=()=>{window.fixturePrinted=true};document.querySelector('#reader-settings-open').click();document.querySelector('#print-song').click()`);
 assert.equal(await evaluate(`window.fixturePrinted&&!document.querySelector('#reader-settings').open`),true);
 await send('Page.reload');
 await wait(`document.querySelector('#reader-wake-lock')?.hidden===false`);
 assert.equal(await evaluate(`document.querySelector('#keep-screen-awake').checked`),false);
 assert.equal(await evaluate(`wakeLockRequests.length`),0);
 await evaluate(`sessionStorage.requireWakeLockGesture = '1';localStorage.removeItem('gumchord:keep-screen-awake')`);
 await send('Page.reload');
 await wait(`document.querySelector('#wake-lock-status')?.textContent.includes('Ketuk halaman')`);
 assert.equal(await evaluate(`wakeLockRequests.length`),0);
 assert.equal(await evaluate(`document.querySelector('#keep-screen-awake').checked`),true);
 const tapPoint = await evaluate(`(() => {
  const target = document.createElement('button');
  target.id = 'fixture-wake-lock-tap';
  target.type = 'button';
  target.textContent = 'Wake lock test tap';
  target.style.cssText = 'position:fixed;top:12px;left:12px;z-index:2147483647';
  document.body.append(target);
  const {left, top, width, height} = target.getBoundingClientRect();
  const x = left + width / 2, y = top + height / 2;
  return {x, y, hitsTarget: document.elementFromPoint(x, y) === target};
 })()`);
 assert.equal(tapPoint.hitsTarget, true);
 const {x, y} = tapPoint;
 await send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:[{x, y}]});
 await send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});
 await wait(`document.querySelector('#wake-lock-status')?.textContent.includes('selama halaman')`);
 assert.equal(await evaluate(`location.pathname`), '/chord/pulang-pelan-pelan');
 await evaluate(`document.querySelector('#fixture-wake-lock-tap').remove()`);
 assert.deepEqual(await evaluate(`wakeLockRequests.map(lock => [lock.type, lock.released])`),[['screen',false]]);
 assert.equal(await evaluate(`localStorage.getItem('gumchord:keep-screen-awake')`),null);
 await send('Page.navigate',{url:url+'/admin/login'});await wait(`document.querySelector('#password')`);
 await evaluate(`document.querySelector('[name=email]').value='studio@example.invalid';document.querySelector('#password').value='Original-Fixture-Only-2026';document.querySelector('form.admin-form').requestSubmit()`);
 await wait(`location.pathname==='/admin/songs'&&document.querySelector('.admin-account')?.textContent.includes('Synthetic Studio')`);
 assert.equal(await evaluate(`wakeLockRequests.length`),0);
 for(const width of [390,1440])for(const theme of ['light','dark']){
  await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:false});
  await evaluate(`document.documentElement.dataset.theme='${theme}'`);
  const layout=await evaluate(`({overflow:document.documentElement.scrollWidth>innerWidth,nav:document.querySelector('.admin-header nav').getBoundingClientRect().toJSON(),account:document.querySelector('.admin-account').getBoundingClientRect().toJSON(),brand:document.querySelector('.admin-header .brand').getBoundingClientRect().toJSON(),active:document.querySelectorAll('.admin-header [aria-current="page"]').length})`);
  assert.equal(layout.overflow,false,`${width}px Studio must not overflow`);assert.ok(layout.nav.top>=layout.account.bottom,'navigation must have its own row');assert.ok(layout.account.left>=layout.brand.right,'account and brand must not collide');assert.equal(layout.active,1);
  await screenshot(`studio-${width}-${theme}`);
 }
 await send('Page.navigate', {url: url + '/admin/songs/create'});
 for (const [field, minimum] of [['summary', 50], ['background', 400], ['playing_notes', 600], ['credits', 20], ['rights_note', 20]]) {
  const counter = '#editorial-count-' + field;
  await wait(`document.querySelector('${counter}')?.textContent.startsWith('0 / ${minimum} karakter')`);
  await evaluate(`{
   const field = document.querySelector('[name="${field}"]');
   field.value = ' ' + 'é'.repeat(${minimum}) + ' ';
   field.dispatchEvent(new Event('input', {bubbles:true}));
  }`);
  assert.ok((await evaluate(`document.querySelector('${counter}').textContent`)).startsWith(`${minimum} / ${minimum} karakter`));
 }
 await evaluate(`{
  const fields = document.querySelector('#song-editor').elements;
  fields.chordpro.value = '[C]Original [G/B]fixture';
  fields.alternate_capo.value = '4';
  fields.listening_url.value = 'https://youtu.be/ABCDEFGHIJK';
  fields.listening_start.value = '169';
  fields.listening_note.value = 'Original listening cue.';
  fields.listening_note.dispatchEvent(new Event('input', {bubbles:true}));
 }`);
 await wait(`document.querySelector('#preview-content .song-arrangements')?.textContent.includes('capo 4') &&
  document.querySelector('#preview-content a[href$="&t=169s"]')?.textContent.includes('2:49')`);

 await send('Emulation.setDeviceMetricsOverride',{width:390,height:844,deviceScaleFactor:1,mobile:true});
 await send('Page.navigate',{url:url+'/chord/pulang-pelan-pelan'});
 await wait(`location.pathname==='/chord/pulang-pelan-pelan' && !!document.querySelector('.song-start-links a')`);
 const guideHref=await evaluate(`document.querySelector('.song-start-links a[href*="sesuaikan-dengan-suara"]').href`);
 await send('Page.navigate',{url:guideHref});
 await wait(`location.hash==='#sesuaikan-dengan-suara' && !!document.querySelector('#singing-key-title')`);
 assert.ok(await evaluate(`document.documentElement.scrollWidth <= innerWidth`));
 await evaluate(`document.querySelector('#transpose-input').value='D A Bm G';
   document.querySelector('#tool-down').click();document.querySelector('#tool-down').click();`);
 assert.equal(await evaluate(`document.querySelector('#transpose-result').textContent`),'C G Am F');

});
