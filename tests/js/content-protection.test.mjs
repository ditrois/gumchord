import test from 'node:test';
import assert from 'node:assert/strict';
import {isInspectShortcut,protectPublicContent} from '../../public/assets/copy.mjs';
globalThis.Element=class {constructor(editable=false){this.editable=editable;}closest(){return this.editable?this:null;}};
function fixture(publicPage=true){const listeners=new Map();const doc={body:{classList:{contains:name=>publicPage&&name==='public-page'}},addEventListener:(name,fn)=>listeners.set(name,fn)};return {doc,listeners};}
function event(extra={}){return {target:new Element(),key:'',prevented:false,preventDefault(){this.prevented=true;},...extra};}
test('public pages block their context menu and common inspection shortcuts',()=>{
 const {doc,listeners}=fixture();assert.equal(protectPublicContent(doc),true);
 for(const name of ['contextmenu','copy','cut','dragstart']){const e=event();listeners.get(name)(e);assert.equal(e.prevented,true,name);}
 for(const keys of [{key:'F12'},{key:'I',ctrlKey:true,shiftKey:true},{key:'j',metaKey:true,altKey:true},{key:'c',ctrlKey:true,shiftKey:true},{key:'u',ctrlKey:true},{key:'U',metaKey:true,altKey:true}]){const e=event(keys);listeners.get('keydown')(e);assert.equal(e.prevented,true,JSON.stringify(keys));}
});
test('form editing, normal navigation and admin pages keep normal browser behavior',()=>{
 const {doc,listeners}=fixture();protectPublicContent(doc);
 for(const name of ['contextmenu','copy','cut','dragstart','keydown']){const e=event({target:new Element(true),key:'a',ctrlKey:true});listeners.get(name)(e);assert.equal(e.prevented,false,name);}
 for(const key of ['Tab','Enter','Escape','ArrowDown']){const e=event({key});listeners.get('keydown')(e);assert.equal(e.prevented,false,key);}
 assert.equal(isInspectShortcut({key:'i'}),false);assert.equal(isInspectShortcut({key:'c',ctrlKey:true}),false);
 const admin=fixture(false);assert.equal(protectPublicContent(admin.doc),false);assert.equal(admin.listeners.size,0);
});
