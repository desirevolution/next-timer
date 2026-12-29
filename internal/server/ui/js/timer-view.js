export function createTimerView({$,L,STANDALONE,esc,fmt,durationLabel,button,remaining,icon}) {
  let previousOtherCount=0, renderedTimerKey='';
  function drawFocus(focus,timers,last){
    // The timer display is informational, never a focusable control.
    // Its navigation and action buttons remain individually focusable.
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
    if (timers.length === 0) $('others-section').open = false;
    else if (previousOtherCount === 0) $('others-section').open = true;
    previousOtherCount = timers.length;
    const key=JSON.stringify(timers.map(t=>[t.id,t.name,t.local,t.status]));
    if(key===renderedTimerKey)return;
    renderedTimerKey=key;
    $('timers').innerHTML=timers.length?timers.map(t=>`<div class="timer-row"><button type="button" class="timer-show" data-action="show-timer" data-id="${esc(t.id)}" title="Diesen Timer groß anzeigen"><strong data-i18n-ignore>${esc(t.name)}</strong><span class="timer-meta">${t.local&&!STANDALONE?'Nur in diesem Browser · ':''}${t.status==='paused'?'Pausiert':'Läuft'} · Anzeigen</span></button><div class="timer-right"><span class="remaining" data-time="${esc(t.id)}">${fmt(remaining(t))}</span>${t.status==='running'?button('pause',icon('pause'),t.id,'Pausieren'):t.status==='paused'?button('resume',icon('play'),t.id,'Fortsetzen'):''}${t.status!=='finished'?button('adjust','+1m',t.id,'Eine Minute hinzufügen'):''}${button('save-as-favorite',icon('star'),t.id,'Als Favorit speichern','timer-favorite-icon')}${button('stop',icon('x'),t.id,'Timer beenden','danger')}</div></div>`).join(''):'<p class="empty">Keine weiteren Timer.</p>';
  }
  return {drawFocus,drawOthers,updateClock};
}
