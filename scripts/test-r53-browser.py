#!/usr/bin/env python3
"""R5.3 setting disclosures and combined favorite editor regression."""
from pathlib import Path
import json,re
from playwright.sync_api import sync_playwright
root=Path(__file__).resolve().parents[1]
quick=root/'scripts/test-quick-start-browser.py'
ns={'__file__':str(quick)}
exec(quick.read_text().split('with sync_playwright() as pw:')[0],ns)
with sync_playwright() as pw:
    browser=pw.chromium.launch(headless=True,executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    for width in (320,375,390,430,768,1440):
        page=browser.new_page(viewport={'width':width,'height':900},locale='de-DE',is_mobile=width<500,has_touch=width<500,accept_downloads=True)
        page.set_default_timeout(6000)
        errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
        page.set_content(ns['html'])
        page.evaluate("""() => {const d=new Map();Object.defineProperty(window,'localStorage',{value:{getItem:k=>d.get(k)??null,setItem:(k,v)=>d.set(k,''+v),removeItem:k=>d.delete(k)}})}""")
        page.add_script_tag(content=(root/'dist/static/js/i18n.js').read_text())
        page.add_script_tag(content=ns['browser_bundle']())
        page.locator('#open-settings').click()
        sections=page.locator('.settings-scroll > details')
        assert sections.count()==4
        assert sections.evaluate_all('els=>els.map(e=>e.open)')==[True,False,False,False]
        assert page.locator('#settings-version').inner_text()=='dev-v53'
        page.locator('#settings-shortcuts').focus();page.keyboard.press('Enter')
        assert page.locator('#shortcuts-dialog').is_visible()
        page.keyboard.press('Escape')
        assert page.locator('#settings-dialog').is_visible()
        # Multiple sections may stay open at once.
        page.locator('#settings-alarm-section > summary').focus();page.keyboard.press('Enter')
        page.locator('#global-tone').select_option('bell')
        page.locator('#global-repeat').select_option('three')
        page.locator('#global-volume').fill('40')
        page.locator('#global-visual').uncheck()
        page.locator('#progress-sound-settings > summary').click()
        page.locator('#progress-milestones').check()
        page.locator('#progress-min-duration').select_option('120')
        page.locator('#settings-data-section > summary').click()
        assert sections.evaluate_all('els=>els.map(e=>e.open)')==[True,True,True,True]
        assert page.locator('#settings-repair-link').is_visible()
        page.locator('#settings-alarm-section > summary').click()
        assert sections.evaluate_all('els=>els.map(e=>e.open)')==[True,False,True,True]
        page.locator('#language-select').select_option('en')
        assert sections.locator('.settings-section-label strong').all_text_contents()==['General','Timer alarm','Progress sounds','Data and application']
        page.locator('#language-select').select_option('de')
        assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
        assert page.locator('#settings-dialog .dialog-scroll').evaluate('el=>el.scrollWidth<=el.clientWidth')
        page.locator('[data-close-dialog="settings-dialog"]').first.click()
        # Heavy editor/backup scenarios on the smallest and largest screen.
        if width in (320,1440):
            def add(name,group,shortcut):
                page.locator('#new-favorite').click()
                page.locator('#edit-name').fill(name);page.locator('#edit-duration').fill('3m')
                page.locator('#edit-group').fill(group)
                if shortcut:page.locator('#edit-shortcut').select_option(shortcut)
                page.locator('#edit-submit').click()
                page.wait_for_function("!document.querySelector('#favorite-dialog').open")
            for args in [('Tee','Küche','1'),('Kaffee','Küche','2'),('Arbeit','Büro','3'),('Standardtimer','','0')]:
                add(*args)
            page.locator('#sort-toggle').click()
            assert page.locator('#sort-toggle').get_attribute('aria-pressed')=='true'
            assert page.locator('[data-action=start-fav]').count()==0
            assert page.locator('.drag-handle').count()==4
            def group(name):return page.locator('.favorite-group').filter(has=page.locator('h3',has_text=name))
            def names(g):return group(g).locator('.sort-name [data-i18n-ignore]').all_text_contents()
            def order_saved():
                page.wait_for_function("document.querySelector('#sort-status').textContent.includes('gespeichert') && !document.querySelector('#sort-toggle').disabled")
            # Move one entry by keyboard and verify focus stays with the same ID.
            handle=group('Küche').locator('.drag-handle').first
            identity=handle.evaluate("e=>e.closest('.fav-card').dataset.id")
            handle.focus();page.keyboard.press('ArrowDown');order_saved()
            assert names('Küche')==['Kaffee','Tee']
            assert page.evaluate("document.activeElement.closest('.fav-card').dataset.id")==identity
            page.keyboard.press('ArrowDown') # boundary: no crossing to another group
            assert names('Küche')==['Kaffee','Tee']
            # Move and rename group, preserving favorite and shortcut order.
            group('Küche').locator('[data-action=group-down]').focus();page.keyboard.press('Enter');order_saved()
            assert page.locator('.favorite-group').evaluate_all("els=>els.map(e=>e.dataset.group)")==['Büro','Küche','']
            assert names('Küche')==['Kaffee','Tee']
            group('Küche').locator('[data-action=rename-group]').click()
            page.locator('#group-rename').fill('Zuhause');page.locator('#group-submit').click()
            assert names('Zuhause')==['Kaffee','Tee']
            assert page.evaluate("document.activeElement.dataset.action")=='rename-group'
            group('Zuhause').locator('[data-action=edit-fav]').first.click()
            assert page.locator('#edit-shortcut').input_value()=='2'
            page.locator('#edit-group').fill('Büro');page.locator('#edit-submit').click()
            assert names('Büro')==['Arbeit','Kaffee'] or names('Büro')==['Kaffee','Arbeit']
            assert page.evaluate("document.activeElement.dataset.action")=='edit-fav'
            group('Büro').locator('.fav-card').filter(has_text='Arbeit').locator('[data-action=delete-fav]').click()
            page.locator('#confirm-cancel').click()
            assert names('Büro') and 'Arbeit' in names('Büro')
            group('Büro').locator('.fav-card').filter(has_text='Arbeit').locator('[data-action=delete-fav]').click()
            page.locator('#confirm-ok').click()
            assert 'Arbeit' not in names('Büro')
            page.locator('#sort-toggle').click()
            assert page.locator('[data-action=start-fav]').count()==3
            # The shortcut remains associated with the same favorite after both sorts.
            page.locator('#quick-input').fill('#2');page.locator('#quick-input').press('Enter')
            assert page.locator('#hero-name').inner_text()=='Kaffee'
            # Backup tools are now keyboard accessible inside the same data section.
            page.locator('#open-settings').click()
            assert page.locator('#settings-data-section').evaluate('el=>el.open')
            with page.expect_download() as download:page.locator('#standalone-export').click()
            backup=json.loads(Path(download.value.path()).read_text())
            assert {f['name']:f['shortcut'] for f in backup['favorites']}=={'Kaffee':'2','Tee':'1','Standardtimer':'0'}
            assert 'progressAudio' not in backup
            with page.expect_file_chooser() as picker:
                page.locator('#standalone-import-trigger').focus();page.keyboard.press('Enter')
            picker.value.set_files({'name':'bad.json','mimeType':'application/json','buffer':b'{}'})
            page.wait_for_function("!document.querySelector('#backup-status').hidden")
            assert 'Keine gültige' in page.locator('#backup-status').inner_text()
            with page.expect_file_chooser() as picker:
                page.locator('#standalone-import-trigger').click()
            picker.value.set_files({'name':'backup.json','mimeType':'application/json','buffer':json.dumps(backup).encode()})
            page.locator('#confirm-dialog').wait_for(state='visible')
            page.locator('#confirm-ok').click()
            page.wait_for_function("document.querySelector('#backup-status').textContent==='Sicherung importiert.'")
            assert page.locator('#settings-dialog').is_visible()
            page.locator('#settings-alarm-section > summary').click()
            assert page.locator('#global-tone').input_value()=='bell'
            assert page.locator('#global-repeat').input_value()=='three'
            assert page.locator('#global-volume').input_value()=='40'
            assert not page.locator('#global-visual').is_checked()
            assert page.locator('#progress-min-duration').input_value()=='120'
            page.locator('[data-close-dialog="settings-dialog"]').first.click()
        assert not errors,errors
        print(f'R5.3 {width}px: independent settings, language, layout'+(', keyboard sorting, groups, shortcuts, export/import' if width in (320,1440) else '')+' OK')
        page.close()

    # Real server markup with mocked transport; rejected write must roll back
    # the optimistic keyboard reorder even if GET returns the unchanged state.
    page=browser.new_page(viewport={'width':1100,'height':850},locale='de-DE')
    page.set_default_timeout(6000)
    errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    html=(root/'internal/server/ui/index.html').read_text()
    html=re.sub(r'<script[^>]+src="[^"]+"[^>]*></script>|<link[^>]+(?:rel="(?:stylesheet|manifest|icon)")[^>]*>','',html)
    html=html.replace('</head>',f'<style>{(root/"internal/server/ui/styles.css").read_text()}</style></head>')
    page.set_content(html)
    page.evaluate("""() => {
      const d=new Map();Object.defineProperty(window,'localStorage',{value:{getItem:k=>d.get(k)??null,setItem:(k,v)=>d.set(k,''+v),removeItem:k=>d.delete(k)}});
      window.EventSource=class{constructor(){this.readyState=1;}addEventListener(){}static OPEN=1};
      window.calls=[];window.mockState={server_now_ms:Date.now(),timers:[],templates:[{id:'a',name:'A',duration:'1m',group:'',shortcut:'1'},{id:'b',name:'B',duration:'2m',group:'',shortcut:'2'}],groups:[]};
      window.fetch=async (url,opts={})=>{
        if(url==='/api/state')return new Response(JSON.stringify(window.mockState),{status:200});
        if(url==='/api/templates/order'&&opts.method==='PUT'){
          calls.push(JSON.parse(opts.body));return new Response(JSON.stringify({error:'Testfehler'}),{status:400});
        }
        throw Error('Unexpected '+url);
      };
    }""")
    page.add_script_tag(content=ns['browser_bundle']())
    page.wait_for_function("document.querySelectorAll('.fav-card').length===2")
    page.locator('#open-settings').click()
    page.locator('#settings-data-section > summary').click()
    assert page.locator('#backup-settings').is_hidden()
    assert page.locator('#standalone-export').count()==0
    assert page.locator('#settings-repair-link').get_attribute('href')=='/api/pwa-repair'
    page.locator('[data-close-dialog="settings-dialog"]').first.click()
    page.locator('#sort-toggle').click()
    page.locator('.drag-handle').first.focus();page.keyboard.press('ArrowDown')
    page.wait_for_function("document.querySelector('#sort-status').textContent==='Testfehler' && !document.querySelector('#sort-toggle').disabled")
    assert page.locator('.fav-card').evaluate_all("els=>els.map(e=>e.dataset.id)")==['a','b']
    assert page.evaluate('calls')==[{'ids':['b','a']}]
    assert page.evaluate("document.activeElement.closest('.fav-card').dataset.id")=='a'
    assert not errors,errors
    print('Server: edition-specific data controls and rejected reorder rollback OK')
    browser.close()
