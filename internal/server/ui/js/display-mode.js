// Device-local display preference; deliberately separate from timer state/backup.
const WAKE_KEY='nexttimer.wake-lock.v1';

export function initDisplayMode($) {
  const root=document.documentElement;
  const sun=$('wake-lock'), status=$('wake-status'), fullscreen=$('fullscreen-toggle');
  const supported=typeof navigator.wakeLock?.request==='function';
  let enabled=false, running=false, pageActive=true, lock=null, pending=false, failed='';
  try {enabled=localStorage.getItem(WAKE_KEY)==='true';} catch {}
  sun.hidden=!supported;
  const wanted=()=>supported&&enabled&&running&&pageActive&&document.visibilityState==='visible';
  function paintWake(){
    sun.setAttribute('aria-pressed',String(enabled));
    sun.classList.toggle('wake-active',!!lock&&!lock.released);
    sun.title=enabled?'Bildschirm wach halten ausschalten':'Bildschirm wach halten';
    const label=lock&&!lock.released?'Bildschirm bleibt an':failed==='denied'?'Bildschirm-Wachschutz verweigert oder nicht verfügbar':failed==='released'?'Bildschirm-Wachschutz vom Browser beendet':pending&&wanted()?'Bildschirm-Wachschutz wird aktiviert …':'Bildschirm-Wachschutz wartet auf laufenden Timer';
    status.hidden=!supported||!enabled;
    if(status.textContent!==label)status.textContent=label;
  }
  function release(){
    const previous=lock;
    lock=null;
    if(previous&&!previous.released)void previous.release().catch(()=>{});
  }
  async function reconcile(){
    if(!wanted()){release();failed='';paintWake();return;}
    if(lock?.released)lock=null;
    if(lock||pending){paintWake();return;}
    pending=true;failed='';paintWake();
    try{
      const acquired=await navigator.wakeLock.request('screen');
      // Visibility or timer state may have changed during the permission request.
      if(!wanted()){if(!acquired.released)void acquired.release().catch(()=>{});return;}
      if(acquired.released){failed='released';return;}
      lock=acquired;
      acquired.addEventListener('release',()=>{
        if(lock!==acquired)return;
        lock=null;failed=wanted()?'released':'';paintWake();
        // OS or browser may have revoked the lock (e.g. low battery).
        // Retry on a new lifecycle transition or explicit toggle, never in a loop.
      });
    }catch{failed=wanted()?'denied':'';}
    finally{pending=false;paintWake();}
  }
  function setRunning(value){
    if(running===value)return;
    running=value;void reconcile();
  }
  sun.addEventListener('click',()=>{
    enabled=!enabled;
    try{localStorage.setItem(WAKE_KEY,String(enabled));}catch{}
    void reconcile();
  });
  document.addEventListener('visibilitychange',()=>void reconcile());
  window.addEventListener('pagehide',()=>{pageActive=false;void reconcile();});
  window.addEventListener('pageshow',()=>{pageActive=true;void reconcile();});
  window.addEventListener('storage',e=>{
    if(e.key!==WAKE_KEY&&e.key!==null)return;
    try{enabled=localStorage.getItem(WAKE_KEY)==='true';}catch{return;}
    void reconcile();
  });
  paintWake();

  // Use one existing timer surface for both modes. Fullscreen the document,
  // not the timer panel, so native dialogs and completion banners stay usable.
  let focused=false, entering=false, nativeActive=false;
  function paintFocus(value){
    focused=value;
    root.classList.toggle('timer-fullscreen',value);
    fullscreen.setAttribute('aria-pressed',String(value));
    fullscreen.querySelector('use').setAttribute('href',value?'#icon-minimize':'#icon-maximize');
    const label=value?'Vollbild verlassen (Esc)':'Vollbild (F)';
    fullscreen.title=label;fullscreen.setAttribute('aria-label',label);
    if(value)window.scrollTo(0,0);
  }
  function exit(){
    if(!focused)return false;
    paintFocus(false);
    if(document.fullscreenElement===root)void document.exitFullscreen().catch(()=>{});
    return true;
  }
  function toggle(){
    if(focused){exit();return;}
    if($('focus-panel').hidden||$('focus-panel').classList.contains('idle'))return;
    paintFocus(true);
    fullscreen.focus({preventScroll:true});
    if(entering||typeof root.requestFullscreen!=='function'||document.fullscreenEnabled===false||document.fullscreenElement)return;
    entering=true;
    // Calling synchronously preserves the user activation. CSS mode remains
    // usable on browsers without Fullscreen API or if permission is denied.
    try{
      Promise.resolve(root.requestFullscreen()).then(()=>{
        if(!focused&&document.fullscreenElement===root)return document.exitFullscreen();
      }).catch(()=>{}).finally(()=>{entering=false;});
    }catch{entering=false;}
  }
  document.addEventListener('fullscreenchange',()=>{
    if(document.fullscreenElement===root)nativeActive=true;
    else if(nativeActive){nativeActive=false;if(focused)paintFocus(false);}
  });
  fullscreen.addEventListener('click',toggle);
  return {setRunning,toggle,exit,hasTimer(value){if(!value)exit();}};
}
