#!/usr/bin/env python3
"""Focus modes, row actions and target-bound adjustment dialog."""
from pathlib import Path
import re
from playwright.sync_api import sync_playwright
root=Path(__file__).resolve().parents[1]
quick=root/'scripts/test-quick-start-browser.py'
ns={'__file__':str(quick)}
exec(quick.read_text().split('with sync_playwright() as pw:')[0],ns)
with sync_playwright() as pw:
    browser=pw.chromium.launch(headless=True,executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    for width in (320,375,390,430,768,1440):
        page=browser.new_page(viewport={'width':width,'height':900},locale='de-DE',is_mobile=width<500,has_touch=width<500)
        page.set_default_timeout(5000)
        errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
        page.set_content(ns['html'])
        page.evaluate("""() => {const d=new Map();Object.defineProperty(window,'localStorage',{value:{getItem:k=>d.get(k)??null,setItem:(k,v)=>d.set(k,''+v),removeItem:k=>d.delete(k)}})}""")
        page.add_script_tag(content=(root/'dist/static/js/i18n.js').read_text())
        page.add_script_tag(content=ns['browser_bundle']())
        field=page.locator('#quick-input')
        def start(value):
            field.fill(value);field.press('Enter')
        def name():
            return page.locator('#hero-name').inner_text()
        def mode():
            return page.locator('#focus-mode').get_attribute('aria-pressed')
        def row(n):
            return page.locator('.timer-row').filter(has_text=n)
        def stop():
            page.locator('#hero-stop').click();page.locator('#confirm-ok').click()
        def pause():
            page.locator('#hero-toggle').click()
        assert page.locator('#others-section').is_hidden()
        start('10m Ältester Timer');assert name()=='Ältester Timer' and mode()=='true'
        assert page.locator('#others-section').is_hidden()
        pause()
        start('3m Zweiter Timer');assert name()=='Zweiter Timer'
        pause()
        assert page.locator('#others-section').is_visible()
        assert page.locator('#others-section').evaluate('el=>el.open')
        assert page.locator('#others-section').bounding_box()['y']<page.locator('.fav-panel').bounding_box()['y']
        page.locator('#others-section > summary').click()
        start('5m Neuester Timer')
        assert not page.locator('#others-section').evaluate('el=>el.open')
        # Auto selects running before paused, then the oldest paused timer.
        page.locator('#focus-mode').click();assert mode()=='false' and name()=='Neuester Timer'
        pause();assert name()=='Ältester Timer' and mode()=='false'
        page.locator('#others-section > summary').click()
        row('Zweiter Timer').locator('[data-action=resume]').click()
        assert name()=='Zweiter Timer' and mode()=='false'
        # Row name and remaining time select and pin; keyboard A releases.
        row('Neuester Timer').locator('[data-time]').click()
        assert name()=='Neuester Timer' and mode()=='true'
        page.locator('#focus-mode').focus();page.keyboard.press('a')
        assert name()=='Zweiter Timer' and mode()=='false'
        pause();assert name()=='Ältester Timer'
        # Open via keyboard and confirm precise signed adjustment of paused timer.
        clock=page.locator('#hero-time')
        clock.focus();clock.press('Enter')
        assert page.locator('#adjust-dialog').is_visible()
        assert page.locator('#adjust-name').inner_text()=='Ältester Timer'
        if width<=480:
            page.evaluate("document.documentElement.style.setProperty('--dialog-viewport-height','390px')")
            box=page.locator('#adjust-dialog .dialog-footer').bounding_box()
            assert box['y']+box['height']<=390
            page.evaluate("document.documentElement.style.removeProperty('--dialog-viewport-height')")
        # Keyboard focus rings must fit inside the scroll viewport on every
        # edge, including the final input when its error message is empty.
        def assert_adjust_focus_visible(control):
            control.focus()
            page.wait_for_function("document.activeElement?.matches(':focus-visible')")
            assert control.evaluate("""el => {
                const c=getComputedStyle(el), r=el.getBoundingClientRect();
                const sc=el.closest('.dialog-scroll'), s=sc.getBoundingClientRect();
                const extent=parseFloat(c.outlineWidth)+parseFloat(c.outlineOffset);
                const left=s.left+sc.clientLeft, top=s.top+sc.clientTop;
                return c.outlineStyle!=='none' && parseFloat(c.outlineWidth)>0 &&
                    r.left-extent>=left-1 && r.right+extent<=left+sc.clientWidth+1 &&
                    r.top-extent>=top-1 && r.bottom+extent<=top+sc.clientHeight+1;
            }"""), f"Clipped adjustment focus at {width}px"
        page.keyboard.press('Tab')
        assert_adjust_focus_visible(page.locator('[data-adjust-delta="-10s"]'))
        assert_adjust_focus_visible(page.locator('#adjust-input'))
        if width<=480:
            page.evaluate("document.documentElement.style.setProperty('--dialog-viewport-height','390px')")
            # The input must also remain reachable above the software keyboard.
            page.locator('[data-adjust-delta="-10s"]').focus()
            assert_adjust_focus_visible(page.locator('#adjust-input'))
            page.evaluate("document.documentElement.style.removeProperty('--dialog-viewport-height')")
        page.locator('#adjust-input').fill('+-1m')
        assert page.locator('#adjust-submit').is_disabled()
        page.locator('#adjust-input').fill('+2m30s')
        assert page.locator('#adjust-preview').inner_text()=='12:30'
        page.locator('#adjust-submit').click()
        assert not page.locator('#adjust-dialog').is_visible()
        assert clock.inner_text()=='12:30'
        clock.focus();clock.press('Space');page.locator('[data-adjust-delta="-10s"]').click()
        assert page.locator('#adjust-preview').inner_text()=='12:20'
        page.keyboard.press('Escape');assert clock.inner_text()=='12:30'
        # Other timer menu uses native disclosure keyboard/Tab and Escape return.
        summary=row('Zweiter Timer').locator('.timer-menu > summary')
        summary.focus();summary.press('Enter');assert row('Zweiter Timer').locator('.timer-menu-actions').is_visible()
        page.keyboard.press('Tab');assert page.evaluate("document.activeElement.closest('.timer-menu-actions')!==null")
        page.keyboard.press('Escape');assert not row('Zweiter Timer').locator('.timer-menu-actions').is_visible()
        assert summary.evaluate('el=>el===document.activeElement')
        summary.click();row('Zweiter Timer').locator('[data-delta="-1m"]').click()
        assert not row('Zweiter Timer').locator('.timer-menu-actions').is_visible()
        assert row('Zweiter Timer').locator('[data-time]').inner_text()=='02:00'
        # Finish by adjustment; automatic selection, not manual stop.
        page.locator('#hero-time').click();page.locator('#adjust-input').fill('-168h')
        assert page.locator('#adjust-preview').inner_text()=='00:00'
        assert page.locator('#adjust-finish').is_visible()
        page.locator('#adjust-submit').click()
        assert name()=='Zweiter Timer'
        assert page.evaluate("JSON.parse(localStorage.getItem('nexttimer.local-timers.v1')).find(t=>t.name==='Ältester Timer').status")=='finished'
        stop();assert page.locator('#others-section').is_hidden()
        start('168h Maximaler Timer')
        assert page.locator('#others-section').evaluate('el=>el.open')
        page.locator('#hero-time').click();page.locator('#adjust-input').fill('+1m')
        assert page.locator('#adjust-submit').is_disabled()
        assert '168h' in page.locator('#adjust-error').inner_text()
        page.keyboard.press('Escape')
        assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),width
        assert not errors,errors
        print(f'R5.2 {width}px: visibility, auto/pin, paused fallback, keyboard menu, fixed target, delta bounds OK')
        page.close()
    # Server mock: SSE can switch auto focus or remove the selected timer
    # while the dialog is open; verify that no request targets the new focus.
    page=browser.new_page(viewport={'width':1100,'height':850},locale='de-DE')
    page.set_default_timeout(5000)
    errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    html=(root/'internal/server/ui/index.html').read_text()
    html=re.sub(r'<script[^>]+src="[^"]+"[^>]*></script>|<link[^>]+(?:rel="(?:stylesheet|manifest|icon)")[^>]*>','',html)
    html=html.replace('</head>',f'<style>{(root/"internal/server/ui/styles.css").read_text()}</style></head>')
    page.set_content(html)
    page.evaluate("""() => {
      const d=new Map();Object.defineProperty(window,'localStorage',{value:{getItem:k=>d.get(k)??null,setItem:(k,v)=>d.set(k,''+v),removeItem:k=>d.delete(k)}});
      window.calls=[];window.handlers={};
      window.EventSource=class{constructor(){this.readyState=1;}addEventListener(k,f){handlers[k]=f}static OPEN=1};
      const make=(id,name,ms)=>({id,name,duration_ms:ms,remaining_ms:ms,deadline_ms:Date.now()+ms,status:'running',created_at_ms:Date.now()});
      window.serverState={server_now_ms:Date.now(),timers:[make('aaa','Server A',180000),make('bbb','Server B',300000)],templates:[],groups:[]};
      window.emit=()=>{window.serverState.server_now_ms=Date.now();handlers.state({data:JSON.stringify({type:'state',state:window.serverState})})};
      window.fetch=async (url,opts={})=>{
        if(url==='/api/state')return new Response(JSON.stringify(window.serverState),{status:200});
        if(url.endsWith('/adjust')&&opts.method==='POST'){
          calls.push({url,body:JSON.parse(opts.body)});
          const timer=window.serverState.timers.find(t=>url.includes('/'+t.id+'/'));
          timer.duration_ms+=150000;timer.remaining_ms+=150000;timer.deadline_ms+=150000;
          return new Response(JSON.stringify(timer),{status:200});
        }
        throw Error('Unexpected '+url);
      };
    }""")
    page.add_script_tag(content=ns['browser_bundle']())
    page.wait_for_function("document.querySelector('#hero-name').textContent==='Server A'")
    page.locator('#hero-time').click()
    page.locator('#adjust-input').fill('+2m30s')
    before=page.locator('#adjust-preview').inner_text()
    page.wait_for_function("(old)=>document.querySelector('#adjust-preview').textContent!==old",arg=before)
    page.evaluate("window.serverState.timers[1].deadline_ms=Date.now()+20000;emit()")
    assert page.locator('#hero-name').inner_text()=='Server B'
    assert page.locator('#adjust-name').inner_text()=='Server A'
    page.locator('#adjust-submit').click()
    page.wait_for_function("calls.length===1")
    assert page.evaluate('calls')==[{'url':'/api/timers/aaa/adjust','body':{'delta':'+2m30s'}}]
    page.wait_for_function("!document.querySelector('#adjust-dialog').open")
    page.locator('#hero-time').click()
    page.locator('#adjust-input').fill('+10s')
    page.evaluate("window.serverState.timers=window.serverState.timers.filter(t=>t.id!=='bbb');emit()")
    assert page.locator('#adjust-submit').is_disabled()
    assert 'nicht mehr aktiv' in page.locator('#adjust-error').inner_text()
    assert page.evaluate('calls.length')==1
    page.keyboard.press('Escape')
    # Different source clocks: server at +120s, local unaffected.
    page.evaluate("""() => {
      window.serverState.timers[0].deadline_ms=Date.now()+150000;
      window.serverState.server_now_ms=Date.now()+120000;
      handlers.state({data:JSON.stringify({type:'state',state:window.serverState})});
    }""")
    page.locator('#quick-options-toggle').click()
    page.locator('#timer-browser-only').check()
    page.locator('#quick-input').fill('60s Lokal');page.locator('#quick-start').click()
    assert page.locator('#hero-name').inner_text()=='Lokal'
    assert page.locator('#hero-time').inner_text() in ('01:00','00:59')
    page.locator('#focus-mode').click()
    assert page.locator('#hero-name').inner_text()=='Server A'
    assert page.locator('#hero-time').inner_text() in ('00:30','00:29')
    assert not errors,errors
    print('Server SSE: target retained across focus switch, one POST, removed target blocked')
    browser.close()
