export function slugify(value){return value.normalize('NFKD').replace(/[\u0300-\u036f]/g,'').toLowerCase().replace(/[^a-z0-9]+/g,'-').replace(/^-+|-+$/g,'').slice(0,150).replace(/-+$/,'');}
export function formSnapshot(form){return JSON.stringify([...new FormData(form)].filter(([name])=>name!=='_token'));}
