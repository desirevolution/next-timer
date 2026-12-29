// Browser alarms are best effort: a closed tab/PWA cannot play scheduled audio.
const DEFAULTS_KEY = 'nexttimer.browser-alarm-defaults.v1';
// Each completion has an independent record; unrelated timers never compete
// for a read/modify/write of a shared list. Keep the v1 keys read-only for
// restoring acknowledged-by-old-version history and pending alarms.
const RECORD_PREFIX = 'nexttimer.browser-alarm.v2:';
const SEEN_KEY = 'nexttimer.alerted.v1';
const PENDING_KEY = 'nexttimer.pending-browser-alarms.v1';
const RETENTION_MS = 86400000;
const TONES = ['none','gong','bell','digital','alert'];
const REPEATS = ['once','three','until_ack'];
const BASE = Object.freeze({tone:'bell',repeat:'once',visual:true,system:true,volume:0.6});
// A repeat is a short audible pattern followed by silence, not one continuous tone.
const THREE_INTERVAL_MS = 3000;
const UNTIL_ACK_INTERVAL_MS = 10000;
const MIN_ALARM_WINDOW_MS = 2000;
let audioContext;
let automaticAudioAttempted=false;
let nextAudioTime = 0;
const active = new Map();
const audioByAlarm = new Map();
const records = new Map(); // in-memory mirror, also the storage-failure fallback
const claiming = new Set();
const acknowledging = new Set();
let storageFailed=false, locksFailed=false, pageActive=true;
let gateDB, gateFailed=false, warnedUncoordinated=false;
let renderedKey;
let lastPrune=0;
let onChange = () => {};
// The tab alarm is purely visual. It never controls the browser alarm itself.
let tabInitialized = false;
let normalTitle = 'NextTimer';
let normalIcon = '';
let iconElement = null;
let tabAlarmVisible = false;
let tabPulse = false;

function updateTabAlarm() {
  if (!tabInitialized) return;
  // Only use the browser tab as a secondary indicator when the page is hidden.
  // A red icon is persistent; title animation is deliberately non-essential
  // because background timers may be throttled or suspended by the browser.
  const pending = [...active.values()].filter(a => a.alarm.visual);
  if (!document.hidden || pending.length === 0) {
    if (tabAlarmVisible) {
      document.title = normalTitle;
      if (iconElement) iconElement.setAttribute('href', normalIcon);
      tabAlarmVisible = false;
    }
    return;
  }
  if (!tabAlarmVisible) {
    if (iconElement) iconElement.setAttribute('href', new URL('../icons/icon-alarm.png', import.meta.url).href);
    tabAlarmVisible = true;
    tabPulse = false;
  }
  const label = pending.length === 1
    ? `${pending[0].name.slice(0, 48)} fertig!`
    : `${pending.length} Timer fertig!`;
  document.title = `${tabPulse ? '◉' : '●'} ${label} – ${normalTitle}`;
}
function toggleTabTitle() {
  if (!tabAlarmVisible) return;
  tabPulse = !tabPulse;
  updateTabAlarm();
}

export const canNotify = () => 'Notification' in window && window.isSecureContext;
export const permission = () => canNotify() ? Notification.permission : 'unsupported';
export async function requestNotifications() {
  if (!canNotify()) throw Error('Systembenachrichtigungen benötigen HTTPS oder localhost und einen unterstützten Browser.');
  return Notification.requestPermission();
}
const clamp = n => Math.min(1,Math.max(0,Number(n)||0));
const valid = a => a && typeof a === 'object' && TONES.includes(a.tone) && REPEATS.includes(a.repeat) &&
  typeof a.visual === 'boolean' && typeof a.system === 'boolean';
