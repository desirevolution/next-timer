export function createFavoritesView({$,L,STANDALONE,esc,durationLabel,button,icon}) {
  let renderedFavKey='';
  const groupOf = fav => (fav.group||'').trim();
  // The server defines creation order; the default group is always displayed last.
  function favoriteGroups(current) {
    const groups=new Map();
    for(const name of current.groups||[]) {
      if(name) groups.set(name.toLowerCase(),{name,items:[]});
    }
    const ungrouped={name:'',items:[]};
    for(const fav of current.templates||[]){
      const name=groupOf(fav), key=name.toLowerCase();
      if(!name){ungrouped.items.push(fav);continue;}
      if(!groups.has(key)) groups.set(key,{name,items:[]});
      groups.get(key).items.push(fav);
    }
    return [...groups.values(),ungrouped].filter(g=>g.items.length);
  }
  function favoriteCard(fav,sorting){
    const badge=fav.shortcut?`<span class="favorite-shortcut" title="${esc(L('Mit #{number} in der Eingabe starten',{number:fav.shortcut}))}">#${esc(fav.shortcut)}</span>`:'';
    if(!sorting)return `<article class="fav-card" data-id="${esc(fav.id)}"><button class="fav-start" type="button" data-action="start-fav" data-id="${esc(fav.id)}" aria-label="${esc(L(fav.shortcut?'{name}, {duration}, Schnellstart #{number}, starten':'{name}, {duration}, starten',{name:fav.name,duration:durationLabel(fav.duration),number:fav.shortcut}))}"><span class="fav-name" data-i18n-ignore>${esc(fav.name)}</span>${badge}<span class="fav-duration">${esc(durationLabel(fav.duration))}</span>${fav.browser_only&&!STANDALONE?'<span class="fav-local">Nur Browser</span>':''}</button></article>`;
    return `<article class="fav-card" data-id="${esc(fav.id)}"><div class="sort-main"><button type="button" class="drag-handle" aria-label="${esc(L('Favorit {name} sortieren',{name:fav.name}))}" title="${esc(L('Ziehen oder Pfeiltasten verwenden'))}" aria-keyshortcuts="ArrowUp ArrowDown ArrowLeft ArrowRight" aria-describedby="fav-hint">${icon('grip')}</button><div class="sort-details"><div class="sort-name"><span data-i18n-ignore>${esc(fav.name)}</span> ${badge}</div><div class="sort-duration">${esc(durationLabel(fav.duration))}${fav.browser_only&&!STANDALONE?' · <span>Lokal</span>':''}</div></div></div><div class="sort-actions">${button('edit-fav',icon('pencil'),fav.id,'Favorit bearbeiten')}${button('delete-fav',icon('x'),fav.id,'Favorit löschen','delete')}</div></article>`;
  }
  function reveal(button){
    button.focus({preventScroll:true});
    button.scrollIntoView({block:'nearest',inline:'nearest'});
  }
  function focusFavorite(id,action){
    const card=[...$('favorites').querySelectorAll('.fav-card')].find(el=>el.dataset.id===id);
    const target=action==='drag-handle'?card?.querySelector('.drag-handle'):
      [...(card?.querySelectorAll('button[data-action]')||[])].find(el=>el.dataset.action===action);
    reveal(target||card?.querySelector('button')||$('sort-toggle'));
  }
  function focusGroup(name,action){
    const group=[...$('favorites').querySelectorAll('.favorite-group')].find(el=>el.dataset.group===name);
    const buttons=[...(group?.querySelectorAll('.group-actions button:not(:disabled)')||[])];
    const target=buttons.find(el=>el.dataset.action===action);
    const opposite=action==='group-up'?'group-down':action==='group-down'?'group-up':'rename-group';
    reveal(target||buttons.find(el=>el.dataset.action===opposite)||buttons[0]||$('sort-toggle'));
  }
  function render(current,sorting,dragSort,force){
    const favs=current.templates||[];
    $('fav-count').textContent=favs.length;
    const key=JSON.stringify([favs,current.groups,sorting,document.documentElement.lang]);
    if(!force && renderedFavKey===key)return;
    if(dragSort.isDragging()&&!force)return;
    const focused=document.activeElement;
    const focusID=focused?.closest('.fav-card')?.dataset.id;
    const groupName=focused?.closest('.group-actions')?focused.dataset.group:null;
    const action=focused?.classList.contains('drag-handle')?'drag-handle':focused?.dataset.action;
    renderedFavKey=key;
    $('favorites').classList.toggle('sorting',sorting);
    $('sort-toggle').querySelector('use').setAttribute('href',sorting?'#icon-check':'#icon-pencil');
    $('sort-desktop-label').textContent=sorting?'Fertig':'Favoriten bearbeiten';
    $('sort-mobile-label').textContent=sorting?'Fertig':'Bearbeiten';
    $('sort-toggle').setAttribute('aria-label',sorting?'Fertig':'Favoriten bearbeiten');
    $('sort-toggle').setAttribute('aria-pressed',String(sorting));
    $('fav-hint').hidden=!sorting;
    $('fav-hint').textContent=sorting?'Am Griff ziehen oder mit ↑ / ↓ sortieren.':'';
    const groups=favoriteGroups(current), namedCount=groups.filter(g=>g.name).length;
    $('favorites').innerHTML=favs.length?groups.map((g,index)=>`<section class="favorite-group" data-group="${esc(g.name)}" aria-label="${esc(g.name?L('Gruppe {name}',{name:g.name}):L('Standard'))}">
      ${namedCount?`<div class="favorite-group-heading"><div class="group-label"><h3 ${g.name?'data-i18n-ignore':''}>${esc(g.name||'Standard')}</h3><span class="group-count">${g.items.length}</span></div><span class="group-rule" aria-hidden="true"></span>${sorting&&g.name?`<div class="group-actions"><button type="button" data-action="new-fav-group" data-group="${esc(g.name)}" aria-label="${esc(L('Favorit in Gruppe {name} hinzufügen',{name:g.name}))}" title="Favorit hinzufügen">${icon('plus')}</button><button type="button" data-action="group-up" data-group="${esc(g.name)}" aria-label="${esc(L('Gruppe {name} nach oben',{name:g.name}))}" title="Gruppe nach oben" ${index===0?'disabled':''}>${icon('up')}</button><button type="button" data-action="group-down" data-group="${esc(g.name)}" aria-label="${esc(L('Gruppe {name} nach unten',{name:g.name}))}" title="Gruppe nach unten" ${index===namedCount-1?'disabled':''}>${icon('arrowdown')}</button><button type="button" class="group-rename-button" data-action="rename-group" data-group="${esc(g.name)}" aria-label="${esc(L('Gruppe {name} umbenennen',{name:g.name}))}">${icon('pencil')}<span>Umbenennen</span></button></div>`:''}</div>`:''}
      <div class="favorites-grid">${g.items.map(f=>favoriteCard(f,sorting)).join('')}</div></section>`).join(''):'<p class="empty">Noch keine Favoriten. Lege deinen ersten Favoriten an.</p>';
    const opts=(current.groups||[]).map(n=>`<option value="${esc(n)}"></option>`).join('');
    $('favorite-group-options').innerHTML=opts;
    renderGroupPicks(groups);
    if(focusID)focusFavorite(focusID,action);
    else if(groupName)focusGroup(groupName,action);
  }
  function renderGroupPicks(items) {
    const groups=items.filter(g=>g.name).map(g=>g.name);
    const field=$('edit-group'), container=$('edit-group-quick');
    container.hidden=groups.length===0;
    container.innerHTML=groups.map(name=>`<button type="button" class="group-quick-button" data-group-choice="edit" data-group-name="${esc(name)}" aria-pressed="${String(field.value.trim().toLocaleLowerCase()===name.toLocaleLowerCase())}" data-i18n-ignore>${esc(name)}</button>`).join('');
  }
  function highlightGroupPicks(prefix) {
    const selected=$(prefix+'-group').value.trim().toLocaleLowerCase();
    for(const button of $(prefix+'-group-quick').querySelectorAll('[data-group-choice]')) {
      button.setAttribute('aria-pressed',String(button.dataset.groupName.toLocaleLowerCase()===selected));
    }
  }
  return {render,highlightGroupPicks,focusFavorite,focusGroup};
}
