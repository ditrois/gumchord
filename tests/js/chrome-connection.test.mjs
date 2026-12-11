import test from 'node:test';
import assert from 'node:assert/strict';
import {EventEmitter} from 'node:events';
import {PassThrough} from 'node:stream';
import {readFile} from 'node:fs/promises';
import {chromeConnection} from './helpers/chrome.mjs';

function fixture(options){
 const child=new EventEmitter();
 child.stderr=new PassThrough();
 child.stdio=[null,null,child.stderr,new PassThrough(),new PassThrough()];
 const sent=[];
 child.stdio[3].on('data',data=>sent.push(JSON.parse(data.toString().replace(/\0$/,''))));
 return {child,sent,browser:chromeConnection(child,options)};
}

test('Chrome startup uses a readiness handshake before callers can create tabs',async()=>{
 const source=await readFile(new URL('./helpers/chrome.mjs',import.meta.url),'utf8');
 assert.ok(source.includes("'--no-startup-window'"));
 assert.ok(source.includes("await browser.send('Browser.getVersion');\n return browser;"));
 const pkg=JSON.parse(await readFile(new URL('../../package.json',import.meta.url),'utf8'));
 assert.equal(pkg.scripts.test,'node --test --test-concurrency=1 tests/js/*.test.mjs');
});

test('Chrome pipe correlates fragmented responses and ignores protocol events',async()=>{
 const {browser,child,sent}=fixture();
 const first=browser.send('Browser.getVersion');
 const second=browser.send('Runtime.evaluate',{expression:'1'},'fixture-session');
 assert.deepEqual(sent,[{id:1,method:'Browser.getVersion',params:{}},{id:2,method:'Runtime.evaluate',params:{expression:'1'},sessionId:'fixture-session'}]);
 child.stdio[4].write('{"method":"Target.targetCreated"}\0{"id":2,"result":{"value":1}}\0{"id":');
 child.stdio[4].write('1,"result":{"product":"Synthetic Chrome"}}\0');
 assert.deepEqual(await first,{product:'Synthetic Chrome'});
 assert.deepEqual(await second,{value:1});
});

test('Chrome protocol errors remain test failures',async()=>{
 const {browser,child}=fixture();
 const result=browser.send('Target.createTarget');
 const rejected=assert.rejects(result,/fixture target failure/);
 child.stdio[4].write('{"id":1,"error":{"message":"fixture target failure"}}\0');
 await rejected;
});

test('Chrome timeouts retain bounded stderr without silently retrying',async()=>{
 const {browser,child,sent}=fixture({timeoutMs:15});
 child.stderr.write('x'.repeat(3000)+'fixture startup stalled');
 await assert.rejects(browser.send('Target.createTarget'),error=>{
  assert.match(error.message,/Chrome timed out: Target.createTarget/);
  assert.match(error.message,/fixture startup stalled/);
  assert.ok(error.message.length<2100);
  return true;
 });
 assert.equal(sent.length,1);
});

for(const reason of ['close','error','input-error','output-error','invalid-json']){
 test(`Chrome ${reason} rejects pending and future requests`,async()=>{
  const {browser,child}=fixture();
  const first=assert.rejects(browser.send('Browser.getVersion'));
  const second=assert.rejects(browser.send('Target.createTarget'));
  if(reason==='close')child.emit('close',1);
  else if(reason==='error')child.emit('error',new Error('synthetic launch failure'));
  else if(reason==='input-error')child.stdio[3].emit('error',new Error('synthetic pipe failure'));
  else if(reason==='output-error')child.stdio[4].emit('error',new Error('synthetic pipe failure'));
  else child.stdio[4].write('not json\0');
  await Promise.all([first,second]);
  await assert.rejects(browser.send('Page.enable'));
 });
}
