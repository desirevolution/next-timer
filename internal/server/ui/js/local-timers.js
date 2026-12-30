import {runExclusive} from './browser-lock.js?v=54';

// Local timers deliberately do not sync with NextTimer's Go service or AWTRIX.
// Wall-clock deadlines survive reloads. Browsers cannot guarantee background alarms.
const KEY = 'nexttimer.local-timers.v1';
const LAST_KEY = 'nexttimer.local-last-finished.v1';
const TTL = 60_000;
const MAX_DURATION = 7 * 24 * 60 * 60 * 1000;

const UNIT_MS = {ms:1,h:3600000,m:60000,s:1000};

// Tolerant duration parser for display and history keys. Unlike the timer
// parser below, it does not enforce the 1s–168h timer range and never throws.
export function durationMilliseconds(value) {
  if (typeof value === 'number') return Number.isFinite(value) ? value : NaN;
  const text = String(value ?? '').trim();
  const parts = [...text.matchAll(/(\d+(?:\.\d+)?)(ms|h|m|s)/g)];
  if (!parts.length || parts.map(p => p[0]).join('') !== text) return NaN;
  const ms = parts.reduce((sum, p) => sum + Number(p[1]) * UNIT_MS[p[2]], 0);
  return Number.isFinite(ms) ? ms : NaN;
}

// Canonical human notation ("3m", "1m30s", "1h30m") accepted by both the JS
// and Go timer parsers. Minimal units, millisecond precision, no spaces.
export function formatDurationText(value) {
  const ms = durationMilliseconds(value);
  if (!Number.isFinite(ms) || ms <= 0) return typeof value === 'string' ? value.trim() : '';
  const total = Math.round(ms), h = Math.floor(total/3600000), m = Math.floor(total/60000)%60,
    s = Math.floor(total/1000)%60, rest = total%1000;
  return `${h?`${h}h`:''}${m?`${m}m`:''}${s?`${s}s`:''}${rest?`${rest}ms`:''}`;
}

export function parseTimerDuration(input) {
  const text = String(input || '').trim();
  const ms = durationMilliseconds(text);
  if (!Number.isFinite(ms)) throw Error('Dauer angeben, z. B. 10m oder 1h30m.');
  if (ms < 1000 || ms > MAX_DURATION) throw Error('Dauer muss zwischen 1s und 168h liegen.');
  return Math.round(ms);
}

// A signed adjustment is parsed once; the same millisecond value is used
// for the preview and both timer engines. Whitespace between units is allowed.
export function parseAdjustment(input) {
  const text=String(input??'').trim();
  if(!/^[+-]\s*(?:\d+(?:\.\d+)?(?:ms|h|m|s)\s*)+$/.test(text))
    throw Error('Zeitänderung mit + oder - angeben, z. B. +2m30s.');
  return (text[0]==='-'?-1:1)*parseTimerDuration(text.slice(1).replace(/\s+/g,''));
}
export function adjustmentRemaining(duration,remain,delta) {
  if(!Number.isFinite(delta)||Math.abs(delta)<1000||Math.abs(delta)>MAX_DURATION)
    throw Error('Dauer muss zwischen 1s und 168h liegen.');
  const next=remain+delta;
  if(next<=0)return 0;
  if(next>MAX_DURATION)throw Error('Maximale Restzeit: 168h.');
  if(duration+delta>MAX_DURATION||duration+delta<1000)
    throw Error('Dauer muss zwischen 1s und 168h liegen.');
  return next;
}

