#!/usr/bin/env python3
"""Real HTTP/Service Worker acceptance, two-tab state changes, and live Go API."""
from pathlib import Path
from tempfile import TemporaryDirectory
from http.server import ThreadingHTTPServer,SimpleHTTPRequestHandler
from threading import Thread
from subprocess import run,Popen,DEVNULL
from urllib.request import urlopen
import os,json,socket,time
from playwright.sync_api import sync_playwright
ROOT=Path(__file__).resolve().parents[1]
class Quiet(SimpleHTTPRequestHandler):
    protocol_version='HTTP/1.1'
    def log_message(self,*args):pass
    def do_GET(self):
        # Both release fixtures may be built in the same second. Do not let
        # SimpleHTTPRequestHandler return 304 for a changed worker in that case.
        if self.headers.get('If-Modified-Since'):del self.headers['If-Modified-Since']
        super().do_GET()
    def end_headers(self):
        if self.path.split('?')[0].endswith('/sw.js'):self.send_header('Cache-Control','no-store')
        super().end_headers()

def wait(p,expr,arg=None,timeout=10000):p.wait_for_function(expr,arg=arg,timeout=timeout,polling=100)
def start(p,text):
    p.locator('#quick-input').fill(text);p.locator('#quick-form').evaluate('el=>el.requestSubmit()')
def favorite(p,name,group,shortcut=''):
    p.locator('#new-favorite').click();p.locator('#edit-name').fill(name);p.locator('#edit-duration').fill('5m');p.locator('#edit-group').fill(group)
    if shortcut:p.locator('#edit-shortcut').select_option(shortcut)
def gate(p,key):
    p.evaluate("key=>{void navigator.locks.request(key,()=>new Promise(r=>window.releaseGate=r));}",key)
    wait(p,'typeof releaseGate==="function"')
def release(p):p.evaluate('releaseGate();delete window.releaseGate')
def storage_count(p,key,n):
    wait(p,'([key,n])=>JSON.parse(localStorage.getItem(key)||"[]").length===n',[key,n])
def select_lang(p,lang):
    p.locator('#open-settings').click();p.locator('#language-select').select_option(lang)
    p.locator('[data-close-dialog=settings-dialog]').first.click()

