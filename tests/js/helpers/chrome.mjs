import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {existsSync} from 'node:fs';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {delimiter,join} from 'node:path';

export async function chrome(t){
 const candidates=process.env.CHROME_BIN?[process.env.CHROME_BIN]:[
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  ...process.env.PATH.split(delimiter).flatMap(path=>['google-chrome','google-chrome-stable','chromium','chromium-browser'].map(name=>join(path,name)))
 ];
 const binary=candidates.find(existsSync);
 assert.ok(binary,'Install Chrome/Chromium or set CHROME_BIN to run the browser regressions');
 const profile=await mkdtemp(join(tmpdir(),'gumchord-browser-'));
 const child=spawn(binary,['--headless','--no-startup-window','--mute-audio','--remote-debugging-pipe','--no-first-run','--no-default-browser-check','--disable-background-networking','--disable-extensions',...(process.platform==='linux'?['--no-sandbox','--disable-dev-shm-usage']:[]),`--user-data-dir=${profile}`],{stdio:['ignore','ignore','pipe','pipe','pipe']});
 const closed=new Promise(resolve=>child.once('close',resolve));
 t.after(async()=>{child.kill();await closed;await rm(profile,{recursive:true,force:true});});
 const browser=chromeConnection(child);
 await browser.send('Browser.getVersion');
 return browser;
}

export function chromeConnection(child,{timeoutMs=10000}={}){
 let nextID=0,buffer='',stderr='';
 let stopped;
 const pending=new Map();
 const fail=error=>{stopped=error;for(const item of pending.values()){clearTimeout(item.timer);item.reject(error);}pending.clear();};
 child.stderr.on('data',data=>{stderr=(stderr+data).slice(-2000);});
 child.on('error',fail);
 child.once('close',()=>fail(new Error(`Chrome closed: ${stderr}`)));
 child.stdio[3].on('error',fail);
 child.stdio[4].on('error',fail);
 child.stdio[4].on('data',chunk=>{
  buffer+=chunk.toString();
  let end;
  while((end=buffer.indexOf('\0'))!==-1){
   let message;
   try{message=JSON.parse(buffer.slice(0,end));}catch{fail(new Error('Invalid Chrome protocol response'));return;}
   buffer=buffer.slice(end+1);
   const item=pending.get(message.id);
   if(!item)continue;
   pending.delete(message.id);clearTimeout(item.timer);
   if(message.error)item.reject(new Error(JSON.stringify(message.error)));else item.resolve(message.result);
  }
 });
 return {send(method,params={},sessionId){return new Promise((resolve,reject)=>{
  if(stopped){reject(stopped);return;}
  const id=++nextID;
  const timer=setTimeout(()=>{pending.delete(id);reject(new Error(`Chrome timed out: ${method}; ${stderr||'no browser diagnostics'}`));},timeoutMs);
  pending.set(id,{resolve,reject,timer});
  child.stdio[3].write(JSON.stringify({id,method,params,...(sessionId?{sessionId}:{})})+'\0',error=>{if(error)fail(error);});
 });}};
}
