import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';

test('public and Studio layouts use the same refreshed reader asset',async()=>{
 const versions=await Promise.all(['layout.html','admin/layout.html'].map(async path=>{
  const html=await readFile(new URL('../../resources/views/'+path,import.meta.url),'utf8');
  const version=html.match(/src="\/assets\/site\.mjs\?v=([^"]+)"/)?.[1];
  assert.ok(version,'reader asset must be versioned');assert.notEqual(version,'20261214-reader');return version;
 }));
 assert.equal(versions[0],versions[1]);
});

let fixtureID=0;
class Control extends EventTarget {
 attributes=new Map();
 textContent='';
 setAttribute(key,value){this.attributes.set(key,value);}
 getAttribute(key){return this.attributes.get(key);}
}

async function reader(t,{round=false,speedValue='20'}={}){
 const button=new Control(),print=new Control(),speed={value:speedValue},speedOutput=new Control(),sheet={offsetTop:100,offsetHeight:10000};
 const decrease=new Control(),increase=new Control();decrease.dataset={scrollSpeed:'-1'};increase.dataset={scrollSpeed:'1'};
 const document=new EventTarget();
 document.hidden=false;
 document.documentElement={dataset:{},scrollHeight:16000};
 document.body={classList:{contains:()=>false}};
 document.querySelector=selector=>({'#autoscroll':button,'#scroll-speed':speed,'#scroll-speed-output':speedOutput,'#reader':sheet,'#print-song':print}[selector]??null);
 document.querySelectorAll=selector=>selector==='[data-scroll-speed]'?[decrease,increase]:[];
 const window=new EventTarget();
 window.scrollY=300;window.innerHeight=800;
 const writes=[];
 window.scrollTo=({top})=>{window.scrollY=round?Math.round(top):top;writes.push(window.scrollY);};
 let printed=0;window.print=()=>{printed++;};
 const frames=new Map();let next=0;
 const globals={document,window,localStorage:{getItem:()=>null},requestAnimationFrame:callback=>{frames.set(++next,callback);return next;},cancelAnimationFrame:id=>frames.delete(id)};
 const old=new Map(Object.keys(globals).map(key=>[key,Object.getOwnPropertyDescriptor(globalThis,key)]));
 for(const [key,value] of Object.entries(globals))Object.defineProperty(globalThis,key,{configurable:true,writable:true,value});
 t.after(()=>{for(const [key,value] of old){if(value)Object.defineProperty(globalThis,key,value);else delete globalThis[key];}});
 const script=new URL(process.env.GUMCHORD_TEST_SITE_MODULE??'../../public/assets/site.mjs',import.meta.url);
 script.searchParams.set('autoscroll-test',String(++fixtureID));
 await import(script.href);
 function frame(time){const callbacks=[...frames.values()];frames.clear();for(const callback of callbacks)callback(time);}
 function event(name,properties={}){const event=new Event(name);for(const [key,value] of Object.entries(properties))Object.defineProperty(event,key,{value});window.dispatchEvent(event);}
 return {button,print,speed,speedOutput,decrease,increase,sheet,document,window,frames,writes,frame,event,printed:()=>printed,start(){button.dispatchEvent(new Event('click'));}};
}

test('default stays labelled 0.2 while moving at the former 0.1 pace',async t=>{
 const r=await reader(t);assert.equal(r.speed.value,'20');assert.equal(r.speedOutput.textContent,'0.2');
 r.start();r.frame(1000);for(let i=1;i<=10;i++)r.frame(1000+i*100);
 assert.ok(Math.abs(r.window.scrollY-310)<0.001,'default must move 10 pixels per second, not 20');
});

for(const [value,label,pixels] of [[5,'0.05',2.5],[10,'0.1',5],[20,'0.2',10],[50,'0.5',25],[100,'1.0',50]])test(`speed ${label} uses half the former pace`,async t=>{
 const r=await reader(t,{speedValue:String(value)});assert.equal(r.speedOutput.textContent,label);
 r.start();r.frame(1000);for(let i=1;i<=10;i++)r.frame(1000+i*100);
 assert.ok(Math.abs(r.window.scrollY-300-pixels)<0.001,`expected ${pixels} pixels per second`);
});

test('speed buttons keep their existing labels, increments and limits while running',async t=>{
 const r=await reader(t);r.start();r.frame(1000);r.frame(1100);
 r.increase.dispatchEvent(new Event('click'));assert.equal(r.speedOutput.textContent,'0.25');
 const before=r.window.scrollY;r.frame(1200);assert.ok(Math.abs(r.window.scrollY-before-1.25)<0.001);
 for(let i=0;i<40;i++)r.decrease.dispatchEvent(new Event('click'));
 assert.equal(r.speed.value,'5');assert.equal(r.speedOutput.textContent,'0.05');
 for(let i=0;i<40;i++)r.increase.dispatchEvent(new Event('click'));
 assert.equal(r.speed.value,'100');assert.equal(r.speedOutput.textContent,'1.0');
 assert.equal(r.button.getAttribute('aria-pressed'),'true');
});