with TemporaryDirectory() as temp,sync_playwright() as pw:
    tmp=Path(temp);root=tmp/'public';root.mkdir()
    for version in ('r56-a','r56-b'):
        run(['python3',str(ROOT/'scripts/build-static.py'),'--output',str(tmp/version),'--version',version],check=True)
    (root/'next-timer').symlink_to(tmp/'r56-a',target_is_directory=True)
    ThreadingHTTPServer.request_queue_size=128
    server=ThreadingHTTPServer(('127.0.0.1',0),lambda *a,**kw:Quiet(*a,directory=root,**kw))
    Thread(target=server.serve_forever,daemon=True).start()
    url=f'http://127.0.0.1:{server.server_port}/next-timer/'
    browser=pw.chromium.launch(headless=True,executable_path=os.environ.get('CHROMIUM_PATH','/usr/bin/chromium'),args=['--no-sandbox'])
    context=browser.new_context(viewport={'width':1100,'height':820},locale='de-DE')
    errors=[];requests=[]
    def new():
        p=context.new_page();p.set_default_timeout(10000);p.on('pageerror',lambda e:errors.append(str(e)))
        p.on('request',lambda r:requests.append(r.url) if '/api/' in r.url else None)
        p.goto(url);wait(p,'!!navigator.serviceWorker.controller',timeout=30000)
        return p
    a,b=new(),new()
    # Gate intentionally queues two starts and two favorite writes in separate tabs.
    gate(a,'nexttimer.local-timers.v1')
    start(a,'168h '+'Ä'*80);start(b,'10m '+'W'*80)
    release(a)
    for p in (a,b):
        storage_count(p,'nexttimer.local-timers.v1',2)
        storage_count(p,'nexttimer.recent-timers.v1',2)
        wait(p,'document.querySelector("#timer-count").textContent==="1"')
    favorite(a,'Favorit '+('W'*70),'Gruppe '+('Ä'*40),'1')
    favorite(b,'Favorite '+('M'*70),'Büro','2')
    gate(a,'nexttimer.standalone.templates.v1')
    a.locator('#edit-form').evaluate('el=>el.requestSubmit()')
    b.locator('#edit-form').evaluate('el=>el.requestSubmit()')
    release(a)
    for p in (a,b):
        storage_count(p,'nexttimer.standalone.templates.v1',2)
        wait(p,'document.querySelectorAll(".fav-card").length===2')
        wait(p,'!document.querySelector("#favorite-dialog").open')
    # Six additional grouped entries through the actual standalone API module.
    b.evaluate("""async()=>{
      const {createStandaloneAPI}=await import('./js/standalone-store.js?v=r56-a');
      const api=createStandaloneAPI();
      for(let i=0;i<6;i++)await api.api('/templates','POST',{name:'Favorite '+i+' '+('Z'.repeat(65)),duration:'167h',group:i<3?'Büro':'',shortcut:''});
    }""")
    wait(a,'document.querySelectorAll(".fav-card").length===8')
    start(a,'5m Pausiert')
    storage_count(a,'nexttimer.local-timers.v1',3)
    a.locator('#hero-toggle').click()
    wait(a,'document.querySelector("#head-status").textContent==="Pausiert"')
    # English and German long group labels at all specified widths.
    for language in ('de','en'):
        select_lang(a,language)
        b.bring_to_front()
        wait(b,'lang=>document.documentElement.lang===lang',language)
        a.bring_to_front()
        for width in (320,375,390,430,768,1440):
            a.set_viewport_size({'width':width,'height':900})
            assert a.evaluate('document.documentElement.scrollWidth<=innerWidth'),(language,width)
            a.locator('#sort-toggle').click()
            assert a.evaluate('document.documentElement.scrollWidth<=innerWidth'),(language,width,'sorting')
            for el in a.locator('#favorites button:not(:disabled)').evaluate_all('els=>els.map(e=>{const r=e.getBoundingClientRect();return [r.left,r.right,r.width,r.height]})'):
                assert el[0]>=-1 and el[1]<=width+1 and el[2]>=44 and el[3]>=44,(language,width,el)
            if language=='en':
                assert a.locator('.drag-handle').first.get_attribute('aria-label').startswith('Reorder favorite')
            a.locator('#sort-toggle').click()
            if language=='en':assert a.locator('.fav-start').first.get_attribute('aria-label').startswith('Start ')
    a.set_viewport_size({'width':1100,'height':820})
    # Real update with two controlled tabs. An ordinary navigation before
    # approval must retain the old asset revision. Other tab retains draft.
    a.locator('#quick-input').fill('3m Unsubmitted draft')
    (root/'next-link').symlink_to(tmp/'r56-b',target_is_directory=True)
    os.replace(root/'next-link',root/'next-timer')
    b.evaluate('navigator.serviceWorker.getRegistration().then(r=>r.update())')
    for _ in range(100):
        if b.evaluate('navigator.serviceWorker.getRegistration().then(r=>!!r.waiting)'):break
        b.wait_for_timeout(200)
    else:raise AssertionError('replacement worker did not install')
    b.reload();wait(b,'document.querySelector("#app-version").textContent==="r56-a"')
    wait(b,'!document.querySelector("#pwa-update-banner").hidden')
    assert a.locator('#quick-input').input_value()=='3m Unsubmitted draft'
    b.locator('#pwa-update-now').click()
    wait(b,'document.querySelector("#app-version").textContent==="r56-b"',timeout=20000)
    wait(a,'!document.querySelector("#pwa-update-banner").hidden')
    assert a.locator('#quick-input').input_value()=='3m Unsubmitted draft'
    assert a.locator('#app-version').inner_text()=='r56-a'
    a.locator('#pwa-update-now').click()
    wait(a,'document.querySelector("#app-version").textContent==="r56-b"')
    storage_count(a,'nexttimer.local-timers.v1',3);storage_count(a,'nexttimer.standalone.templates.v1',8)
    # New worker actually controls an offline reload on the subpath.
    context.set_offline(True)
    a.reload();wait(a,'document.querySelectorAll(".fav-card").length===8')
    assert a.locator('#app-version').inner_text()=='r56-b'
    assert a.evaluate('navigator.serviceWorker.controller!==null')
    start(a,'2m Offline');storage_count(a,'nexttimer.local-timers.v1',4)
    assert a.locator('#hero-name').inner_text()=='Offline'
    context.set_offline(False)
    # Repair one scope without dropping another scope or local data.
    a.evaluate("caches.open('nexttimer-pwa-%2Fother%2F-v77')")
    a.goto(url+'pwa-repair.html')
    a.locator('#repair').click()
    wait(a,'document.querySelector("#app-version")?.textContent==="r56-b"')
    assert a.evaluate("caches.keys().then(keys=>keys.includes('nexttimer-pwa-%2Fother%2F-v77'))")
    storage_count(a,'nexttimer.local-timers.v1',4);storage_count(a,'nexttimer.standalone.templates.v1',8)
    assert not requests,requests
    assert not errors,errors
    context.close();server.shutdown();server.server_close()
    print('R5.6 native standalone: simultaneous mutations, layout DE/EN, update approval in two tabs, real offline reload, repair scope OK')
    # Live Go server, not a mocked HTTP/SSE transport.
    binary=tmp/'nexttimer-server'
    run(['go','build','-o',str(binary),'./cmd/nexttimer-server'],cwd=ROOT,check=True)
    with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
    url=f'http://127.0.0.1:{port}/'
    env={**os.environ,'XDG_CONFIG_HOME':str(tmp/'config'),'XDG_DATA_HOME':str(tmp/'data')}
    def launch():return Popen([str(binary),'serve','--listen',f'127.0.0.1:{port}','--data',str(tmp/'timers.json'),'--awtrix','','--alarm-webhook',''],env=env,stdout=DEVNULL,stderr=DEVNULL)
    proc=launch()
    try:
        for i in range(100):
            try:
                with urlopen(url+'api/state',timeout=.3):break
            except OSError:time.sleep(.05)
        else:raise RuntimeError('Go server did not start')
        context=browser.new_context(viewport={'width':390,'height':844},locale='de-DE')
        a,b=context.new_page(),context.new_page()
        for p in (a,b):
            p.set_default_timeout(10000);p.on('pageerror',lambda e:errors.append(str(e)))
            p.goto(url);wait(p,'document.querySelector("#connect").textContent==="Verbunden"')
        start(a,'5m Server A')
        wait(b,'document.querySelector("#hero-name").textContent==="Server A"')
        b.locator('#hero-toggle').click()
        wait(a,'document.querySelector("#head-status").textContent==="Pausiert"')
        a.locator('#open-settings').click();a.locator('#settings-alarm-section > summary').click()
        a.locator('#global-tone').select_option('none');a.locator('#global-repeat').select_option('until_ack')
        a.locator('[data-close-dialog=settings-dialog]').first.click()
        start(a,'1s Alarm')
        for p in (a,b):wait(p,'document.querySelector("#alarm-list").textContent.includes("Alarm")')
        b.locator('#alarm-ack-all').click()
        wait(a,'document.querySelector("#alarm-banner").hidden')
        context.set_offline(True)
        # Chromium's offline emulation does not necessarily close an existing
        # SSE socket. Stop the actual server to exercise a real disconnect.
        proc.terminate();proc.wait(timeout=8)
        wait(a,'document.querySelector("#live").classList.contains("off")')
        a.locator('#quick-options-toggle').click()
        a.locator('#timer-browser-only').check()
        start(a,'2m Lokal offline')
        wait(a,'document.querySelector("#hero-name").textContent==="Lokal offline"')
        proc=launch()
        context.set_offline(False)
        wait(a,'document.querySelector("#connect").textContent==="Verbunden"')
        state=json.load(urlopen(url+'api/state'))
        assert {t['name'] for t in state['timers'] if t['status'] in ('running','paused')}==set()  # Active server timers intentionally do not survive restart.
        assert a.locator("#hero-name").inner_text()=="Lokal offline"
        assert a.locator('#hero-origin').is_visible()
        assert a.evaluate('document.documentElement.scrollWidth<=innerWidth')
        assert not errors,errors
        context.close()
    finally:
        proc.terminate()
        try:proc.wait(timeout=8)
        except Exception:proc.kill();proc.wait()
    browser.close()
    print('R5.6 live Go server: native SSE, paused state, shared alarm acknowledgement, offline local start + reconnection OK')
