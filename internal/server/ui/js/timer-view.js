export function createTimerView({$,L,STANDALONE,esc,fmt,durationLabel,button,remaining,icon}) {
  let previousOtherCount=0, renderedTimerKey='';
  const list=$('timers'), section=$('others-section');
  function closeMenu(restore=false){
    const open=list.querySelector('.timer-menu[open]');
    if(!open)return false;
    open.open=false;
    if(restore)open.querySelector('summary').focus();
    return true;
  }
  // Native details supplies the disclosure semantics and Tab navigation.
  // Only one menu can be open; Escape is handled before global shortcuts.
  list.addEventListener('toggle',event=>{
    if(event.target.matches('.timer-menu[open]'))
      for(const menu of list.querySelectorAll('.timer-menu[open]'))
        if(menu!==event.target)menu.open=false;
  },true);
  document.addEventListener('pointerdown',event=>{
    if(!event.target.closest('.timer-menu'))closeMenu();
  });
  section.addEventListener('toggle',()=>{if(!section.open)closeMenu();});
  function drawFocus(focus,timers,last,pinned){
    const mode=$('focus-mode');
    mode.setAttribute('aria-pressed',String(pinned));
    mode.querySelector('use').setAttribute('href',pinned?'#icon-pin':'#icon-unpin');
    mode.setAttribute('aria-label',pinned?'Automatische Timerauswahl aktivieren':'Haupttimer fixieren');
    mode.title=pinned?'Automatische Timerauswahl aktivieren (A)':'Haupttimer fixieren';
    $('focus-mode-label').textContent=pinned?'Fixiert':'Auto';
    $('hero-time').dataset.id=focus?.id||'';
    $('head-status').textContent=focus?(focus.status==='paused'?'Pausiert':focus.local&&!STANDALONE?'Lokal · läuft':'Läuft'):'Bereit';
    const index=focus?timers.findIndex(t=>t.id===focus.id):-1;
    $('focus-position').textContent=focus?`${index+1} von ${timers.length}`:'';
    $('focus-previous').hidden=$('focus-next').hidden=timers.length<2;
    $('hero-name').toggleAttribute('data-i18n-ignore',!!focus);
    $('hero-name').textContent=focus?focus.name:'Noch kein Timer aktiv';
    $('hero-origin').hidden=STANDALONE||!focus?.local;
    $('hero-controls').hidden=!focus;
    $('focus-panel').classList.toggle('idle',!focus);
    $('focus-panel').hidden=!focus&&!last;
    $('repeat-idle').hidden=!!focus||!last;
    if(last){
      $('repeat-last-label').textContent=L('{name} · {duration} wiederholen',
        {name:last.name,duration:durationLabel(last.duration)});
      $('repeat-last').setAttribute('aria-label',L('Letzten Timer {name} wiederholen',{name:last.name}));
    }
    for (const action of ['hero-minus','hero-toggle','hero-plus','hero-stop','hero-favorite']) $(action).dataset.id=focus?.id||'';
    if(focus){$('hero-toggle').dataset.action=focus.status==='paused'?'resume':'pause';$('toggle-symbol').querySelector('use').setAttribute('href',focus.status==='paused'?'#icon-play':'#icon-pause');$('toggle-label').textContent=focus.status==='paused'?'Weiter':'Pause';}
  }

  function updateClock(focus,byID){
    const ms=focus?remaining(focus):0;
    $('focus-panel').classList.toggle('urgent',focus?.status==='running' && ms<=10000);
    const label=focus?fmt(ms):'--:--';
    if($('hero-time').textContent!==label){
      $('hero-time').textContent=label;
      $('hero-time').toggleAttribute('data-long',label.length>5);
    }
    const clockName=L('{time} · Zeit ändern',{time:label});
    if($('hero-time').getAttribute('aria-label')!==clockName)$('hero-time').setAttribute('aria-label',clockName);
    const percent=focus?.duration_ms>0?Math.round(100*Math.max(0,Math.min(1,1-ms/focus.duration_ms))):0;
    if($('hero-progress').getAttribute('aria-valuenow')!==String(percent)){
      $('hero-bar').style.width=percent+'%';
      $('hero-progress').setAttribute('aria-valuenow',String(percent));
    }
    for(const el of $('timers').querySelectorAll('[data-time]')){
      const timer=byID.get(el.dataset.time);
      if(!timer) continue;
      const left=remaining(timer), text=fmt(left);
      if(el.textContent!==text) el.textContent=text;
      el.classList.toggle('urgent',timer.status==='running'&&left<=10000);
    }
  }
  function drawOthers(active,focus){
    // Finished timers are announced by the completion banner, not moved to the active list.
    const timers=active.filter(t=>t!==focus);
    $('timer-count').textContent=timers.length;
    section.hidden=timers.length===0;
    if (timers.length === 0) $('others-section').open = false;
    else if (previousOtherCount === 0) $('others-section').open = true;
    previousOtherCount = timers.length;
    const key=JSON.stringify([document.documentElement.lang,timers.map(t=>[t.id,t.name,t.local,t.status])]);
    if(key===renderedTimerKey)return;
    renderedTimerKey=key;
    const previous=list.querySelector('.timer-menu[open]');
    const openID=previous?.dataset.id;
    const focused=document.activeElement;
    const focusedRow=focused?.closest('.timer-row');
    const focusedID=focusedRow?.dataset.id;
    const focusedAction=focused?.dataset.action;
    const wasSummary=focused?.matches('.timer-menu > summary');
    list.innerHTML=timers.map(t=>`<div class="timer-row" data-id="${esc(t.id)}">
      <button type="button" class="timer-show" data-action="show-timer" data-id="${esc(t.id)}" title="Diesen Timer groß anzeigen">
        <span class="timer-row-name"><strong data-i18n-ignore>${esc(t.name)}</strong><span class="timer-meta">${t.local&&!STANDALONE?'Nur in diesem Browser · ':''}${t.status==='paused'?'Pausiert':'Läuft'}</span></span>
        <span class="remaining" data-time="${esc(t.id)}">${fmt(remaining(t))}</span>
      </button>
      <div class="timer-right">${t.status==='running'?button('pause',icon('pause'),t.id,'Pausieren'):button('resume',icon('play'),t.id,'Fortsetzen')}
        ${button('stop',icon('x'),t.id,'Timer beenden','danger')}
        <details class="timer-menu" data-id="${esc(t.id)}">
          <summary aria-label="${esc(L('Weitere Aktionen für {name}',{name:t.name}))}" title="Weitere Timeraktionen">${icon('more')}</summary>
          <div class="timer-menu-actions">
            ${button('adjust',icon('plus')+'<span>1 Min.</span>',t.id,'Eine Minute hinzufügen')}
            <button type="button" data-action="adjust" data-delta="-1m" data-id="${esc(t.id)}" aria-label="Eine Minute abziehen">${icon('minus')}<span>1 Min.</span></button>
            ${button('save-as-favorite',icon('star')+'<span>Als Favorit speichern</span>',t.id,'Als Favorit speichern')}
          </div>
        </details>
      </div>
    </div>`).join('');
    const rowFor=id=>[...list.querySelectorAll('.timer-row')].find(row=>row.dataset.id===id);
    if(openID&&section.open){
      const menu=rowFor(openID)?.querySelector('.timer-menu');
      if(menu)menu.open=true;
    }
    if(focusedID && section.open){
      const row=rowFor(focusedID);
      const replacement=wasSummary?row?.querySelector('.timer-menu > summary'):
        [...(row?.querySelectorAll('button[data-action]')||[])].find(el=>
          el.dataset.action===focusedAction&&el.dataset.delta===focused.dataset.delta);
      (replacement||row?.querySelector('.timer-show')||$('hero-time')).focus({preventScroll:true});
    }
  }
  return {drawFocus,drawOthers,updateClock,closeMenu};
}
