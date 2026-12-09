export function isEditable(target) {
 return target instanceof Element && Boolean(target.closest('input,textarea,select,[contenteditable]:not([contenteditable="false"])'));
}
export function isInspectShortcut(event) {
 const key=(event.key??'').toLowerCase();
 return Boolean(key==='f12'||((event.ctrlKey||event.metaKey)&&event.shiftKey&&['i','j','c'].includes(key))||(event.metaKey&&event.altKey&&['i','j','c','u'].includes(key))||(event.ctrlKey&&!event.altKey&&key==='u'));
}
export function protectPublicContent(doc) {
 if(!doc.body.classList.contains('public-page'))return false;
 for(const name of ['copy','cut','dragstart','contextmenu'])doc.addEventListener(name,event=>{if(!isEditable(event.target))event.preventDefault();});
 doc.addEventListener('keydown',event=>{
  if(!isEditable(event.target)&&(isInspectShortcut(event)||((event.ctrlKey||event.metaKey)&&event.key.toLowerCase()==='a')))event.preventDefault();
 });
 return true;
}
if(typeof document!=='undefined')protectPublicContent(document);