export function getDefaults() {
  try {
    const v = JSON.parse(localStorage.getItem(DEFAULTS_KEY)||'null');
    if (valid(v)) return {...v,volume:Number.isFinite(v.volume)?clamp(v.volume):BASE.volume};
  } catch {}
  return {...BASE};
}
export function saveDefaults(options) {
  if (!valid(options)) throw Error('Ungültige Browser-Alarmeinstellungen.');
  const clean = {...options,volume:clamp(options.volume)};
  localStorage.setItem(DEFAULTS_KEY,JSON.stringify(clean));
  return clean;
}
export function resolveAlarm(timer={}) {
  const global = getDefaults();
  const local = valid(timer.alarm) ? timer.alarm : null;
  const resolved = {...global,...local};
  // Old profiles without a volume continue to inherit this browser's level.
  resolved.volume = local && Number.isFinite(local.volume) ? clamp(local.volume) : global.volume;
  // Preserve the intent of pre-profile favorites, which had two booleans.
  if (!local) {
    if (timer.sound === false) resolved.tone='none';
    if (timer.notify === false) {resolved.visual=false;resolved.system=false;}
  }
  return resolved;
}
export function unlockAudio() {
  automaticAudioAttempted=true;
  try {
    audioContext ??= new (window.AudioContext || window.webkitAudioContext)();
    if (audioContext.state === 'suspended') audioContext.resume().catch(()=>{});
  } catch {}
}
function audioReady() {
  if(!audioContext&&!automaticAudioAttempted)unlockAudio();
  // Do not claim a cycle on an audio-blocked tab. A user gesture can resume
  // its context later; another audible tab remains free to claim the cycle.
  return audioContext?.state==='running';
}
function note(type,frequency,start,duration,volume) {
  const osc=audioContext.createOscillator(),gain=audioContext.createGain();
  osc.type=type;
  osc.frequency.setValueAtTime(frequency,start);
  gain.gain.setValueAtTime(0.0001,start);
  gain.gain.exponentialRampToValueAtTime(Math.max(.0002,volume),start+.02);
  gain.gain.exponentialRampToValueAtTime(.0001,start+duration);
  osc.connect(gain);gain.connect(audioContext.destination);
  osc.start(start);osc.stop(start+duration+.02);
  return gain;
}
const patterns = {
  gong:[['sine',440,0,.95,.16],['sine',660,.015,.65,.055],['sine',880,.04,.42,.027]],
  bell:[['sine',880,0,.35,.17],['sine',1320,.035,.28,.07],['sine',1100,.47,.38,.14],['sine',1650,.49,.23,.045]],
  digital:[['square',784,0,.11,.085],['square',784,.20,.11,.085],['square',1046,.40,.20,.085]],
  alert:[['triangle',740,0,.14,.17],['triangle',988,.22,.14,.17],['triangle',740,.44,.14,.17],['triangle',988,.66,.20,.17]]
};
// The visual alert and the audible repeat schedule use the same duration.
export function alarmWindowMs(alarm) {
  if (alarm.repeat === 'until_ack') return Infinity;
  const pattern = patterns[alarm.tone];
  const soundMs = pattern ? Math.max(...pattern.map(([, , offset, duration]) => offset + duration)) * 1000 : 0;
  const lastCycleMs = Math.max(MIN_ALARM_WINDOW_MS, soundMs);
  return (alarm.repeat === 'three' ? 2 * THREE_INTERVAL_MS : 0) + lastCycleMs;
}
export function playFinishSound(tone='bell',volume=0.6) {
  if (tone==='none' || !patterns[tone] || volume<=0) return;
  unlockAudio();
  if (!audioContext) return;
  if (audioContext.state === 'suspended') {
    audioContext.resume().then(() => schedulePattern(tone,volume)).catch(()=>{});
  } else schedulePattern(tone,volume);
}
function schedulePattern(tone,volume,alarmKey=null) {
  if (audioContext?.state !== 'running') return;
  const start=Math.max(audioContext.currentTime+.012,nextAudioTime);
  const items=patterns[tone];
  for (const [wave,freq,offset,duration,level] of items) {
    const gain=note(wave,freq,start+offset,duration,clamp(volume)*level);
    if (alarmKey) {
      if (!audioByAlarm.has(alarmKey)) audioByAlarm.set(alarmKey,new Set());
      audioByAlarm.get(alarmKey).add(gain);
      window.setTimeout(() => {
        audioByAlarm.get(alarmKey)?.delete(gain);
        if (audioByAlarm.get(alarmKey)?.size===0) audioByAlarm.delete(alarmKey);
      },Math.max(0,(start+offset+duration-audioContext.currentTime)*1000)+1000);
    }
  }
  nextAudioTime=start+Math.max(...items.map(i=>i[2]+i[3]))+.14;
}
function silenceAlarm(key) {
  const gains=audioByAlarm.get(key);
  if (gains&&audioContext) for(const gain of gains) {
    try {gain.gain.cancelScheduledValues(audioContext.currentTime);gain.gain.setValueAtTime(0.0001,audioContext.currentTime);}catch{}
  }
  audioByAlarm.delete(key);
}
const keyFor = t => `${t.local?'local':'server'}:${t.id}:${t.created_at_ms}`;
// A short exclusive lock protects each record transition, not the lifetime
// of a tab. Every due cycle can be claimed by an available audio-ready tab.
// Commit before side effects: never replay a committed cycle after handoff.
function warnStorage(error){
  if(!storageFailed)console.warn('NextTimer: alarm storage unavailable; cross-tab delivery is best effort.',error);
  storageFailed=true;
}
// IndexedDB read/write transactions are serialized across connections with
// overlapping store scopes, even on HTTP origins without Web Locks. The
// empty store acts only as a gate: alarm data stays in localStorage.
function withIndexedGate(key,fn){
  const idb=window.indexedDB;
  if(!gateFailed&&typeof idb?.open==='function'){
    gateDB??=new Promise((resolve,reject)=>{
      const request=idb.open('nexttimer.alarm-coordination.v1',1);
      request.onupgradeneeded=()=>request.result.createObjectStore('gate');
      request.onerror=()=>reject(request.error);
      request.onblocked=()=>reject(Error('Alarm coordination database blocked'));
      request.onsuccess=()=>{
        const db=request.result;
        if(gateFailed){db.close();return;}
        db.onversionchange=()=>{db.close();gateDB=null;};
        resolve(db);
      };
    });
    let entered=false;
    return gateDB.then(db=>new Promise((resolve,reject)=>{
      const tx=db.transaction('gate','readwrite');
      const request=tx.objectStore('gate').get(key);
      let result;
      request.onsuccess=()=>{
        entered=true;
        try{result=fn();}catch(error){reject(error);}
      };
      tx.oncomplete=()=>resolve(result);
      tx.onabort=()=>reject(tx.error||Error('Alarm coordination transaction aborted'));
      tx.onerror=()=>reject(tx.error||Error('Alarm coordination transaction failed'));
    })).catch(error=>{
      if(entered){console.warn('NextTimer: alarm transition failed',error);return;}
      gateFailed=true;
      return uncoordinated(fn,error);
    });
  }
  return uncoordinated(fn);
}
function uncoordinated(fn,error){
  if(!warnedUncoordinated&&window.navigator){
    warnedUncoordinated=true;
    console.warn('NextTimer: alarm coordination unavailable; cross-tab delivery is best effort.',error??'');
  }
  return fn();
}
function withLock(key,fn) {
  const locks=window.navigator?.locks;
  if(!locksFailed&&typeof locks?.request==='function'){
    // A callback exception must not retry a side effect outside the lock.
    let entered=false;
    try{
      return locks.request(RECORD_PREFIX+key,()=>{entered=true;return fn();}).catch(error=>{
        if(entered){console.warn('NextTimer: alarm transition failed',error);return;}
        locksFailed=true;return withIndexedGate(key,fn);
      });
    }catch{locksFailed=true;}
  }
  return withIndexedGate(key,fn);
}
function parseRecord(raw,key){
  let a;try{a=JSON.parse(raw||'null');}catch{return null;}
  if(!a||a.key!==key||typeof a.name!=='string'||!Number.isFinite(a.started)||!valid(a.alarm)||
    !Number.isInteger(a.played)||a.played<0||(a.nextSound!==null&&!Number.isFinite(a.nextSound))||
    typeof a.notified!=='boolean'||typeof a.acknowledged!=='boolean')return null;
  return {...a,alarm:{...a.alarm,volume:Number.isFinite(a.alarm.volume)?clamp(a.alarm.volume):BASE.volume}};
}
function readRecord(key){
  if(storageFailed)return records.get(key)||null;
  try{return parseRecord(localStorage.getItem(RECORD_PREFIX+key),key);}
  catch(error){warnStorage(error);return records.get(key)||null;}
}
function currentAlarm(a,now=Date.now()){
  return a&&!a.acknowledged&&now<a.started+alarmWindowMs(a.alarm);
}
function expiredRecord(a,now){
  // Until acknowledged means exactly that. Acknowledged and finite records
  // are retained as deduplication tombstones for one day, then removed.
  if(!a.acknowledged&&a.alarm.repeat==='until_ack')return false;
  return now-(a.acknowledgedAt??a.started)>=RETENTION_MS;
}
function applyRecord(key,a){
  if(a)records.set(key,a);else records.delete(key);
  if(currentAlarm(a)&&!acknowledging.has(key))active.set(key,a);
  else {active.delete(key);silenceAlarm(key);}
  render();
}
function writeRecord(a){
  records.set(a.key,a);
  if(!storageFailed)try{localStorage.setItem(RECORD_PREFIX+a.key,JSON.stringify(a));}
  catch(error){warnStorage(error);}
  applyRecord(a.key,a);
}
function scanRecords(){
  const now=Date.now();
  const prune=now-lastPrune>=60000;if(prune)lastPrune=now;
  if(prune)for(const [key,a] of records)if(expiredRecord(a,now))applyRecord(key,null);
  if(storageFailed)return;
  try{
    const keys=[];
    for(let i=0;i<localStorage.length;i++){
      const stored=localStorage.key(i);
      if(stored?.startsWith(RECORD_PREFIX))keys.push(stored.slice(RECORD_PREFIX.length));
    }
    // Snapshot keys before deleting any old records.
    for(const key of keys){
      const a=readRecord(key);
      if(prune&&a&&expiredRecord(a,now)){
        localStorage.removeItem(RECORD_PREFIX+key);applyRecord(key,null);
      }else applyRecord(key,a);
    }
    // A storage event can be missed while a document is frozen.
    for(const key of [...active.keys()])if(!keys.includes(key)&&!readRecord(key))applyRecord(key,null);
  }catch(error){warnStorage(error);}
}
function wasSeenInV1(key){
  try{
    const seen=JSON.parse(localStorage.getItem(SEEN_KEY)||'{}');
    return Number.isFinite(seen?.[key])&&Date.now()-seen[key]<RETENTION_MS;
  }catch{return false;}
}
function restoreV1(){
  let old=[];
  try{old=JSON.parse(localStorage.getItem(PENDING_KEY)||'[]');}catch{}
  for(const a of Array.isArray(old)?old:[]){
    if(typeof a.key!=='string'||typeof a.name!=='string'||!valid(a.alarm)||a.alarm.repeat!=='until_ack'||
      !Number.isFinite(a.started)||Date.now()-a.started>=RETENTION_MS)continue;
    withLock(a.key,()=>{
      const existing=readRecord(a.key);
      if(existing){applyRecord(a.key,existing);return;}
      const alarm={...a.alarm,volume:Number.isFinite(a.alarm.volume)?clamp(a.alarm.volume):BASE.volume};
      writeRecord({key:a.key,name:a.name,started:a.started,alarm,played:0,
        nextSound:alarm.tone==='none'||alarm.volume===0?null:Date.now()+1000,notified:true,acknowledged:false});
    });
  }
}
const escapeHTML=v=>String(v).replace(/[&<>"']/g,ch=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));
function render() {
  const banner=document.getElementById('alarm-banner'), list=document.getElementById('alarm-list');
  if (!banner || !list) return;
  const pending=[...active.values()].filter(a=>a.alarm.visual || a.alarm.repeat==='until_ack');
  const key=JSON.stringify(pending.map(a=>[a.key,a.name,a.alarm.visual,a.alarm.repeat]));
  if(key===renderedKey){updateTabAlarm();return;}
  renderedKey=key;
  banner.hidden=pending.length===0;
  document.getElementById('alarm-count').textContent=pending.length>1?`(${pending.length})`:'';
  document.getElementById('alarm-ack-all').hidden=!pending.some(a=>a.alarm.repeat==='until_ack');
  list.innerHTML=pending.map(a=>{
    const needsAck=a.alarm.repeat==='until_ack';
    return `<div class="alarm-item ${a.alarm.visual?'alarm-visible':''} ${a.alarm.visual?'alarm-pulsing':''}" data-alarm-key="${escapeHTML(a.key)}">
      <span class="alarm-item-name" data-i18n-ignore>${escapeHTML(a.name)}</span>
      ${needsAck?`<button type="button" data-ack="${escapeHTML(a.key)}">Bestätigen</button>`:''}
    </div>`;
  }).join('');
  updateTabAlarm();
  onChange(pending);
}
export function acknowledgeAlarm(key) {
  if(!active.has(key)||acknowledging.has(key))return;
  acknowledging.add(key);
  applyRecord(key,records.get(key)); // silence this tab immediately
  return withLock(key,()=>{
    try{
      const latest=readRecord(key);
      if(latest&&!latest.acknowledged)writeRecord({...latest,acknowledged:true,acknowledgedAt:Date.now(),nextSound:null});
    }finally{acknowledging.delete(key);applyRecord(key,readRecord(key));}
  });
}
export function acknowledgeAll() {
  return Promise.all([...active.values()].filter(a=>a.alarm.repeat==='until_ack').map(a=>acknowledgeAlarm(a.key)));
}
function claimDue(key){
  if(claiming.has(key)||acknowledging.has(key)||!pageActive)return;
  claiming.add(key);
  const done=()=>claiming.delete(key);
  try{
    const result=withLock(key,()=>{
      try{
        const a=readRecord(key);
        if(!currentAlarm(a)||acknowledging.has(key)||!pageActive){applyRecord(key,a);return;}
        const now=Date.now();
        const notify=!a.notified&&a.alarm.system&&permission()==='granted';
        const sound=a.nextSound!==null&&now>=a.nextSound&&audioReady();
        if(!notify&&!sound){applyRecord(key,a);return;}
        const played=a.played+(sound?1:0);
        const nextSound=!sound?a.nextSound:a.alarm.repeat==='once'||(a.alarm.repeat==='three'&&played>=3)?null:
          now+(a.alarm.repeat==='three'?THREE_INTERVAL_MS:UNTIL_ACK_INTERVAL_MS);
        writeRecord({...a,played,nextSound,notified:a.notified||notify});
        if(sound)try{schedulePattern(a.alarm.tone,a.alarm.volume,key);}catch(error){console.warn('NextTimer: alarm audio failed',error);}
        if(notify)void showSystemNotification(a);
      }finally{done();}
    });
    if(result?.finally)void result.finally(done).catch(error=>console.warn('NextTimer: alarm claim failed',error));
  }catch(error){done();console.warn('NextTimer: alarm claim failed',error);}
}
function soundTick() {
  if(!pageActive)return;
  const now=Date.now();
  for(const [key,a] of active) {
    if(!currentAlarm(a,now)){applyRecord(key,a);continue;}
    if((!a.notified&&a.alarm.system&&permission()==='granted')||
      (a.nextSound!==null&&now>=a.nextSound&&audioReady()))claimDue(key);
  }
  if(now-lastPrune>=60000)scanRecords();
}
async function showSystemNotification({key,name}) {
  const title=`${name} – Fertig!`;
  // The browser's notification chime is not the selected NextTimer tone.
  // Suppress it so users hear only the configured in-app alarm sound.
  const options={body:'Der Countdown ist abgelaufen.',tag:`nexttimer-${key}`,icon:new URL('../icons/icon-192.png',import.meta.url).href,silent:true};
  try {
    if('serviceWorker' in navigator){
      const reg=await navigator.serviceWorker.getRegistration();
      if(!currentAlarm(readRecord(key)))return;
      if(reg?.active){await reg.showNotification(title,options);return;}
    }
    if(currentAlarm(readRecord(key)))new Notification(title,options);
  }catch(error){console.warn('Timer-Benachrichtigung:',error);}
}
export function alertFinished(timer) {
  const key=keyFor(timer);
  return withLock(key,()=>{
    const existing=readRecord(key);
    if(existing){applyRecord(key,existing);soundTick();return;}
    if(wasSeenInV1(key))return;
    const alarm=resolveAlarm(timer),now=Date.now();
    writeRecord({key,name:timer.name||'Timer',alarm,started:now,played:0,
      nextSound:alarm.tone==='none'||alarm.volume===0?null:now,notified:false,acknowledged:false});
    soundTick();
  });
}
export function initBrowserAlarms(callback=()=>{}) {
  onChange=callback;
  if (!tabInitialized) {
    normalTitle = document.title;
    iconElement = document.querySelector('link[rel~="icon"]');
    normalIcon = iconElement?.getAttribute('href') ?? '';
    tabInitialized = true;
  }
  scanRecords();
  restoreV1();
  const banner=document.getElementById('alarm-banner');
  banner?.addEventListener('click',e=>{
    const key=e.target.closest('[data-ack]')?.dataset.ack;
    if(key)acknowledgeAlarm(key);
    if(e.target.closest('#alarm-ack-all'))acknowledgeAll();
  });
  render();
  soundTick();
  window.setInterval(soundTick,250);
  window.setInterval(toggleTabTitle,1200);
  window.addEventListener('storage',e=>{
    if(e.key===null){scanRecords();return;}
    if(!e.key.startsWith(RECORD_PREFIX))return;
    const key=e.key.slice(RECORD_PREFIX.length);
    applyRecord(key,readRecord(key));
    soundTick();
  });
  // Release audible notes when a document is cached/navigated away; other
  // tabs claim later uncommitted cycles without replaying prior ones.
  window.addEventListener('pagehide',()=>{
    pageActive=false;
    for(const key of audioByAlarm.keys())silenceAlarm(key);
  });
  window.addEventListener('pageshow',()=>{
    pageActive=true;scanRecords();soundTick();render();
  });
  document.addEventListener('visibilitychange',()=>{
    scanRecords();
    if(!document.hidden&&[...active.values()].some(a=>a.nextSound!==null))unlockAudio();
    soundTick();render();
  });
}
