import test from 'node:test';
import assert from 'node:assert/strict';
import {analyticsPage,setupAnalytics} from '../../public/assets/analytics.mjs';

function fixture({href='https://gumchord.com/chord/original-song',id='G-TEST123456',stored=null,blocked=false,dnt='',windowDnt='',disabled=false,storageFails=false}={}){
 const win=new EventTarget(),doc=new EventTarget(),scripts=[],deleted=[];
 const values=new Map([['theme','dark'],['favourites','keep']]);
 if(stored!==null)values.set('gumchord:analytics-consent:v1',stored);
 win.location=new URL(href);win.navigator={globalPrivacyControl:blocked,doNotTrack:dnt};win.doNotTrack=windowDnt;
 win['ga-disable-'+id]=disabled;
 win.localStorage={removeItem:key=>{if(storageFails)throw Error('Blocked');values.delete(key);}};
 const controls={'meta[name="gumchord-ga4"]':{getAttribute:()=>id},'[data-analytics-results]':{getAttribute:()=> '12'}};
 doc.title='Original song — GumChord';doc.referrer='https://example.com/private?email=visitor@example.com#token';
 Object.defineProperty(doc,'cookie',{get:()=>['_ga=123','_ga_TEST123456=456','gumchord_admin_session=keep'].join('; '),set:value=>deleted.push(value)});
 doc.querySelector=selector=>controls[selector]??null;doc.createElement=()=>({});doc.head={append:script=>scripts.push(script)};
 const client=setupAnalytics(win,doc);
 return {win,doc,client,scripts,deleted,values,commands:()=>Array.from(win.dataLayer??[],entry=>Array.from(entry)),events:()=>Array.from(win.dataLayer??[],entry=>Array.from(entry)).filter(entry=>entry[0]==='event')};
}
const consent=choice=>JSON.stringify({version:1,choice,expires:Date.now()+100000});

test('fresh visits and former saved choices automatically load Analytics without site controls',()=>{
 for(const stored of [null,consent('denied'),consent('granted'),'broken json','{"version":1,"choice":"granted","expires":1}']){
  const f=fixture({stored});assert.equal(f.scripts.length,1);assert.equal(f.client.isEnabled(),true);
  assert.equal(f.events().length,1);assert.equal(f.events()[0][1],'page_view');assert.equal(f.client.choose,undefined);
  assert.deepEqual([...f.values],[['theme','dark'],['favourites','keep']]);
 }
});

test('initialisation is idempotent, disables advertising and sends one sanitized pageview',()=>{
 const f=fixture();assert.equal(setupAnalytics(f.win,f.doc),f.client);
 assert.equal(f.scripts.length,1);assert.equal(f.scripts[0].src,'https://www.googletagmanager.com/gtag/js?id=G-TEST123456');assert.equal(f.scripts[0].async,true);
 const config=f.commands().find(c=>c[0]==='config')[2];assert.equal(config.send_page_view,false);assert.equal(config.allow_google_signals,false);assert.equal(config.allow_ad_personalization_signals,false);
 assert.equal(config.cookie_expires,60*86400);assert.equal(config.cookie_update,false);
 assert.deepEqual(f.commands().find(c=>c[0]==='consent'),['consent','default',{ad_storage:'denied',ad_user_data:'denied',ad_personalization:'denied'}]);
 assert.equal(f.events().length,1);assert.equal(f.events()[0][2].page_referrer,'https://example.com');
});

test('search pageviews and counts contain no query, title search text, fragments or form values',()=>{
 const f=fixture({href:'https://gumchord.com/chord?q=visitor%40example.com&email=secret&token=private#access_token=hidden'});
 assert.equal(f.events().filter(c=>c[1]==='catalogue_search').length,1);assert.equal(f.events().find(c=>c[1]==='catalogue_search')[2].results_count,12);
 const commands=JSON.stringify(f.commands());for(const secret of ['visitor@example.com','visitor%40example.com','secret','private','hidden','Original song'])assert.ok(!commands.includes(secret),secret);
 assert.ok(f.events().every(c=>c[2].page_location==='https://gumchord.com/chord'));
 const paginated=fixture({href:'https://gumchord.com/chord?page=2'});assert.equal(paginated.events().length,1);assert.equal(paginated.events()[0][2].page_location,'https://gumchord.com/chord');
});

test('only actual autoscroll starts and allowed event names are measured',()=>{
 const f=fixture();let pressed='false';const target={closest:selector=>selector==='#autoscroll'?{getAttribute:()=>pressed}:null};
 function click(){const e=new Event('click');Object.defineProperty(e,'target',{value:target});f.doc.dispatchEvent(e);}
 click();assert.equal(f.events().length,1);pressed='true';click();assert.equal(f.events().at(-1)[1],'autoscroll_start');
 f.client.track('submit_form',{email:'secret@example.com'});assert.equal(f.events().length,2);assert.ok(!JSON.stringify(f.commands()).includes('secret@example.com'));
});

test('browser privacy signals block Google requests and remove only GA cookies',()=>{
 for(const settings of [{blocked:true},{dnt:'1'},{windowDnt:'1'},{disabled:true}]){
  const f=fixture(settings);assert.equal(f.scripts.length,0);assert.equal(f.client.isEnabled(),false);
  f.client.track('autoscroll_start');assert.deepEqual(f.events(),[]);assert.deepEqual(f.commands(),[]);
  assert.ok(f.deleted.some(c=>c.startsWith('_ga=')));assert.ok(f.deleted.some(c=>c.includes('Domain=gumchord.com')));assert.ok(f.deleted.every(c=>!c.includes('gumchord_admin_session')));
 }
});

test('blocked local storage does not stop automatic Analytics',()=>{
 const f=fixture({storageFails:true});assert.equal(f.scripts.length,1);assert.equal(f.events().length,1);assert.equal(f.client.isEnabled(),true);
});

test('an external Google measurement-disable flag stops subsequent custom events',()=>{
 const f=fixture();const before=f.events().length;f.win['ga-disable-G-TEST123456']=true;
 f.client.track('autoscroll_start');assert.equal(f.events().length,before);assert.equal(f.client.isEnabled(),false);
});

test('private paths, invalid IDs, and unsafe referrers are not collected',()=>{
 for(const path of ['/admin','/auth/google/callback?code=private','/kontak','/request-chord','/api/v1/songs','/chord/song/komentar','/chord/song/private.css'])assert.equal(fixture({href:'https://gumchord.com'+path}).client,null,path);
 for(const id of ['', 'AW-123456789','G-invalid','G-TEST123<script>'])assert.equal(fixture({id}).client,null);
 const p=analyticsPage('https://gumchord.com/','Public title','javascript:alert(1)');assert.equal(p.page_referrer,'');assert.equal(p.page_location,'https://gumchord.com/');
});
