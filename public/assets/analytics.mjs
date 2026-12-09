const clients=new WeakMap();
const measurementID=/^G-[A-Z0-9]{6,20}$/;
const publicPath=/^\/(?:chord(?:\/[a-z0-9]+(?:-[a-z0-9]+)*)?|artis(?:\/[a-z0-9]+(?:-[a-z0-9]+)*)?|lagu\/[a-z0-9]+(?:-[a-z0-9]+)*|tools\/transpose|tersimpan|tentang|privasi)?$/;
const advertisingDenied={ad_storage:'denied',ad_user_data:'denied',ad_personalization:'denied'};

export function analyticsPage(href,title='',referrer=''){
 const url=new URL(href);
 if(!['https:','http:'].includes(url.protocol)||!publicPath.test(url.pathname))return null;
 let page_referrer='';
 try{const ref=new URL(referrer);if(['https:','http:'].includes(ref.protocol))page_referrer=ref.origin;}catch{}
 return {page_location:url.origin+url.pathname,page_title:url.search?'GumChord — pencarian dan katalog':title.slice(0,200),page_referrer};
}

export function setupAnalytics(win,doc){
 if(clients.has(doc))return clients.get(doc);
 const id=doc.querySelector('meta[name="gumchord-ga4"]')?.getAttribute('content')??'';
 const page=analyticsPage(win.location.href,doc.title,doc.referrer);
 if(!measurementID.test(id)||!page)return null;
 const blocked=()=>win.navigator?.globalPrivacyControl===true||win.navigator?.doNotTrack==='1'||win.doNotTrack==='1'||win['ga-disable-'+id]===true;
 try{win.localStorage.removeItem('gumchord:analytics-consent:v1');}catch{}
 win.dataLayer=win.dataLayer||[];
 function gtag(){win.dataLayer.push(arguments);}
 function clearCookies(){
  const names=doc.cookie.split(';').map(cookie=>cookie.trim().split('=')[0]).filter(name=>/^_ga(?:_[A-Za-z0-9]+)?$/.test(name));
  const domains=win.location.hostname.split('.');
  for(const name of names){
   doc.cookie=`${name}=; Max-Age=0; Path=/; SameSite=Lax`;
   for(let i=0;i<domains.length-1;i++)doc.cookie=`${name}=; Max-Age=0; Path=/; Domain=${domains.slice(i).join('.')}; SameSite=Lax`;
  }
 }
 function track(name){
  if(blocked()||!['page_view','catalogue_search','autoscroll_start'].includes(name))return;
  const safe={send_to:id,...page};
  if(name==='catalogue_search'){
   const count=Number(doc.querySelector('[data-analytics-results]')?.getAttribute('data-analytics-results'));
   if(Number.isSafeInteger(count)&&count>=0)safe.results_count=count;
  }
  gtag('event',name,safe);
 }
 const client={track,isEnabled:()=>!blocked()};
 clients.set(doc,client);
 if(blocked()){
  win['ga-disable-'+id]=true;
  clearCookies();
  return client;
 }
 win.gtag=gtag;
 gtag('consent','default',advertisingDenied);
 gtag('set',{allow_google_signals:false,allow_ad_personalization_signals:false,ads_data_redaction:true,...page});
 gtag('js',new Date());
 gtag('config',id,{...page,send_page_view:false,allow_google_signals:false,allow_ad_personalization_signals:false,cookie_expires:60*24*60*60,cookie_update:false});
 const script=doc.createElement('script');script.async=true;script.src='https://www.googletagmanager.com/gtag/js?id='+id;doc.head.append(script);
 track('page_view');
 if(doc.querySelector('[data-analytics-results]')&&new URL(win.location.href).searchParams.get('q')?.trim())track('catalogue_search');
 doc.addEventListener('click',event=>{const button=event.target?.closest?.('#autoscroll');if(button?.getAttribute('aria-pressed')==='true')track('autoscroll_start');});
 return client;
}

if(typeof window!=='undefined'&&typeof document!=='undefined')setupAnalytics(window,document);
