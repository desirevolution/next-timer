#!/usr/bin/env python3
"""R5.1 responsive controls, options, mobile help and idle/repeat regression."""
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
        errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
        page.set_content(ns['html'])
        page.evaluate("""() => {const d=new Map();Object.defineProperty(window,'localStorage',{value:{getItem:k=>d.get(k)??null,setItem:(k,v)=>d.set(k,''+v),removeItem:k=>d.delete(k)}})}""")
        page.add_script_tag(content=(root/'dist/static/js/i18n.js').read_text())
        page.add_script_tag(content=ns['browser_bundle']())
        assert page.locator('#focus-panel').is_hidden()
        assert page.locator('.connection').count()==0
        assert page.locator('.quick-panel h2').count()==0
        assert page.locator('#app-version').is_visible()==(width>600)
        assert page.locator('#open-shortcuts').is_visible()==(width>600)
        brand=page.locator('.brand').bounding_box(); settings=page.locator('#open-settings').bounding_box()
        assert abs(brand['y']-settings['y'])<8
        for selector in ('#new-favorite','#sort-toggle','#quick-options-toggle','#quick-start','#recent-toggle','[data-quick-duration]'):
            for box in page.locator(selector).evaluate_all("els=>els.map(e=>{const r=e.getBoundingClientRect();return [r.width,r.height,r.left,r.right]})"):
                assert box[0]>=44 and box[1]>=44 and box[2]>=0 and box[3]<=width, (width,selector,box)
        assert page.locator('#sort-mobile-label').is_visible()==(360<width<=600)
        assert page.locator('#sort-desktop-label').is_visible()==(width>600)
        page.locator('#quick-options-toggle').click()
        page.locator('#timer-alarm-custom').check()
        assert 'has-options' in page.locator('#quick-options-toggle').get_attribute('class')
        assert 'aktiv' in page.locator('#quick-options-toggle').get_attribute('aria-label')
        page.locator('#quick-options-toggle').click()
        assert page.locator('#quick-options-toggle').get_attribute('class')=='has-options'
        assert page.locator('[data-quick-duration]').count()==5
        page.locator('#quick-input').fill('5m Langer Timername mit vielen Zeichen')
        page.locator('#quick-start').click()
        page.wait_for_function("!document.querySelector('#focus-panel').hidden")
        assert 'has-options' not in (page.locator('#quick-options-toggle').get_attribute('class') or '')
        page.locator('#hero-toggle').click()
        assert page.locator('#head-status').inner_text()=='Pausiert'
        assert page.locator('#focus-panel').is_visible()
        page.locator('#hero-stop').click();page.locator('#confirm-ok').click()
        page.wait_for_function("!document.querySelector('#repeat-idle').hidden")
        assert page.locator('#focus-panel .heading').is_hidden()
        assert page.locator('#repeat-last').is_visible()
        assert page.locator('#repeat-last').inner_text().find('Langer Timername')>=0
        page.locator('#open-settings').click()
        if width<=600:
            assert page.locator('#settings-general-section').is_visible()
            assert 'dev-v53' in page.locator('#settings-general-section').inner_text()
            page.locator('#settings-shortcuts').click()
            assert page.locator('#shortcuts-dialog').is_visible()
            page.keyboard.press('Escape')
            assert page.locator('#settings-dialog').is_visible()
        page.locator('#language-select').select_option('en')
        page.locator('[data-close-dialog="settings-dialog"]').first.click()
        assert page.locator('#sort-toggle').get_attribute('aria-label')=='Edit favorites'
        # A long countdown and two navigation arrows must fit a small screen.
        for value in ('168h Sehr langer Name','167h Noch ein Timer','166h Dritter Timer'):
            page.locator('#quick-input').fill(value);page.locator('#quick-start').click()
        assert page.locator('#focus-next').is_visible()
        assert page.evaluate("document.querySelector('#hero-time').scrollWidth<=document.querySelector('#hero-time').clientWidth")
        assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),width
        assert not errors,errors
        print(f'R5.1 {width}px: touch targets, responsive header, options, pause, compact repeat and language OK')
        page.close()
    # Server header independent of transport, including the visible offline hint.
    page=browser.new_page(viewport={'width':320,'height':800})
    html=(root/'internal/server/ui/index.html').read_text()
    html=re.sub(r'<script[^>]+src="[^"]+"[^>]*></script>|<link[^>]+(?:rel="(?:stylesheet|manifest|icon)")[^>]*>','',html)
    html=html.replace('</head>',f'<style>{(root/"internal/server/ui/styles.css").read_text()}</style></head>')
    page.set_content(html)
    assert page.locator('#connect').bounding_box()['height']>1
    page.locator('#live').evaluate("e=>e.classList.remove('off')")
    assert page.locator('#connect').bounding_box()['height']==1
    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
    print('Server mobile header: visible connection warning, compact online status OK')
    browser.close()
