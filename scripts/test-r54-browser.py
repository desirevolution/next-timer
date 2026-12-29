#!/usr/bin/env python3
"""Display lifecycle, permission failures, focus mode and native fullscreen."""
from pathlib import Path
import re
from playwright.sync_api import sync_playwright
root=Path(__file__).resolve().parents[1]
quick=root/'scripts/test-quick-start-browser.py'
ns={'__file__':str(quick)}
exec(quick.read_text().split('with sync_playwright() as pw:')[0],ns)
mock="""() => {
  const d=new Map();
  Object.defineProperty(window,'localStorage',{value:{getItem:k=>d.get(k)??null,setItem:(k,v)=>d.set(k,''+v),removeItem:k=>d.delete(k)}});
  let visible='visible';
  Object.defineProperty(document,'visibilityState',{get:()=>visible});
  window.visibility=v=>{visible=v;document.dispatchEvent(new Event('visibilitychange'))};
  window.wake={calls:0,releases:0,deny:false,delay:false,pending:null,last:null};
  Object.defineProperty(navigator,'wakeLock',{configurable:true,value:{request:async type=>{
    if(type!=='screen')throw Error('wrong lock');
    wake.calls++;
    if(wake.deny)throw Error('denied');
    if(wake.delay)await new Promise(r=>wake.pending=r);
    const lock=new EventTarget();
    lock.released=false;
    lock.release=async()=>{if(!lock.released){lock.released=true;wake.releases++;lock.dispatchEvent(new Event('release'));}};
    wake.last=lock;
    return lock;
  }}});
  document.documentElement.requestFullscreen=()=>Promise.reject(Error('denied'));
}"""
with sync_playwright() as pw:
    browser=pw.chromium.launch(headless=True,executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    def setup(width,height,variant='mock'):
        page=browser.new_page(viewport={'width':width,'height':height},locale='de-DE',is_mobile=width<500,has_touch=width<500)
        errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
        page.set_default_timeout(6000)
        page.set_content(ns['html'])
        page.evaluate(mock)
        if variant=='unsupported':
            page.evaluate("Object.defineProperty(navigator,'wakeLock',{value:undefined})")
        elif variant=='native':
            page.evaluate("delete document.documentElement.requestFullscreen")
        page.add_script_tag(content=(root/'dist/static/js/i18n.js').read_text())
        page.add_script_tag(content=ns['browser_bundle']())
        return page,errors
    def start(p,s,name):
        p.locator('#quick-input').fill(s+' '+name);p.locator('#quick-start').click()
        p.wait_for_function('(name)=>document.querySelector("#hero-name").textContent===name',arg=name)
    def focus_mode(p,expected):
        p.wait_for_function('(b)=>document.documentElement.classList.contains("timer-fullscreen")===b',arg=expected)
        assert p.locator('.quick-panel').is_visible()!=expected
        assert p.locator('.fav-panel').is_visible()!=expected
    for width,height in [(320,640),(375,667),(390,844),(430,932),(768,1024),(1440,900),(844,390)]:
        page,errors=setup(width,height)
        assert not page.locator('#focus-panel').is_visible()
        start(page,'167h','Langer Timer '+('Ä'*65))
        start(page,'20m','Kaffee')
        assert page.locator('#wake-lock').is_visible()
        assert page.evaluate('wake.calls')==0
        page.locator('#wake-lock').click()
        page.wait_for_function('wake.calls===1 && document.querySelector("#wake-lock").classList.contains("wake-active")')
        page.locator('#fullscreen-toggle').click()
        focus_mode(page,True)
        assert page.locator('#hero-name').inner_text()=='Kaffee'
        assert page.locator('#fullscreen-toggle').get_attribute('aria-pressed')=='true'
        assert not page.locator('#others-section').is_visible()
        page.locator('#focus-previous').click()
        assert page.locator('#hero-name').inner_text().startswith('Langer Timer')
        assert page.locator('#hero-time').inner_text().startswith(('166:','167:'))
        assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
        assert page.locator('#hero-time').evaluate('el=>el.scrollWidth<=el.clientWidth+1')
        for ident in ('fullscreen-toggle','wake-lock','hero-toggle','hero-stop','focus-next','hero-progress'):
            assert page.locator('#'+ident).is_visible(),ident
            assert page.locator('#'+ident).evaluate('el=>{const r=el.getBoundingClientRect();return r.left>=-1&&r.right<=innerWidth+1&&r.bottom<=innerHeight+1}'),(width,height,ident)
        page.locator('#hero-time').click()
        assert page.locator('#adjust-dialog').is_visible()
        page.keyboard.press('Escape')
        assert not page.locator('#adjust-dialog').is_visible()
        focus_mode(page,True)
        page.locator('#hero-toggle').click()
        assert page.locator('#head-status').inner_text()=='Pausiert'
        assert page.evaluate('wake.releases')==0 # other running timer
        page.locator('#focus-next').click();page.locator('#hero-toggle').click()
        page.wait_for_function('wake.releases===1')
        assert page.locator('#wake-lock').get_attribute('aria-pressed')=='true'
        page.locator('#hero-toggle').click()
        page.wait_for_function('wake.calls===2 && !wake.last.released')
        page.evaluate("visibility('hidden')")
        page.wait_for_function('wake.releases===2')
        page.evaluate("visibility('visible')")
        page.wait_for_function('wake.calls===3 && !wake.last.released')
        if width==320:
            page.evaluate("wake.last.release()")
            page.wait_for_function('document.querySelector("#wake-status").textContent.includes("vom Browser beendet")')
            page.wait_for_timeout(600)
            assert page.evaluate('wake.calls')==3
            page.evaluate("visibility('hidden');visibility('visible')")
            page.wait_for_function('wake.calls===4 && !wake.last.released')
            page.evaluate("window.dispatchEvent(new Event('pagehide'))")
            page.wait_for_function('wake.last.released')
            page.evaluate("window.dispatchEvent(new Event('pageshow'))")
            page.wait_for_function('wake.calls===5 && !wake.last.released')
        page.keyboard.press('Escape');focus_mode(page,False)
        page.locator('#fullscreen-toggle').focus();page.keyboard.press('f');focus_mode(page,True)
        page.keyboard.press('n');focus_mode(page,False)
        assert page.locator('#quick-input').evaluate('el=>document.activeElement===el')
        # Ending one of two timers does not leave focus mode.
        page.locator('#fullscreen-toggle').click();focus_mode(page,True)
        page.locator('#hero-stop').click();page.locator('#confirm-ok').click()
        page.wait_for_function('document.querySelector("#hero-name").textContent.startsWith("Langer Timer")')
        focus_mode(page,True)
        page.locator('#hero-stop').click();page.locator('#confirm-ok').click()
        focus_mode(page,False)
        assert page.locator('#repeat-idle').is_visible()
        assert page.evaluate("localStorage.getItem('nexttimer.wake-lock.v1')")== 'true'
        assert not errors,errors
        print('Focus + Wake lifecycle',width,height)
        page.close()
    # Denied permission, delayed request after last pause, preference toggle,
    # retry after new running transition; fullscreen and wake are independent.
    page,errors=setup(375,800)
    start(page,'5m','Test')
    page.evaluate('wake.deny=true')
    page.locator('#wake-lock').click()
    page.wait_for_function('document.querySelector("#wake-status").textContent.includes("verweigert")')
    page.wait_for_timeout(600);assert page.evaluate('wake.calls')==1
    page.evaluate('wake.deny=false;wake.delay=true')
    page.locator('#hero-toggle').click();page.locator('#hero-toggle').click()
    page.wait_for_function('wake.pending!==null')
    page.locator('#hero-toggle').click()
    page.evaluate('wake.delay=false;wake.pending()')
    page.wait_for_function('wake.releases===1')
    page.locator('#hero-toggle').click();page.wait_for_function('wake.calls===3 && !wake.last.released')
    page.locator('#wake-lock').click();page.wait_for_function('wake.releases===2')
    assert page.evaluate("localStorage.getItem('nexttimer.wake-lock.v1')")=='false'
    page.locator('#fullscreen-toggle').click();focus_mode(page,True)
    assert page.evaluate('wake.calls')==3
    page.locator('#fullscreen-toggle').click();focus_mode(page,False)
    page.locator('#open-settings').click();page.locator('#language-select').select_option('en')
    page.locator('[data-close-dialog=settings-dialog]').first.click()
    assert page.locator('#fullscreen-toggle').get_attribute('aria-label')=='Fullscreen (F)'
    assert page.locator('#wake-lock').get_attribute('aria-label')=='Keep screen awake'
    assert not errors,errors
    page.close()
    page,errors=setup(390,800,'unsupported')
    page.locator('#open-settings').click()
    page.locator('#settings-alarm-section > summary').click()
    page.locator('#global-repeat').select_option('until_ack')
    page.locator('[data-close-dialog=settings-dialog]').first.click()
    start(page,'5m','No wake API')
    assert not page.locator('#wake-lock').is_visible()
    page.locator('#fullscreen-toggle').click();focus_mode(page,True)
    # Expiry banner stays reachable in focused view while another timer runs.
    page.keyboard.press('n');start(page,'1s','Kurz')
    page.locator('#fullscreen-toggle').click();focus_mode(page,True)
    page.wait_for_function('!document.querySelector("#alarm-banner").hidden')
    assert page.locator('#alarm-banner').is_visible()
    assert page.locator('#hero-name').inner_text()=='No wake API'
    page.locator('#alarm-list button').first.click()
    assert not page.locator('#alarm-banner').is_visible()
    assert not errors,errors
    page.close()
    # Server snapshot transitions use the same controller. A server timer
    # arriving after startup must acquire automatically when preference is on.
    page=browser.new_page(viewport={'width':390,'height':844},locale='de-DE',is_mobile=True,has_touch=True)
    errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    html=(root/'internal/server/ui/index.html').read_text()
    html=re.sub(r'<script[^>]+src="[^"]+"[^>]*></script>|<link[^>]+(?:rel="(?:stylesheet|manifest|icon)")[^>]*>','',html)
    html=html.replace('</head>',f'<style>{(root/"internal/server/ui/styles.css").read_text()}</style></head>')
    page.set_content(html);page.evaluate(mock)
    page.evaluate("""() => {
      localStorage.setItem('nexttimer.wake-lock.v1','true');
      window.mockState={server_now_ms:Date.now(),timers:[],templates:[],groups:[]};
      window.EventSource=class{static OPEN=1;constructor(){this.readyState=1;window.mockEvents=this;}
        addEventListener(type,fn){this[type]=fn;}};
      window.fetch=async url=>{
        if(url==='/api/state')return new Response(JSON.stringify(mockState),{status:200});
        throw Error('Unexpected '+url);
      };
      window.snapshot=(timers)=>{
        mockState={...mockState,server_now_ms:Date.now(),timers};
        mockEvents.state({data:JSON.stringify({type:'state',state:mockState})});
      };
      window.remote={id:'remote1',name:'Server-Timer',status:'running',created_at_ms:Date.now(),deadline_ms:Date.now()+120000,
        remaining_ms:120000,duration_ms:120000,duration:'2m'};
    }""")
    page.add_script_tag(content=ns['browser_bundle']())
    assert page.evaluate('wake.calls')==0
    page.evaluate('snapshot([remote])')
    page.wait_for_function('wake.calls===1 && !wake.last.released')
    assert page.locator('#wake-lock').get_attribute('aria-pressed')=='true'
    page.locator('#fullscreen-toggle').click();focus_mode(page,True)
    page.evaluate('mockEvents.error()')
    assert page.locator('#connect').is_visible()
    page.evaluate("snapshot([{...remote,status:'paused'}])")
    page.wait_for_function('wake.releases===1')
    page.evaluate('snapshot([remote])')
    page.wait_for_function('wake.calls===2 && !wake.last.released')
    page.evaluate('snapshot([])')
    focus_mode(page,False);page.wait_for_function('wake.releases===2')
    assert not errors,errors
    page.close()
    page,errors=setup(1100,800,'native')
    start(page,'5m','Fullscreen')
    page.locator('#fullscreen-toggle').click();focus_mode(page,True)
    page.wait_for_function('document.fullscreenElement===document.documentElement')
    page.evaluate('document.exitFullscreen()');focus_mode(page,False)
    assert not errors,errors
    page.close();browser.close()
print('R5.4 display, fallback, denial, race, alarms and native fullscreen OK')
