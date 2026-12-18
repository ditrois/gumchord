import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {chrome} from './helpers/chrome.mjs';

test('reader headings meet small-text contrast in both themes, viewports and print', {timeout:30000}, async t=>{
 const browser=await chrome(t);
 const {targetId}=await browser.send('Target.createTarget',{url:'about:blank'});
 const {sessionId}=await browser.send('Target.attachToTarget',{targetId,flatten:true});
 const send=(method,params={})=>browser.send(method,params,sessionId);
 await send('Page.enable');
 const {frameTree}=await send('Page.getFrameTree');
 const css=await readFile(new URL('../../public/assets/site.css',import.meta.url),'utf8');
 await send('Page.setDocumentContent',{frameId:frameTree.frame.id,html:`<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"><style>${css}</style></head><body class="public-page"><main><section class="song-page container"><div class="reader-grid"><article class="reader" id="reader"><div class="chord-sheet" id="chord-sheet"><h2 class="section-label">Intro</h2><div class="lyric-line"><b class="chord">C</b>Original test line</div><h2 class="section-label">Chorus</h2></div></article></div></section></main></body></html>`});
 for(const width of [390,1440])for(const theme of ['light','dark'])for(const media of ['screen','print']){
  await t.test(`${width}px ${theme} ${media}`,async()=>{
   await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:false});
   await send('Emulation.setEmulatedMedia',{media,features:[{name:'prefers-color-scheme',value:theme}]});
   await send('Runtime.evaluate',{expression:`document.documentElement.dataset.theme=${JSON.stringify(theme)}`});
   const {result,exceptionDetails}=await send('Runtime.evaluate',{expression:`(${measureContrast.toString()})()`,returnByValue:true});
   assert.equal(exceptionDetails,undefined,'browser contrast measurement must execute');
   const rows=result.value;
   assert.equal(rows.length,4);
   for(const row of rows){
    assert.ok(row.ratio>=4.5,`${row.label}: ${row.foreground} on ${row.background} = ${row.ratio.toFixed(2)}:1; requires 4.5:1`);
    if(row.heading){
     assert.equal(row.fontSize,'10px','keep the compact heading layout');
     assert.equal(row.fontWeight,'700');
    }
   }
   if(media==='screen'&&width===390)assert.equal(rows[0].readerBackground,'rgba(0, 0, 0, 0)','cover the transparent mobile reader');
   t.diagnostic(`${width}px ${theme} ${media}: ${rows[0].ratio.toFixed(2)}:1`);
  });
 }

 await t.test('consecutive chords have a character of visible separation',async()=>{
  await send('Page.setDocumentContent',{frameId:frameTree.frame.id,html:`<!doctype html>
   <style>${css}</style><div class="chord-sheet">
    <div class="lyric-line">
     <span class="lyric-segment"><b class="chord">Dm</b><span>Original line</span></span>
     <span class="lyric-segment"><b class="chord">Em</b><span> </span></span>
     <span class="lyric-segment"><b class="chord">F</b><span>for this test</span></span>
    </div>
   </div>`});
  for(const width of [390,1440])for(const media of ['screen','print']){
   await send('Emulation.setDeviceMetricsOverride',{width,height:900,deviceScaleFactor:1,mobile:false});
   await send('Emulation.setEmulatedMedia',{media});
   const {result,exceptionDetails}=await send('Runtime.evaluate',{expression:`(() => {
    const [, first, second] = document.querySelectorAll('.chord');
    const range = document.createRange();
    range.selectNodeContents(first);
    const firstRect = range.getBoundingClientRect();
    const secondRect = second.getBoundingClientRect();
    return {gap:secondRect.left-firstRect.right, fontSize:parseFloat(getComputedStyle(first).fontSize)};
   })()`,returnByValue:true});
   assert.equal(exceptionDetails,undefined);
   assert.ok(result.value.gap>=result.value.fontSize*0.5,`${width}px ${media} chords touch`);
  }
 });
});

function measureContrast(){
 const rgba=value=>{if(!/^rgba?\(/.test(value))throw new Error(`Extend contrast measurement for ${value}`);return value.match(/[\d.]+/g).map(Number);};
 const luminance=rgb=>rgb.slice(0,3).map(v=>v/255).map(v=>v<=.04045?v/12.92:((v+.055)/1.055)**2.4).reduce((sum,v,i)=>sum+v*[.2126,.7152,.0722][i],0);
 return [...document.querySelectorAll('h2.section-label,.chord,.lyric-line')].map(el=>{
  const layers=[];
  for(let node=el;node;node=node.parentElement){
   const style=getComputedStyle(node);
   if(style.backgroundImage!=='none'||style.opacity!=='1'||style.filter!=='none'||style.mixBlendMode!=='normal')throw new Error('Extend contrast measurement for images, opacity, filters or blending');
   layers.unshift(rgba(style.backgroundColor));
  }
  const background=layers.reduce((bg,[r,g,b,a=1])=>[r,g,b].map((v,i)=>v*a+bg[i]*(1-a)),[255,255,255]);
  const style=getComputedStyle(el),[r,g,b,a=1]=rgba(style.color);
  const foreground=[r,g,b].map((v,i)=>v*a+background[i]*(1-a));
  const light=luminance(foreground),dark=luminance(background);
  return {label:el.textContent,heading:el.matches('h2.section-label'),foreground:style.color,background,ratio:(Math.max(light,dark)+.05)/(Math.min(light,dark)+.05),fontSize:style.fontSize,fontWeight:style.fontWeight,readerBackground:getComputedStyle(el.closest('.reader')).backgroundColor};
 });
}
