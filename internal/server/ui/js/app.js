import {createStateSync} from './state.js?v=53';
import {createTimerView} from './timer-view.js?v=53';
import {createFavoritesView} from './favorites.js?v=53';
import {initProgressSettings} from './settings.js?v=53';
import {initDisplayMode} from './display-mode.js?v=53';
import {initShortcuts} from './shortcuts.js?v=53';
import {RecentTimers} from './recent-timers.js?v=53';
import {enableFavoriteSorting} from './favorite-sort.js?v=53';
import {createStandaloneAPI} from './standalone-store.js?v=53';
import {LocalTimers, durationMilliseconds, formatDurationText, parseAdjustment, adjustmentRemaining} from './local-timers.js?v=53';
import {parseQuickTimer,parseQuickInput} from './quick-timer.js?v=53';
import {alertFinished, initBrowserAlarms, getDefaults, saveDefaults, permission, requestNotifications, unlockAudio, playFinishSound} from './alerts.js?v=53';

const $ = id => document.getElementById(id);
const STANDALONE = document.documentElement.dataset.mode === 'standalone';
const L = (text, args={}) => window.NextTimerI18n?.t(text, args) ?? text.replace(/\{(\w+)\}/g,(_,key)=>String(args[key]??''));
let standaloneStore;
const esc = value => String(value ?? '').replace(/[&<>"']/g, ch => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[ch]));
const fmt = ms => {
  const seconds = Math.max(0,Math.ceil(ms/1000));
  const h = Math.floor(seconds/3600), m = Math.floor(seconds%3600/60), s = seconds%60;
  return (h?`${String(h).padStart(2,'0')}:`:'')+`${String(m).padStart(2,'0')}:${String(s).padStart(2,'0')}`;
};
// Clock notation for display only; it is not valid timer input.
const durationLabel = raw => {
  const ms = durationMilliseconds(raw);
  return Number.isFinite(ms) ? fmt(ms) : String(raw ?? '');
};
const cacheKey = 'nexttimer.templates-cache.v1';
let cachedJSON;
try { if (!STANDALONE) cachedJSON=localStorage.getItem(cacheKey); } catch {}
let cachedFavorites=[];
try {
  const parsed=JSON.parse(cachedJSON||'[]');
  if(Array.isArray(parsed)) cachedFavorites=parsed;
} catch {}
let serverState = {timers:[],templates:cachedFavorites,server_now_ms:Date.now()};
let current = {...serverState}, skew = 0, sorting = false, editID = null, renameGroup = null, localTimers;
let serverAudioReady = STANDALONE;
const progressScheduler=initProgressSettings($,message);
const displayMode=initDisplayMode($);
const recentTimers = new RecentTimers();
let recentMarkup;
let recentOpen = false, recentIndex = -1, recentDraft = '', recentChoice = null;
// null means automatic selection (soonest running timer); otherwise pin the
// explicitly selected timer until it disappears or finishes.
let manualFocusID = null;
let adjustment=null;

let savingOrder = false;
const remaining = t => t.status==='running'?Math.max(0,t.deadline_ms-(Date.now()+(t.local?0:skew))):t.remaining_ms;
function message(text='',error=false) {const el=$('message');el.textContent=text;el.classList.toggle('error',error);}
function sortStatus(text='',error=false) {const el=$('sort-status');el.textContent=text;el.classList.toggle('error',error);}
async function api(path,method='GET',body) {
  if(STANDALONE) return standaloneStore.api(path,method,body);
  const response = await fetch('/api'+path,{method,headers:body?{'Content-Type':'application/json'}:{},body:body?JSON.stringify(body):undefined});
  if (!response.ok) {const value = await response.json().catch(()=>({error:`HTTP ${response.status}`}));throw Error(value.error||`HTTP ${response.status}`);}
  return response.status===204?null:response.json();
}
async function perform(fn) {
  try {await fn();message();return true;}
  catch(e){message(e.message,true);return false;}
}
let active=[], byID=new Map();
function combine() {
  current={...serverState,timers:[...(serverState.timers||[]),...(localTimers?.all()||[])]};
  byID=new Map(current.timers.map(t=>[t.id,t]));
  active=current.timers.filter(t=>t.status==='running'||t.status==='paused')
    .sort((a,b)=>a.created_at_ms-b.created_at_ms || a.id.localeCompare(b.id));
  // The server's focus may differ: local timers are never sent to AWTRIX.
  draw();
  drawRecent();
}
const {reload, mutate, apply, reconnect} = createStateSync(api, state => {
  serverState=state;
  serverAudioReady=true;
  skew=state.server_now_ms-Date.now();
  if (!STANDALONE) {
    const value=JSON.stringify(state.templates||[]);
    if (value!==cachedJSON) {
      try {localStorage.setItem(cacheKey,value);cachedJSON=value;} catch {}
    }
  }
  combine();
});
function icon(name) {
  return `<svg class="icon" aria-hidden="true" focusable="false"><use href="#icon-${name}"/></svg>`;
}
function button(action,label,id,title,extra='') {
  return `<button type="button" data-action="${action}" data-id="${esc(id)}" class="${extra}" aria-label="${esc(title)}" title="${esc(title)}">${label}</button>`;
}
function focusTimer() {
  const pinned=byID.get(manualFocusID);
  if (pinned && (pinned.status==='running'||pinned.status==='paused')) return pinned;
  manualFocusID=null;
  // Stable creation order resolves ties. Compare deadlines in browser time.
  let first, deadline=Infinity;
  for (const timer of active) {
    if (timer.status!=='running') continue;
    const due=timer.deadline_ms-(timer.local?0:skew);
    if (due<deadline) {first=timer;deadline=due;}
  }
  return first||active[0];
}
function autoFocus(){manualFocusID=null;draw();}
function toggleFocusMode(){
  const focus=focusTimer();
  if(!focus)return;
  if(manualFocusID)autoFocus();
  else{manualFocusID=focus.id;draw();}
}
$('focus-mode').addEventListener('click',toggleFocusMode);
function selectTimer(offset) {
  const timers=active;
  if(!timers.length) return;
  const index=Math.max(0,timers.indexOf(focusTimer()));
  manualFocusID=timers[(index+offset+timers.length)%timers.length].id;
  draw();
}
function lastCompletedTimer(){
  // Server mode follows the shared server completion record. The standalone
  // build has no server, so its own local record is authoritative.
  return STANDALONE?localTimers?.lastFinished:(serverState.last_finished||localTimers?.lastFinished);
}
async function repeatLast(){
  const last=lastCompletedTimer();
  if(!last)throw Error(L('Noch kein beendeter Timer vorhanden'));
  // The server selects its latest completion atomically. Local timers use
  // the immutable configuration captured when they ended.
  if(!STANDALONE && serverState.last_finished){
    const started=await mutate('/repeat','POST');
    if(started?.id){manualFocusID=started.id;draw();}
    return started;
  }
  return startTimer(last.duration,last.name,null,{browser_only:true,sound:last.sound,notify:last.notify,alarm:last.alarm??null});
}
const {render:renderFavorites,highlightGroupPicks,focusFavorite,focusGroup}=createFavoritesView({$,L,STANDALONE,esc,durationLabel,button,icon});
function drawFavorites(force=false){renderFavorites(current,sorting,dragSort,force);}
$('edit-group').addEventListener('input',()=>highlightGroupPicks('edit'));
const view=createTimerView({$,L,STANDALONE,esc,fmt,durationLabel,button,remaining,icon});
function refreshTime(focus=focusTimer()){
  progressScheduler.update(current.timers||[],skew,serverAudioReady);
  view.updateClock(focus,byID);
  updateAdjustment();
}
function draw(){
  const focus=focusTimer();
  view.drawFocus(focus,active,focus?null:lastCompletedTimer(),!!manualFocusID);
  displayMode.hasTimer(!!focus);
  displayMode.setRunning(active.some(t=>t.status==='running'));
  view.drawOthers(active,focus);
  refreshTime(focus);
  drawFavorites();
}
async function saveOrder(path,body,started,finished){
  if(savingOrder)return;
  savingOrder=true;
  $('favorites').setAttribute('aria-busy','true');
  $('sort-toggle').disabled=true;
  sortStatus(started);
  try{await mutate(path,'PUT',body);sortStatus(finished);}
  catch(e){sortStatus(e.message,true);await reload().catch(()=>{});}
  finally{
    savingOrder=false;
    $('favorites').removeAttribute('aria-busy');
    $('sort-toggle').disabled=false;
    // A rejected request or unchanged snapshot must undo optimistic DOM moves.
    drawFavorites(true);
  }
}
async function commitOrder(ids){
  if(savingOrder)return;
  const original=(current.templates||[]).map(x=>x.id);
  if(ids.length===original.length&&ids.every((id,i)=>id===original[i]))return;
  await saveOrder('/templates/order',{ids},'Speichere Reihenfolge …','Reihenfolge gespeichert.');
}
const dragSort=enableFavoriteSorting($('favorites'),commitOrder,()=>drawFavorites(true),()=>sorting&&!savingOrder);
async function moveGroup(name, delta) {
  if(savingOrder||dragSort.isDragging())return;
  const groups=[...(current.groups||[])];
  const index=groups.findIndex(g=>g.toLowerCase()===name.toLowerCase());
  const target=index+delta;
  if(index<0||target<0||target>=groups.length)return;
  [groups[index],groups[target]]=[groups[target],groups[index]];
  await saveOrder('/groups/order',{groups},'Speichere Gruppenreihenfolge …','Gruppenreihenfolge gespeichert.');
}
async function timerControl(id, action, deltaText) {
  const delta=action==='adjust'?(typeof deltaText==='number'?deltaText:parseAdjustment(deltaText||'+1m')):0;
  if(id.startsWith('local-')) {
    return localTimers.control(id,action,delta);
  }
  if(action==='adjust') {
    const normalized=(delta<0?'-':'+')+formatDurationText(Math.abs(delta));
    return mutate('/timers/'+encodeURIComponent(id)+'/adjust','POST',{delta:normalized});
  }
  return mutate('/timers/'+encodeURIComponent(id)+'/'+action,'POST');
}
function activeTimer(id){return active.find(t=>t.id===id);}
function setText(element,value){if(element.textContent!==value)element.textContent=value;}
function updateAdjustment(){
  if(!adjustment||!$('adjust-dialog').open)return null;
  const timer=activeTimer(adjustment.id), input=$('adjust-input');
  let error=adjustment.error||'', next=null, delta=null;
  const left=timer?remaining(timer):0;
  if(!timer||(timer.status==='running'&&left<=0))error=L('Timer ist nicht mehr aktiv.');
  else if(input.value.trim()){
    try{
      delta=parseAdjustment(input.value);
      next=adjustmentRemaining(timer.duration_ms,left,delta);
    }catch(e){error=L(e.message);}
  }
  setText($('adjust-current'),timer?fmt(left):'--:--');
  setText($('adjust-preview'),next===null?'--:--':fmt(next));
  $('adjust-finish').hidden=next!==0;
  setText($('adjust-error'),error);
  if(error)input.setAttribute('aria-invalid','true');else input.removeAttribute('aria-invalid');
  $('adjust-submit').disabled=next===null||!!error||adjustment.pending;
  for(const btn of $('adjust-dialog').querySelectorAll('[data-adjust-delta]'))
    btn.setAttribute('aria-pressed',String(input.value.trim()===btn.dataset.adjustDelta));
  return next===null||error?null:delta;
}
function openAdjustment(id){
  const timer=activeTimer(id);
  if(!timer){message('Timer ist nicht mehr aktiv.',true);return;}
  adjustment={id,pending:false,error:''};
  $('adjust-name').textContent=timer.name;
  $('adjust-input').value='';
  $('adjust-dialog').showModal();
  updateAdjustment();
  $('adjust-dialog').querySelector('[data-adjust-delta]').focus();
}
$('adjust-input').addEventListener('input',()=>{
  if(adjustment)adjustment.error='';
  updateAdjustment();
});
for(const btn of $('adjust-dialog').querySelectorAll('[data-adjust-delta]'))btn.addEventListener('click',()=>{
  $('adjust-input').value=btn.dataset.adjustDelta;
  $('adjust-input').dispatchEvent(new Event('input',{bubbles:true}));
});
$('adjust-dialog').addEventListener('close',()=>{if(!$('adjust-dialog').open)adjustment=null;});
$('adjust-form').addEventListener('submit',async e=>{
  e.preventDefault();
  const session=adjustment;
  if(!session||session.pending)return;
  const delta=updateAdjustment();
  if(delta===null)return;
  session.pending=true;updateAdjustment();
  try{
    await timerControl(session.id,'adjust',delta);
    if(adjustment===session)$('adjust-dialog').close();
    message();
  }catch(e){
    if(adjustment===session){session.error=L(e.message);session.pending=false;updateAdjustment();}
    else message(e.message,true);
  }
});
function profileForm(prefix,alarm=null) {
  const defaults=getDefaults();
  const custom=alarm!==null && alarm!==undefined;
  $(prefix+'alarm-custom').checked=custom;
  const value={...defaults,...alarm};
  $(prefix+'tone').value=value.tone;
  $(prefix+'repeat').value=value.repeat;
  $(prefix+'visual').checked=value.visual;
  $(prefix+'system').checked=value.system;
  $(prefix+'volume').value=Math.round(value.volume*100);
  $(prefix+'volume-label').value=`${Math.round(value.volume*100)} %`;
  $(prefix+'alarm-fields').hidden=!custom;
  if(prefix==='timer-')updateQuickOptions();
}
function profileValues(prefix) {
  if(!$(prefix+'alarm-custom').checked)return null;
  return {tone:$(prefix+'tone').value,repeat:$(prefix+'repeat').value,
    visual:$(prefix+'visual').checked,system:$(prefix+'system').checked,
    volume:Number($(prefix+'volume').value)/100};
}
function formOptions(prefix) {
  return {browser_only:STANDALONE||$(prefix+'browser-only').checked,alarm:profileValues(prefix)};
}
function updateQuickOptions() {
  const options=recentChoice?.options||formOptions('timer-');
  const active=(!STANDALONE&&options.browser_only)||!!options.alarm;
  const toggle=$('quick-options-toggle');
  toggle.classList.toggle('has-options',active);
  const label=active?'Optionen (Sonderoptionen aktiv)':'Optionen';
  toggle.setAttribute('aria-label',label);
  toggle.title=label;
}
$('quick-options').addEventListener('change',updateQuickOptions);
const globalControls=['tone','repeat','visual','system','volume'];
function showGlobalDefaults(){
  const v=getDefaults();
  for(const key of globalControls){const el=$('global-'+key);if(key==='visual'||key==='system')el.checked=v[key];else el.value=key==='volume'?Math.round(v.volume*100):v[key];}
  $('global-volume-label').value=`${Math.round(v.volume*100)} %`;
}
function saveGlobalControls(){
  const v={tone:$('global-tone').value,repeat:$('global-repeat').value,
    visual:$('global-visual').checked,system:$('global-system').checked,volume:Number($('global-volume').value)/100};
  try{saveDefaults(v);$('global-volume-label').value=`${Math.round(v.volume*100)} %`;}
  catch(e){message(e.message,true);}
}
for(const key of globalControls) $('global-'+key).addEventListener('input',saveGlobalControls);
for(const prefix of ['timer-','edit-']){
  $(prefix+'alarm-custom').addEventListener('change',()=>{
    if($(prefix+'alarm-custom').checked)profileForm(prefix,{
      tone:$(prefix+'tone').value,repeat:$(prefix+'repeat').value,
      visual:$(prefix+'visual').checked,system:$(prefix+'system').checked,
      volume:Number($(prefix+'volume').value)/100
    });
    else profileForm(prefix);
  });
}
document.querySelectorAll('[data-preview]').forEach(btn=>btn.addEventListener('click',()=>{
  const prefix=btn.dataset.preview+'-';
  playFinishSound($(prefix+'tone').value,Number($(prefix+'volume').value)/100);
}));
for (const prefix of ['timer-','edit-','global-']) $(prefix+'volume').addEventListener('input',()=>{
  $(prefix+'volume-label').value=`${$(prefix+'volume').value} %`;
});
showGlobalDefaults();profileForm('timer-');profileForm('edit-');
window.addEventListener('storage',event=>{
  if(event.key!=='nexttimer.browser-alarm-defaults.v1')return;
  showGlobalDefaults();
  for(const prefix of ['timer-','edit-'])if(!$(prefix+'alarm-custom').checked)profileForm(prefix);
});

// The idle repeat label is dynamic (name/duration); update it immediately
// when the user switches between German and English.
window.addEventListener('nexttimer-languagechange',()=>requestAnimationFrame(()=>{draw();drawRecent();}));
async function startTimer(duration,name,templateId,options={}){
  const fav=templateId?(current.templates||[]).find(f=>f.id===templateId):null;
  if(templateId&&!fav) throw Error('Favorit nicht gefunden.');
  const config=fav?{browser_only:STANDALONE||!!fav.browser_only,notify:fav.notify!==false,sound:fav.sound!==false,alarm:fav.alarm??null}:{...options,browser_only:STANDALONE||!!options.browser_only};
  const started=config.browser_only
    ? await localTimers.start(fav?fav.name:name,fav?fav.duration:duration,config)
    : await mutate('/timers','POST',fav?{template_id:templateId}:{duration,name,...config});
  // A successful start is recorded with its own configuration, independent of
  // future edits or deletion of the originating favorite.
  // The server saves global starts for all connected clients; only browser-only
  // starts need to be recorded here in localStorage.
  if(config.browser_only)await recentTimers.add({duration:fav?fav.duration:duration,name:fav?fav.name:name,
    options:config});
  if(config.browser_only) drawRecent();
  // An intentional new start must take precedence over an older pinned timer,
  // including a paused one. Do not override manual navigation afterwards.
  if(started?.id) {
    if((current.timers||[]).some(timer=>timer.id===started.id)) {
      manualFocusID=started.id;
      draw();
    }
  }
  return started;
}
// Quick start is a separate, one-line path. The advanced form remains available
// for per-timer alarm settings and saving a favorite.
const quickInput = $('quick-input');
const quickButton = $('quick-start');
const quickError = $('quick-error');
// Only focus a physical-keyboard desktop automatically. On touch devices,
// focusing the input would unnecessarily open the on-screen keyboard.
const desktopKeyboard = () => window.matchMedia?.('(hover: hover) and (pointer: fine)').matches ?? false;
function focusQuickInput(force=false) {
  if ((force || desktopKeyboard()) && !document.querySelector('dialog[open]')) quickInput.focus({preventScroll:true});
}
function setQuickValue(value) {
  quickInput.value=value;
  quickInput.dispatchEvent(new Event('input',{bubbles:true}));
}
function recentEntries() {
  const local=recentTimers.all();
  if(STANDALONE)return local;
  const server=(current.recent||[]).map(v=>({duration:v.duration,name:v.name,
    at:v.started_at_ms-skew,options:{browser_only:false,sound:v.sound,notify:v.notify,alarm:v.alarm||null}}));
  return [...local,...server].sort((a,b)=>(b.at||0)-(a.at||0))
    .filter((v,i,all)=>all.findIndex(x=>JSON.stringify([x.duration,x.name,x.options])===JSON.stringify([v.duration,v.name,v.options]))===i).slice(0,5);
}
function drawRecent() {
  const entries=recentEntries();
  const list=$('recent-list');
  $('recent-toggle').setAttribute('aria-expanded',String(recentOpen));
  $('recent-toggle').disabled=!entries.length;
  $('recent-popover').hidden=!recentOpen||!entries.length;
  const markup=entries.map((entry,i)=>`<button type="button" class="recent-entry${recentIndex===i?' selected':''}" data-recent-index="${i}" aria-label="${esc(L('Timer {name} erneut starten',{name:entry.name||durationLabel(entry.duration)}))}"><span class="recent-entry-name" data-i18n-ignore>${esc(entry.name||L('Ohne Namen'))}</span><span class="recent-entry-duration">${esc(durationLabel(entry.duration))}</span><span class="recent-entry-play" aria-hidden="true">${icon('play')}</span></button>`).join('');
  if(markup!==recentMarkup){list.innerHTML=markup;recentMarkup=markup;}
}
window.addEventListener('storage',event=>{
  if(event.key!=='nexttimer.recent-timers.v1')return;
  recentTimers.refresh();
  if(recentChoice){
    recentIndex=recentEntries().findIndex(entry=>JSON.stringify([entry.duration,entry.name,entry.options])===JSON.stringify([recentChoice.duration,recentChoice.name,recentChoice.options]));
  }
  drawRecent();
});
function closeRecent() {recentOpen=false;drawRecent();}
function resetRecentSelection(){recentIndex=-1;recentChoice=null;updateQuickOptions();}
// The input shows the stored duration in its canonical notation, not the raw
// storage form ("180000ms" or Go's "3m0s") that the history entry carries.
const recentValue = entry => `${formatDurationText(entry.duration)}${entry.name?' '+entry.name:''}`;
function stepRecent(direction){
  const entries=recentEntries();
  if(!entries.length)return false;
  if(recentIndex===-1){
    if(quickInput.value.trim())return false;
    recentDraft=quickInput.value;
    if(direction>0)return false;
    recentIndex=0;
  }else{
    recentIndex+= direction < 0 ? 1 : -1;
    if(recentIndex>=entries.length)recentIndex=entries.length-1;
    if(recentIndex<0){resetRecentSelection();setQuickValue(recentDraft);drawRecent();return true;}
  }
  recentChoice=entries[recentIndex];
  updateQuickOptions();
  setQuickValue(recentValue(recentChoice));
  drawRecent();
  return true;
}
$('recent-toggle').addEventListener('click',()=>{recentOpen=!recentOpen;resetRecentSelection();drawRecent();});
$('recent-list').addEventListener('click',async event=>{
  const target=event.target.closest('[data-recent-index]');if(!target)return;
  const entry=recentEntries()[Number(target.dataset.recentIndex)];if(!entry)return;
  closeRecent();resetRecentSelection();
  if(await perform(()=>startTimer(entry.duration,entry.name,null,entry.options))){
    if(document.activeElement instanceof HTMLElement)document.activeElement.blur();
  }
});
$('recent-clear').addEventListener('click',async()=>{
  await recentTimers.clear();
  if(!STANDALONE){try{await mutate('/recent','DELETE');}catch(e){message(e.message,true);}}
  closeRecent();resetRecentSelection();
});
quickInput.addEventListener('keydown',event=>{
  if(event.isComposing||event.altKey||event.ctrlKey||event.metaKey||event.shiftKey)return;
  if((event.key==='ArrowUp'||event.key==='ArrowDown')&&stepRecent(event.key==='ArrowUp'?-1:1))event.preventDefault();
});
document.addEventListener('pointerdown',event=>{
  if(recentOpen&&!event.target.closest('.quick-history'))closeRecent();
},{passive:true});
drawRecent();
let quickPending = false;
function clearQuickError() {
  quickError.textContent = '';
  quickInput.removeAttribute('aria-invalid');
}
quickInput.addEventListener('input', () => {
  clearQuickError();
  if(recentChoice && quickInput.value!==recentValue(recentChoice))resetRecentSelection();
  if (!quickPending) quickButton.disabled = !quickInput.value.trim();
});
$('quick-form').addEventListener('submit', async event => {
  event.preventDefault();
  if (quickPending) return;
  clearQuickError();
  let entry, favoriteID=null;
  try {
    const value=quickInput.value.trim();
    // An untouched history entry keeps its exact stored duration and name:
    // re-parsing the single input line would treat a name like "5m Sprint" as
    // more duration. Its captured options stay authoritative.
    if(recentChoice && quickInput.value===recentValue(recentChoice)) {
      entry={duration:recentChoice.duration,name:recentChoice.name};
    } else {
      const parsed=parseQuickInput(value);
      if(parsed.kind==='favorite') {
        const favorite=(current.templates||[]).find(f=>f.shortcut===parsed.shortcut);
        if(!favorite) throw Error(`Kein Favorit für ${value} zugewiesen.`);
        favoriteID=favorite.id;
      } else entry={duration:parsed.duration,name:parsed.name};
    }
  }
  catch (error) {
    quickError.textContent = error.message;
    quickInput.setAttribute('aria-invalid', 'true');
    quickInput.focus();
    return;
  }
  quickPending = true;
  quickButton.disabled = true;
  try {
    if(favoriteID) await startTimer('','',favoriteID);
    else await startTimer(entry.duration, entry.name, null, recentChoice?recentChoice.options:formOptions('timer-'));
    resetRecentSelection();
    closeRecent();
    quickInput.value = '';
    $('quick-options').open = false;
    $('timer-browser-only').checked = STANDALONE;
    profileForm('timer-');
    message();
    // Once a timer is started the global timer shortcuts should work right
    // away. Do not steal focus from controls the user navigated to meanwhile.
    if (document.activeElement === quickInput) quickInput.blur();
  } catch (error) {
    quickError.textContent = error.message;
    quickInput.setAttribute('aria-invalid', 'true');
  } finally {
    quickPending = false;
    quickButton.disabled = !quickInput.value.trim();
  }
});
document.querySelectorAll('[data-quick-duration]').forEach(button => button.addEventListener('click', () => {
  resetRecentSelection();
  quickInput.value = button.dataset.quickDuration;
  quickInput.dispatchEvent(new Event('input', {bubbles:true}));
  quickInput.focus();
  quickInput.setSelectionRange(quickInput.value.length,quickInput.value.length);
}));
$('focus-previous').addEventListener('click',()=>selectTimer(-1));
$('focus-next').addEventListener('click',()=>selectTimer(1));
$('new-favorite').addEventListener('click',()=>openFavoriteEditor());
$('settings-repair-link').href=STANDALONE?'pwa-repair.html':'/api/pwa-repair';
function openFavoriteEditor(fav=null,{group="",timer=null}={}) {
  editID=fav?.id||null;
  const source=fav||timer;
  $('dialog-title').textContent=fav?'Favorit bearbeiten':'Neuer Favorit';
  $('edit-submit').textContent=fav?'Änderungen speichern':'Favorit speichern';
  $('edit-name').value=source?.name==='Timer'&&!fav?'':source?.name||'';
  $('edit-duration').value=source ? formatDurationText(source.duration || source.duration_ms) : '';
  $('edit-group').value=fav?.group||group;
  $('edit-shortcut').value=fav?.shortcut||'';
  highlightGroupPicks('edit');
  $('edit-browser-only').checked=STANDALONE||!!source?.browser_only||!!source?.local;
  const defaults=getDefaults();
  const legacy=(!source?.alarm&&(source?.sound===false||source?.notify===false))?{
    tone:source.sound===false?'none':defaults.tone,repeat:defaults.repeat,
    visual:source.notify===false?false:defaults.visual,system:source.notify===false?false:defaults.system,volume:defaults.volume
  }:null;
  profileForm('edit-',source?.alarm??legacy);
  $('favorite-alarm-details').open=Boolean(source?.alarm||legacy);
  if($('favorite-more-options')) $('favorite-more-options').open=false;
  $('edit-error').textContent='';
  $('favorite-dialog').showModal();
  $('edit-name').focus();
}
$('edit-cancel').addEventListener('click',()=>$('favorite-dialog').close());
$('favorite-dialog').addEventListener('close',()=>{
  if(editID&&document.activeElement===document.body)focusFavorite(editID,sorting?'edit-fav':'start-fav');
  editID=null;$('edit-form').reset();$('edit-error').textContent='';
});
$('edit-form').addEventListener('submit',async e=>{
  e.preventDefault();
  $('edit-submit').disabled=true;
  try {
    const name=$('edit-name').value.trim(), duration=$('edit-duration').value.trim();
    if(!name)throw Error('Bitte einen Namen eingeben.');
    if(!duration)throw Error('Bitte eine Dauer eingeben.');
    const normalized=parseQuickTimer(duration);
    if(normalized.name)throw Error('Bitte die Dauer getrennt vom Namen eingeben.');
    const shortcut=$('edit-shortcut').value;
    if(shortcut && (current.templates||[]).some(f=>f.id!==editID && f.shortcut===shortcut))throw Error(`Schnellstart #${shortcut} ist bereits vergeben.`);
    const payload={name,duration:normalized.duration,group:$('edit-group').value.trim(),shortcut,browser_only:STANDALONE||$('edit-browser-only').checked,alarm:profileValues('edit-')};
    const targetID=editID;
    const saved=await mutate(targetID?'/templates/'+encodeURIComponent(targetID):'/templates',targetID?'PUT':'POST',payload);
    $('favorite-dialog').close();
    // Saving can replace the original row. Restore the corresponding action,
    // even after a favorite is moved into another group.
    if(targetID||saved?.id)focusFavorite(targetID||saved.id,sorting?'edit-fav':'start-fav');
  } catch(error) {$('edit-error').textContent=error.message;}
  finally {$('edit-submit').disabled=false;}
});
// Use the *visible* viewport, not the layout viewport behind a soft keyboard.
// Avoid reflow by updating only when the dimensions actually change.
function updateDialogViewport() {
  const v=window.visualViewport;
  const style=document.documentElement.style;
  if(v) {
    style.setProperty('--dialog-viewport-height',`${Math.max(0,v.height)}px`);
    style.setProperty('--dialog-viewport-top',`${v.offsetTop}px`);
  } else {
    style.removeProperty('--dialog-viewport-height');
    style.removeProperty('--dialog-viewport-top');
  }
}
window.visualViewport?.addEventListener('resize',updateDialogViewport);
window.visualViewport?.addEventListener('scroll',updateDialogViewport);
window.addEventListener('resize',updateDialogViewport);
updateDialogViewport();
$('open-settings').addEventListener('click',()=>{$('settings-dialog').showModal();updateDialogViewport();});
for(const id of ['open-shortcuts','settings-shortcuts'])$(id).addEventListener('click',()=>$('shortcuts-dialog').showModal());
document.querySelectorAll('[data-close-dialog]').forEach(button=>button.addEventListener('click',()=>$(button.dataset.closeDialog).close()));
let pendingConfirmation=null;
function confirmAction({title,description,label='Bestätigen',run,danger=true}) {
  pendingConfirmation=run;
  $('confirm-title').textContent=title;
  $('confirm-description').textContent=description;
  $('confirm-ok').textContent=label;
  $('confirm-ok').classList.toggle('danger-button',danger);
  $('confirm-dialog').showModal();
  $('confirm-cancel').focus();
}
// Only two-action confirmation dialogs use horizontal arrow navigation.
// Editing dialogs must keep the arrows for text cursors, selects and sliders.
$('confirm-dialog').addEventListener('keydown',event=>{
  if(event.defaultPrevented || event.repeat || event.isComposing ||
     event.altKey || event.ctrlKey || event.metaKey) return;
  if(event.key==='ArrowLeft' || event.key==='ArrowRight') {
    event.preventDefault();
    $(event.key==='ArrowLeft'?'confirm-cancel':'confirm-ok').focus();
  }
});
$('confirm-cancel').addEventListener('click',()=>$('confirm-dialog').close());
$('confirm-dialog').addEventListener('close',()=>pendingConfirmation=null);
$('confirm-ok').addEventListener('click',()=>{
  const run=pendingConfirmation;
  $('confirm-dialog').close();
  if(run)Promise.resolve().then(run).catch(err=>message(err.message,true));
});
$('group-cancel').addEventListener('click',()=>$('group-dialog').close());
$('group-dialog').addEventListener('close',()=>{
  if(renameGroup&&document.activeElement===document.body)focusGroup(renameGroup,'rename-group');
  renameGroup=null;$('group-error').textContent='';
});
$('group-form').addEventListener('submit',async e=>{
  e.preventDefault();if(!renameGroup)return;
  $('group-submit').disabled=true;
  try {
    const name=$('group-rename').value.trim();
    await mutate('/groups/'+encodeURIComponent(renameGroup),'PUT',{name});
    $('group-dialog').close();focusGroup(name,'rename-group');message('Gruppe umbenannt.');
  } catch(error) {$('group-error').textContent=error.message;}
  finally {$('group-submit').disabled=false;}
});
$('sort-toggle').addEventListener('click',()=>{
  if(savingOrder||dragSort.isDragging())return;
  sorting=!sorting;
  sortStatus();
  drawFavorites(true);
});
function confirmStop(id) {
  const timer=(current.timers||[]).find(t=>t.id===id && (t.status==='running'||t.status==='paused'));
  if(!timer)return;
  confirmAction({title:'Timer beenden?',description:L('„{name}“ ({time} verbleibend) wirklich beenden?',{name:timer.name,time:fmt(remaining(timer))}),label:'Timer beenden',
    run:()=>perform(()=>timerControl(id,'stop'))});
}
initShortcuts({quickInput,quickError,isRecentOpen:()=>recentOpen,closeRecent,resetRecentSelection,
  focusQuickInput:force=>{displayMode.exit();focusQuickInput(force);},focusTimer,selectTimer,autoFocus,toggleFullscreen:displayMode.toggle,exitFullscreen:displayMode.exit,closeTimerMenu:()=>view.closeMenu(true),lastCompletedTimer,repeat:()=>perform(repeatLast),confirmStop,
  toggle(timer){
    perform(()=>timerControl(timer.id,timer.status==='paused'?'resume':'pause'));
  }
});
document.addEventListener('click',e=>{
  const groupButton=e.target.closest('button[data-group-choice]');
  if(groupButton){
    const prefix=groupButton.dataset.groupChoice;
    $(prefix+'-group').value=groupButton.dataset.groupName;
    highlightGroupPicks(prefix);
    return;
  }
  const button=e.target.closest('button[data-action]');
  if(!button)return;
  const {action,id}=button.dataset;
  if(button.closest('#favorites')&&(savingOrder||dragSort.isDragging()))return;
  if(button.closest('.timer-menu'))view.closeMenu(true);
  if(action==='change-time'){openAdjustment(id);return;}
  if(action==='repeat-last') {perform(()=>repeatLast()).then(ok=>{if(ok && document.activeElement===button)button.blur();});return;}
  if(action==='show-timer') {manualFocusID=id;draw();return;}
  if(action==='group-up'||action==='group-down'){moveGroup(button.dataset.group,action==='group-up'?-1:1);return;}
  if(action==='new-fav-group'){openFavoriteEditor(null,{group:button.dataset.group});return;}
  if(action==='rename-group'){renameGroup=button.dataset.group;$('group-rename').value=renameGroup;$('group-dialog').showModal();$('group-rename').focus();$('group-rename').select();return;}
  if(action==='start-fav'){
    if(!sorting){
      perform(()=>startTimer('','',id)).then(success=>{
        if(success && document.activeElement===button)button.blur();
      });
    }
    return;
  }
  if(action==='edit-fav'){
    const fav=(current.templates||[]).find(t=>t.id===id);if(!fav)return;
    openFavoriteEditor(fav);return;
  }
  if(action==='delete-fav'){
    const fav=(current.templates||[]).find(t=>t.id===id);
    if(fav)confirmAction({title:'Favorit löschen?',description:L('„{name}“ wird dauerhaft gelöscht.',{name:fav.name}),label:'Löschen',run:()=>perform(()=>mutate('/templates/'+encodeURIComponent(id),'DELETE'))});
    return;
  }
  if(action==='save-as-favorite'){
    const timer=(current.timers||[]).find(t=>t.id===id);
    if(timer)openFavoriteEditor(null,{timer});
    return;
  }
  if(action==='stop') {confirmStop(id);return;}
  if(action==='adjust'){
    const delta=button.dataset.delta||'+1m';
    perform(()=>timerControl(id,'adjust',delta));return;
  }
  perform(()=>timerControl(id,action));
});
const events=STANDALONE?null:new EventSource('/api/events');
events?.addEventListener('state',e=>{
  try{const event=JSON.parse(e.data);apply(event.state);if(event.type==='finished'&&event.timer)alertFinished(event.timer);$('connect').textContent='Verbunden';$('live').classList.remove('off');}
  catch(error){console.error(error);}
});
events?.addEventListener('error',()=>{reconnect();serverAudioReady=false;$('connect').textContent='Verbinde erneut …';$('live').classList.add('off');});
initBrowserAlarms();
document.addEventListener('pointerdown', unlockAudio, {passive:true});
function updateNotificationButton(){
  const p=permission();
  const action=$('notifications-enable'),status=$('notifications-status');
  action.hidden=p!=='default';
  status.hidden=p==='default';
  status.textContent=p==='granted'?'✓ Benachrichtigungen aktiv':p==='denied'?'Benachrichtigungen blockiert · Freigabe in den Browser-Einstellungen möglich':'Systembenachrichtigungen hier nicht verfügbar';
}
$('notifications-enable').addEventListener('click',async()=>{
  try {await requestNotifications();updateNotificationButton();}
  catch(error){message(error.message,true);}
});
updateNotificationButton();
localTimers=new LocalTimers(combine,t=>alertFinished(t));
if(STANDALONE){
  standaloneStore=createStandaloneAPI(()=>reload().catch(console.warn));
  $('timer-browser-only').checked=true;
  $('edit-browser-only').checked=true;
}
combine();
// Focus the main entry on first load, unless another control already has focus.
if (document.activeElement === document.body) focusQuickInput();
// PWA registration and user-confirmed updates are managed in /pwa-update.js.
window.setInterval(refreshTime,250);
if(!STANDALONE)window.setInterval(()=>{if(events.readyState!==EventSource.OPEN)reload().catch(()=>{});},10000);
reload().catch(()=>{
  if(!STANDALONE)message('Server nicht erreichbar. Lokale Timer funktionieren offline; gespeicherte Favoriten können lokal gestartet werden.',false);
});
if(STANDALONE){
  const backupStatus=(text='',error=false)=>{
    const el=$('backup-status');
    el.hidden=!text;el.textContent=text;el.classList.toggle('error',error);
  };
  $('standalone-import-trigger').addEventListener('click',()=>$('standalone-import').click());
  $('standalone-export')?.addEventListener('click',()=>{
    const data=JSON.stringify({...standaloneStore.exportBackup(localTimers.all()),recent:recentTimers.all(),last_finished:localTimers.lastFinished},null,2);
    const url=URL.createObjectURL(new Blob([data],{type:'application/json'}));
    const a=document.createElement('a');a.href=url;a.download='nexttimer-backup.json';a.click();
    setTimeout(()=>URL.revokeObjectURL(url),1000);
  });
  $('standalone-import')?.addEventListener('change',async e=>{
    const file=e.target.files?.[0];if(!file)return;
    backupStatus();
    try{
      const raw=JSON.parse(await file.text());
      const data=standaloneStore.importBackup(raw);
      confirmAction({title:'Sicherung wiederherstellen?',description:'Alle vorhandenen lokalen Favoriten und Timer werden durch diese Sicherung ersetzt.',label:'Wiederherstellen',danger:true,run:async()=>{
        try{
          await standaloneStore.replaceFavorites(data.favorites);
          await recentTimers.replace(raw.recent || []);
          await localTimers.replace(data.timers,raw.last_finished??null);
          await reload();backupStatus('Sicherung importiert.');
        }catch(error){backupStatus(error.message,true);}
      }});
    }catch(err){backupStatus(err.message,true);}
    finally{e.target.value='';}
  });
}
