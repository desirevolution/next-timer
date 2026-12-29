#!/usr/bin/env python3
"""Real multi-tab same-origin Web Locks and storage, mocked audio/notifications."""
from pathlib import Path
from playwright.sync_api import sync_playwright
ROOT=Path(__file__).resolve().parents[1]
UI=ROOT/'internal/server/ui'
URL='https://nexttimer.example.test/'
HTML='''<!doctype html><meta charset="utf-8"><title>NextTimer</title>
<link rel="icon" href="/icons/icon-192.png"><section id="alarm-banner" hidden>
<span id="alarm-count"></span><button id="alarm-ack-all" hidden>Alle bestätigen</button>
<div id="alarm-list"></div></section>'''
INIT="""() => {
  window.freqs=[];window.notifications=[];window.silenced=0;window.blocked=false;window.now=1000000;
  Date.now=()=>window.now;
  class MockAudio {
    constructor(){this.currentTime=0;this.destination={};}
    get state(){return blocked?'suspended':'running';}
    resume(){return Promise.resolve();}
    createOscillator(){return {type:'',frequency:{setValueAtTime(n){freqs.push(n);}},connect(){},start(){},stop(){}};}
    createGain(){return {gain:{setValueAtTime(){},exponentialRampToValueAtTime(){},cancelScheduledValues(){silenced++;}},connect(){}};}
  }
  window.AudioContext=MockAudio;
  window.Notification=class {static permission='granted';constructor(title,options){notifications.push({title,options});}};
  Object.defineProperty(navigator,'serviceWorker',{value:undefined,configurable:true});
  // Hide the SW property entirely for the notification fallback.
  delete Navigator.prototype.serviceWorker;
  delete navigator.serviceWorker;
}"""
# Native mock only for side effects; storage events and navigator.locks are real.
with sync_playwright() as pw:
    browser=pw.chromium.launch(headless=True,executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    context=browser.new_context()
    errors=[]
    def route(r):
        path=r.request.url.split('?')[0].removeprefix(URL)
        if path in ('','index.html'):r.fulfill(body=HTML,content_type='text/html')
        elif path.startswith('js/') and (UI/path).is_file():r.fulfill(body=(UI/path).read_text(),content_type='text/javascript')
        elif path.startswith('icons/') and (UI/path).is_file():r.fulfill(body=(UI/path).read_bytes(),content_type='image/png')
        else:r.fulfill(status=404,body='')
    context.route('**/*',route)
    context.add_init_script('('+INIT+')()')
    def open_tab(blocked=False,no_locks=False,no_idb=False):
        p=context.new_page();p.set_default_timeout(6000)
        p.on('pageerror',lambda e:errors.append(str(e)))
        p.goto(URL)
        assert p.evaluate("typeof navigator.locks?.request==='function'"),'native Web Locks required'
        if no_locks:p.evaluate("Object.defineProperty(navigator,'locks',{value:undefined})")
        if no_idb:p.evaluate("Object.defineProperty(window,'indexedDB',{value:undefined})")
        assert p.evaluate('isSecureContext')
        p.evaluate("""async blockedValue=>{
          blocked=blockedValue;
          window.alarms=await import('/js/alerts.js');
          alarms.initBrowserAlarms();
          alarms.unlockAudio();
          window.finish=(id,repeat='until_ack',extra={})=>alarms.alertFinished({
            id,created_at_ms:123,local:false,name:'Timer '+id,
            alarm:{tone:'digital',volume:.3,visual:true,system:true,repeat,...extra}});
          window.record=id=>JSON.parse(localStorage.getItem('nexttimer.browser-alarm.v2:server:'+id+':123'));
        }""",blocked)
        return p
    a,b=open_tab(),open_tab()
    def wait_for(p,fn,arg=None):
        p.wait_for_function(fn,arg=arg)
    def both_visible(id):
        for p in (a,b):wait_for(p,"id=>document.querySelector('#alarm-list').textContent.includes('Timer '+id)",id)
    def both_gone(id):
        for p in (a,b):wait_for(p,"id=>!document.querySelector('#alarm-list').textContent.includes('Timer '+id)",id)
    def effects(p):
        return p.evaluate('({sounds:Math.floor(freqs.length/3),notifications:notifications.length,silenced})')
    def counts(pages):
        return tuple(sum(effects(p)[key] for p in pages) for key in ('sounds','notifications'))
    def check_counts(pages,sounds,notifications):
        pages[0].wait_for_timeout(450)
        assert counts(pages)==(sounds,notifications),[effects(p) for p in pages]
    def advance(pages,ms):
        for p in pages:p.evaluate('ms=>now+=ms',ms)
        pages[0].wait_for_timeout(550)
    # Both SSE deliveries and duplicate delivery in one tab. Use locks held by
    # a third page to force both completions to queue before either can write.
    gate=open_tab(blocked=True)
    gate.evaluate("Notification.permission='denied'")
    gate.evaluate("""() => {
      navigator.locks.request('nexttimer.browser-alarm.v2:server:x:123',()=>new Promise(r=>window.releaseGate=r));
    }""")
    wait_for(gate,'typeof releaseGate==="function"')
    a.evaluate("()=>{void finish('x');void finish('x')}")
    b.evaluate("()=>{void finish('x')}")
    gate.evaluate('releaseGate()')
    both_visible('x')
    check_counts([a,b,gate],1,1)
    gate.close()
    # A second simultaneous completion has its own record and effects.
    b.evaluate("()=>{void finish('y');void finish('y')}")
    a.evaluate("()=>{void finish('y')}")
    both_visible('y');check_counts([a,b],2,2)
    assert a.evaluate("record('x').played===1 && record('y').played===1")
    # Determine the owner of x, then ack from the other tab.
    owner=a if a.evaluate('freqs.length')>=b.evaluate('freqs.length') else b
    peer=b if owner==a else a
    peer.locator('[data-ack="server:x:123"]').click()
    both_gone('x')
    assert a.evaluate("record('x').acknowledged")
    both_visible('y')
    advance([a,b],10000)
    check_counts([a,b],3,2) # only y repeats
    b.locator('#alarm-ack-all').click()
    both_gone('y')
    advance([a,b],30000);check_counts([a,b],3,2)
    # Fresh tab/reload doesn't replay previously acknowledged completions.
    c=open_tab();c.evaluate('now=1040000')
    c.evaluate("()=>{void finish('x');void finish('y')}")
    check_counts([a,b,c],3,2)
    assert c.locator('#alarm-banner').is_hidden()
    c.close()
    # Three cycles, a tab closes after first cycle. One remaining eligible tab
    # must continue the two outstanding cycles without a second notification.
    a.evaluate("blocked=false;");b.evaluate("blocked=true;")
    a.evaluate("()=>{void finish('three','three')}")
    both_visible('three')
    check_counts([a,b],4,3)
    assert a.evaluate("record('three').played===1")
    assert a.evaluate('freqs.includes(784)')
    old=effects(a)
    a.close()
    b.evaluate('blocked=false')
    advance([b],3000)
    wait_for(b,"record('three').played===2")
    advance([b],3000)
    wait_for(b,"record('three').played===3")
    assert effects(b)['notifications']+old['notifications']==3
    assert effects(b)['sounds']+old['sounds']==6
    advance([b],2000)
    assert b.locator('#alarm-banner').is_hidden()
    # Blocked audio never consumes a cycle; second audio-ready tab claims it.
    b.evaluate('blocked=true')
    b.evaluate("()=>{void finish('blocked','until_ack')}")
    wait_for(b,"record('blocked')!==null")
    assert b.evaluate("record('blocked').played===0")
    b_before=effects(b)
    c=open_tab();c.evaluate('now=1048000')
    wait_for(c,"record('blocked').played===1")
    check_counts([b,c],b_before['sounds']+1,b_before['notifications'])
    # Reload restores the pending sequence, not the first sound/notification.
    before=effects(c)
    c.close()
    c=open_tab();c.evaluate('now=1048000')
    assert c.locator('[data-ack="server:blocked:123"]').is_visible()
    check_counts([c],0,0)
    advance([b,c],10000)
    wait_for(c,"record('blocked').played===2")
    assert effects(c)['sounds']==1 and effects(c)['notifications']==0
    b.locator('#alarm-ack-all').click()
    wait_for(c,'document.querySelector("#alarm-banner").hidden')
    assert effects(c)['silenced']>=3
    # Explicitly muted and visual-off alarms must not produce effects.
    c.evaluate("()=>{void finish('muted','once',{tone:'none',visual:false,system:false})}")
    wait_for(c,"record('muted')!==null")
    assert c.locator('#alarm-banner').is_hidden()
    check_counts([c],1,0)
    # Upgrade legacy until-ack record without replaying system notification.
    c.evaluate("""localStorage.setItem('nexttimer.pending-browser-alarms.v1',JSON.stringify([
      {key:'local:legacy:5',name:'Legacy',started:1058000,alarm:{tone:'none',repeat:'until_ack',visual:true,system:true,volume:.6}}
    ]))""")
    d=open_tab();d.evaluate('now=1058000')
    wait_for(d,'document.querySelector("#alarm-list").textContent.includes("Legacy")')
    check_counts([d],0,0)
    d.locator('#alarm-ack-all').click()
    wait_for(c,'document.querySelector("#alarm-banner").hidden')
    d.reload()
    d.evaluate("""async()=>{now=1058000;window.alarms=await import('/js/alerts.js');alarms.initBrowserAlarms();}""")
    d.wait_for_timeout(400)
    assert d.locator('#alarm-banner').is_hidden()
    assert not errors,errors
    for p in (b,c,d):p.close()
    # HTTP / unsupported Web Locks: IndexedDB serializes the same transitions.
    # Both tabs independently observe the same completion.
    a,b=open_tab(no_locks=True),open_tab(no_locks=True)
    a.evaluate('now=1060000');b.evaluate('now=1060000')
    a.evaluate("()=>{void finish('fallback')}")
    b.evaluate("()=>{void finish('fallback')}")
    both_visible('fallback');check_counts([a,b],1,1)
    b.evaluate("()=>{void finish('fallback')}")
    check_counts([a,b],1,1)
    b.locator('#alarm-ack-all').click();both_gone('fallback')
    assert not errors,errors
    a.close();b.close()
    # If both coordination APIs are unavailable, do not claim exact-once.
    # Visuals and acknowledgement still sync via shared storage.
    a,b=open_tab(no_locks=True,no_idb=True),open_tab(no_locks=True,no_idb=True)
    a.evaluate('now=1070000');b.evaluate('now=1070000')
    a.evaluate("()=>{void finish('uncoordinated')}")
    both_visible('uncoordinated')
    a.wait_for_timeout(450)
    assert all(1<=n<=2 for n in counts([a,b]))
    before=counts([a,b])
    b.evaluate("()=>{void finish('uncoordinated')}")
    check_counts([a,b],*before)
    b.locator('#alarm-ack-all').click();both_gone('uncoordinated')
    assert not errors,errors
    context.close()
    # Real standalone app modules, two pages with shared timer/storage state.
    # Only the tab detecting expiry needs to call alertFinished.
    static=ROOT/'dist/static'
    context=browser.new_context(service_workers='block',locale='de-DE')
    def route_app(r):
        path=r.request.url.split('?')[0].removeprefix(URL) or 'index.html'
        target=static/path
        if not target.is_file():r.fulfill(status=404,body='');return
        kind={'.js':'text/javascript','.css':'text/css','.html':'text/html','.png':'image/png','.webmanifest':'application/manifest+json'}.get(target.suffix,'application/octet-stream')
        r.fulfill(body=target.read_bytes(),content_type=kind)
    context.route('**/*',route_app)
    context.add_init_script('('+INIT+')()')
    a,b=context.new_page(),context.new_page()
    for p in (a,b):
        p.set_default_timeout(6000);p.on('pageerror',lambda e:errors.append(str(e)))
        p.goto(URL)
        p.wait_for_function('document.querySelector("#quick-input")!==null')
    a.locator('#open-settings').click()
    a.locator('#settings-alarm-section > summary').click()
    a.locator('#global-repeat').select_option('until_ack')
    a.locator('#global-tone').select_option('digital')
    a.locator('[data-close-dialog=settings-dialog]').first.click()
    a.locator('#quick-input').fill('1s Lokaler Abschluss')
    a.locator('#quick-start').click()
    wait_for(b,'document.querySelector("#hero-name").textContent==="Lokaler Abschluss"')
    advance([a,b],1100)
    for p in (a,b):
        wait_for(p,'document.querySelector("#alarm-list").textContent.includes("Lokaler Abschluss")')
    check_counts([a,b],1,1)
    b.locator('#alarm-ack-all').click()
    for p in (a,b):wait_for(p,'document.querySelector("#alarm-banner").hidden')
    advance([a,b],10000)
    check_counts([a,b],1,1)
    assert not errors,errors
    context.close();browser.close()
print('R5.5 Web Locks + IndexedDB: concurrent tabs, ack, handoff, blocked audio, reload, fallback and standalone app OK')