// Use the same shape check for reload and for import, so an accepted backup
// cannot silently disappear (or render invalid timers) on the next reload.
export function validStoredTimer(t){
  return !!t&&typeof t.id==='string'&&t.id.startsWith('local-')&&
    typeof t.name==='string'&&['running','paused','finished'].includes(t.status)&&
    Number.isFinite(t.duration_ms)&&t.duration_ms>=1000&&t.duration_ms<=MAX_DURATION&&
    Number.isFinite(t.remaining_ms)&&t.remaining_ms>=0&&t.remaining_ms<=MAX_DURATION&&
    Number.isFinite(t.created_at_ms)&&Number.isFinite(t.deadline_ms)&&
    (t.status!=='finished'||Number.isFinite(t.finished_at_ms));
}
export class LocalTimers {
  constructor(onChange, onFinish) {
    this.onChange = onChange;
    this.onFinish = onFinish;
    this.timers = this.read();
    this.lastFinished = this.readLastFinished();
    window.addEventListener('storage', e => {
      if (e.key === LAST_KEY) {this.lastFinished=this.readLastFinished();this.onChange();return;}
      if (e.key !== KEY) return;
      this.timers = this.read();
      this.onChange();
    });
    this.interval = window.setInterval(() => this.tick(), 250);
    window.setTimeout(() => this.tick(), 0);
  }
  read(fallback=[]) {
    try {
      const data = JSON.parse(localStorage.getItem(KEY) || '[]');
      if (!Array.isArray(data)) return [];
      return data.filter(validStoredTimer).slice(-100).map(({icon, ...t}) => ({...t,local:true,sound:t.sound!==false,notify:t.notify!==false}));
    } catch { return fallback; }
  }
  readLastFinished() {
    try {
      const item=JSON.parse(localStorage.getItem(LAST_KEY)||'null');
      if(!item || typeof item.name!=='string'|| !Number.isFinite(item.ended_at_ms)||
        item.ended_at_ms<=0 || !Number.isFinite(durationMilliseconds(item.duration)) ||
        durationMilliseconds(item.duration)<1000 || durationMilliseconds(item.duration)>MAX_DURATION) return null;
      return item;
    } catch {return null;}
  }
  restoreLastFinished(item) {
    localStorage.setItem(LAST_KEY,JSON.stringify(item??null));
    this.lastFinished=this.readLastFinished();this.onChange();
  }
  replace(timers,lastFinished) {
    return this.withLatest(()=>{
      this.save(timers);
      this.restoreLastFinished(lastFinished);
    });
  }
  completed(t, ended) {
    if(this.lastFinished && this.lastFinished.ended_at_ms>ended) return;
    const item={name:t.name,duration:`${t.duration_ms}ms`,browser_only:true,
      sound:t.sound!==false,notify:t.notify!==false,alarm:t.alarm??null,ended_at_ms:ended};
    this.lastFinished=item;
    try {localStorage.setItem(LAST_KEY,JSON.stringify(item));}
    catch(error){console.warn('NextTimer: completion could not be persisted',error);}
    this.onChange();
  }
  save(next) {
    try { localStorage.setItem(KEY, JSON.stringify(next)); }
    catch { throw Error('Lokale Timer können nicht gespeichert werden (Browserspeicher voll oder gesperrt).'); }
    this.timers=next;
    this.onChange();
  }
  all() { return this.timers; }
  // Reload under the same cross-tab gate before a read/modify/write. Storage
  // events are asynchronous and cannot by themselves prevent lost updates.
  withLatest(fn) {
    return runExclusive(KEY,()=>{
      const next=this.read(this.timers);
      const changed=JSON.stringify(next)!==JSON.stringify(this.timers);
      this.timers=next;
      this.lastFinished=this.readLastFinished()||this.lastFinished;
      if(changed)this.onChange();
      return fn();
    });
  }
  start(name, duration, options={}) {
    return this.withLatest(()=>this.startLocked(name,duration,options));
  }
  startLocked(name,duration,options) {
    const ms = parseTimerDuration(duration);
    const now = Date.now();
    const t = {id:'local-'+(crypto.randomUUID?.() || `${Date.now()}-${Math.random().toString(36).slice(2)}`),name:(name || '').trim() || 'Timer',duration_ms:ms,
      remaining_ms:ms,deadline_ms:now+ms,created_at_ms:now,finished_at_ms:0,status:'running',local:true,sound:options.sound!==false,notify:options.notify!==false,alarm:options.alarm??null};
    const retained=this.timers.filter(item=>item.status!=='finished'||now-item.finished_at_ms<TTL);
    if(retained.length>=100)throw Error('Maximal 100 lokale Timer möglich.');
    this.save([...retained,t]);
    return t;
  }
  control(id, action, delta = 0) {
    return this.withLatest(()=>this.controlLocked(id,action,delta));
  }
  controlLocked(id,action,delta) {
    const original = this.timers.find(x => x.id === id);
    const t = original && {...original};
    if (!t) throw Error('Lokaler Timer nicht gefunden.');
    const now = Date.now();
    const remain = t.status === 'running' ? Math.max(0,t.deadline_ms-now) : t.remaining_ms;
    if (t.status === 'running' && remain <= 0) this.tickLocked(now);
    if(original.status==='finished') t.status='finished';
    if (action === 'stop') {
      this.save(this.timers.filter(x => x.id !== id));
      if(t.status!=='finished') this.completed(t,now);
      return;
    }
    if (action === 'pause' && t.status === 'running') {t.remaining_ms=remain;t.status='paused';}
    else if (action === 'resume' && t.status === 'paused') {t.deadline_ms=now+t.remaining_ms;t.status='running';}
    else if (action === 'adjust' && (t.status === 'running' || t.status === 'paused')) {
      const next=adjustmentRemaining(t.duration_ms,remain,delta);
      if (next === 0) {t.status='finished';t.remaining_ms=0;t.finished_at_ms=now;
        this.save(this.timers.map(x=>x===original?t:x));
        this.completed(t,now);this.onFinish(t);return;}
      t.remaining_ms=next;
      t.duration_ms+=delta;
      if (t.status === 'running') t.deadline_ms=now+t.remaining_ms;
    } else throw Error('Aktion für den aktuellen Zustand nicht möglich.');
    this.save(this.timers.map(x=>x===original?t:x));
  }
  finish(t, now) {
    if(t.status === 'finished') return;
    const ended=Math.min(now,t.deadline_ms);
    t.status='finished';t.remaining_ms=0;t.finished_at_ms=now;
    this.completed(t,ended);
    this.onFinish(t);
  }
  tick(now=Date.now()) {
    if(this.tickPending||!this.timers.some(t=>t.status==='running'&&t.deadline_ms<=now||
      t.status==='finished'&&now-t.finished_at_ms>=TTL))return;
    const result=this.withLatest(()=>this.tickLocked(now));
    if(result?.finally){
      this.tickPending=true;
      return result.catch(error=>console.warn('NextTimer: local timer tick failed',error)).finally(()=>{this.tickPending=false;});
    }
    return result;
  }
  tickLocked(now) {
    let changed=false;
    for(const t of this.timers) {
      if(t.status === 'running' && t.deadline_ms <= now) {this.finish(t,now);changed=true;}
    }
    const before=this.timers.length;
    this.timers=this.timers.filter(t=>t.status!=='finished'||now-t.finished_at_ms<TTL);
    if(changed||this.timers.length!==before) {
      // Expiration is authoritative even when storage is unavailable.
      try {this.save(this.timers);}
      catch(error){console.warn(error);this.onChange();}
    }
  }
}
