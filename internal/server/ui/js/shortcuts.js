export function initShortcuts({quickInput,quickError,isRecentOpen,closeRecent,resetRecentSelection,
  focusQuickInput,focusTimer,selectTimer,autoFocus,toggleFullscreen,exitFullscreen,closeTimerMenu,lastCompletedTimer,repeat,toggle,confirmStop}) {
  // Esc works across the main screen, including buttons, favorites and the
  // advanced timer options. Open dialogs retain native Escape-to-close.
  document.addEventListener('keydown',event=>{
    if(event.defaultPrevented || event.repeat || event.isComposing ||
       event.altKey || event.ctrlKey || event.metaKey || document.querySelector('dialog[open]')) return;
    if(event.key==='Escape') {
      event.preventDefault();
      if(closeTimerMenu())return;
      if(isRecentOpen()){closeRecent();return;}
      if(exitFullscreen())return;
      if(event.target===quickInput && (quickInput.value || quickError.textContent)) {
        resetRecentSelection();
        quickInput.value='';
        quickInput.dispatchEvent(new Event('input',{bubbles:true}));
        return;
      }
      // No special timer focus mode: leaving any focused control makes global
      // arrows available. From the unfocused page Esc returns to quick entry.
      if(event.target===document.body || event.target===document.documentElement) focusQuickInput(true);
      else if(document.activeElement instanceof HTMLElement) document.activeElement.blur();
      return;
    }
    // Keep native caret / range / selector navigation intact. Elsewhere the
    // left/right arrows cycle the displayed timer without a special focus mode.
    if(event.target.closest('.timer-menu[open]'))return;
    if(event.target.closest('input,textarea,select,[contenteditable="true"],[role="slider"],[role="spinbutton"],[role="radiogroup"],[role="listbox"],[role="tablist"]'))return;
    if(event.key==='ArrowLeft' || event.key==='ArrowRight') {
      if(!focusTimer())return;
      event.preventDefault();
      selectTimer(event.key==='ArrowLeft'?-1:1);
      return;
    }
    const key=event.key.toLowerCase();
    if(key==='a' && focusTimer()) {event.preventDefault();autoFocus();}
    else if(key==='f' && focusTimer()) {event.preventDefault();toggleFullscreen();}
    else if(key==='n') {event.preventDefault();focusQuickInput(true);}
    else if(event.key==='?' || (event.code==='Slash' && event.shiftKey)) {event.preventDefault();document.getElementById('shortcuts-dialog').showModal();}
    else if(key==='r' && lastCompletedTimer()) {
      event.preventDefault();repeat();
    }
    else if(key==='p' && focusTimer()) {
      event.preventDefault();
      const timer=focusTimer();
      toggle(timer);
    } else if(key==='s' && focusTimer()) {event.preventDefault();confirmStop(focusTimer().id);}
  });
}
