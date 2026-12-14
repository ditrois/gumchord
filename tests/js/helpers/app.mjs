import assert from 'node:assert/strict';
import {execFile,spawn} from 'node:child_process';
import {promisify} from 'node:util';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {createServer} from 'node:net';
import {setTimeout as delay} from 'node:timers/promises';

export async function app(t,{seed=false,admin=false}={}){
 const directory=await mkdtemp(join(tmpdir(),'gumchord-browser-app-'));
 let child;
 t.after(async()=>{if(child){const closed=new Promise(resolve=>{if(child.exitCode!==null||child.signalCode)resolve();else child.once('close',resolve);});child.kill();await closed;}await rm(directory,{recursive:true,force:true});});
 const binary=join(directory,'gumchord'),cwd=new URL('../../../',import.meta.url);
 await promisify(execFile)('go',['build','-o',binary,'.'],{cwd,timeout:30000});
 const listener=createServer();await new Promise(resolve=>listener.listen(0,'127.0.0.1',resolve));const port=listener.address().port;await new Promise(resolve=>listener.close(resolve));
 const url=`http://127.0.0.1:${port}`;
 const env={...process.env,APP_ENV:'testing',APP_DEBUG:'false',APP_KEY:'base64:'+Buffer.alloc(32,1).toString('base64'),APP_URL:url,SERVER_HOST:'127.0.0.1',SERVER_PORT:String(port),DATABASE_URL:'sqlite:'+join(directory,'test.sqlite'),SESSION_DRIVER:'memory',CACHE_STORE:'memory',QUEUE_CONNECTION:'sync',GA_MEASUREMENT_ID:'',GOOGLE_CLIENT_ID:'',GOOGLE_CLIENT_SECRET:'',GUMCHORD_GITHUB_TOKEN:'',OTEL_SDK_DISABLED:'true'};
 if(seed||admin)await promisify(execFile)(binary,['migrate'],{cwd,env,timeout:10000});
 if(seed)await promisify(execFile)(binary,['db:seed','demo'],{cwd,env,timeout:10000});
 if(admin){
  // This known test-only hash belongs solely to the disposable browser database.
  const hash='$2a$04$qDBYMvN/DvC3uhNXLkmPn.F8PbBLybBx2vGbFlpw8ZOdy8zA8yXE.';
  await promisify(execFile)('python3',['-c',"import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); c.execute('insert into users(name,email,password,is_admin,created_at,updated_at)values(?,?,?,?,?,?)',('Synthetic Studio','studio@example.invalid',sys.argv[2],1,'2026-12-14','2026-12-14')); c.commit(); c.close()",join(directory,'test.sqlite'),hash],{timeout:10000});
 }
 child=spawn(binary,['serve'],{cwd,env,stdio:'ignore'});
 for(let i=0;i<100;i++){
  if(child.exitCode!==null)assert.fail('Browser fixture server exited');
  try{const response=await fetch(url+'/up');if(response.ok)return url;}catch{}
  await delay(30);
 }
 assert.fail('Browser fixture server did not start');
}