for(const value of ['', 'invalid', 'Infinity', '0'])test(`invalid speed ${JSON.stringify(value)} falls back to the slower default`,async t=>{
 const r=await reader(t,{speedValue:value});r.start();r.frame(1000);r.frame(1100);
 assert.equal(r.speedOutput.textContent,'0.2');assert.ok(Math.abs(r.window.scrollY-301)<0.001);
});

for(const direction of [700,120])test(`wheel scrolling to ${direction} keeps autoscroll active and continues from the new position`,async t=>{
 const r=await reader(t);r.start();r.frame(1000);r.frame(1100);
 r.event('wheel');r.window.scrollY=direction;
 r.frame(1200);assert.equal(r.window.scrollY,direction);
 r.frame(1300);r.frame(1400);
 assert.equal(r.button.getAttribute('aria-pressed'),'true');
 assert.match(r.button.textContent,/Jeda/);
 assert.ok(r.window.scrollY>direction&&r.window.scrollY<direction+5,'continued at the old position or made a large jump');
});

test('touch dragging keeps the control active, allows inertia, and resumes after release or cancellation',async t=>{
 const r=await reader(t);r.start();r.frame(1000);const before=r.writes.length;
 r.event('touchstart',{touches:[{}]});r.window.scrollY=900;r.frame(1100);r.frame(2100);
 assert.equal(r.writes.length,before,'autoscroll fought the touch drag');
 assert.equal(r.button.getAttribute('aria-pressed'),'true');
 r.event('touchend',{touches:[{}]});r.frame(2200);assert.equal(r.writes.length,before,'another finger was still touching');
 r.event('touchcancel',{touches:[]});r.window.scrollY=1000;r.frame(2300);
 r.window.scrollY=1100;r.frame(2400);assert.equal(r.writes.length,before,'autoscroll fought native momentum');
 r.frame(2500);r.frame(2600);assert.ok(r.window.scrollY>1100&&r.window.scrollY<1105);
 assert.equal(r.button.getAttribute('aria-pressed'),'true');
});

test('keyboard navigation and external scrollbar movements keep autoscroll active',async t=>{
 const r=await reader(t);r.start();r.frame(1000);
 for(const [i,key] of ['ArrowDown','ArrowUp','PageDown','PageUp','Home'].entries()){
  r.event('keydown',{key});r.window.scrollY=400+i*100;
  r.frame(1100+i*300);r.frame(1200+i*300);r.frame(1300+i*300);
  assert.equal(r.button.getAttribute('aria-pressed'),'true');
  assert.ok(r.window.scrollY>400+i*100);
 }
 r.window.scrollY=1500;r.frame(2700);r.frame(2800);r.frame(2900);assert.ok(r.window.scrollY>1500);
});

test('fractional progress survives browsers rounding programmatic scroll positions',async t=>{
 const r=await reader(t,{round:true});r.start();r.frame(1000);
 for(let i=1;i<=60;i++)r.frame(1000+i*16);
 assert.ok(r.window.scrollY>=309&&r.window.scrollY<=311,'subpixel progress was discarded');
 r.speed.value='5';const before=r.window.scrollY;
 for(let i=1;i<=60;i++)r.frame(1960+i*16);
 assert.ok(r.window.scrollY>=before+2&&r.window.scrollY<=before+3,'the slowest setting must still advance on rounded browsers');
});

test('button, Escape, backgrounding, printing and the reader end still stop autoscroll',async t=>{
 for(const reason of ['button','escape','hidden','print','end']){
  await t.test(reason,async t=>{
   const r=await reader(t);r.start();r.frame(1000);
   if(reason==='button')r.start();
   if(reason==='escape')r.event('keydown',{key:'Escape'});
   if(reason==='hidden'){r.document.hidden=true;r.document.dispatchEvent(new Event('visibilitychange'));}
   if(reason==='print'){r.print.dispatchEvent(new Event('click'));assert.equal(r.printed(),1);}
   if(reason==='end'){r.window.scrollY=r.sheet.offsetTop+r.sheet.offsetHeight-180;r.frame(1100);r.frame(1200);}
   assert.equal(r.button.getAttribute('aria-pressed'),'false');assert.equal(r.frames.size,0);
   const before=r.window.scrollY;r.frame(1500);assert.equal(r.window.scrollY,before);
  });
 }
});
