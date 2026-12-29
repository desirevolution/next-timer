#!/usr/bin/env python3
"""Cheap CI guard for the shared NextTimer UX, without a browser dependency."""
from pathlib import Path
import re, subprocess
root=Path(__file__).resolve().parents[1]
ui=root/'internal/server/ui'
html=(ui/'index.html').read_text()
js=''.join((ui/'js'/name).read_text() for name in ('app.js','timer-view.js','favorites.js','shortcuts.js'))
for marker in ('id="quick-options"','id="new-favorite"','id="favorite-dialog"','id="settings-dialog"',
               'id="hero-favorite"','id="confirm-dialog"','id="group-dialog"','id="others-section"',
               'id="notifications-enable"','id="backup-settings"','id="edit-browser-only"'):
    assert marker in html,marker
assert 'id="new-section"' not in html
assert 'id="save-favorite"' not in html
assert "confirm(" not in js and "prompt(" not in js and "alert(" not in js
assert 'previousOtherCount' in js and "'save-as-favorite'" in js and "'new-fav-group'" in js
assert 'src="js/app.js?v=53"' in html
assert 'id="adjust-dialog"' in html
assert html.index('id="others-section"') < html.index('aria-labelledby="fav-title"')
assert 'timer-menu-actions' in js
files=[ui/'index.html',ui/'sw.js',ui/'pwa-update.js',*(ui/'js').glob('*.js')]
for script in files[1:]:
    subprocess.run(["node","--input-type=module","--check"],input=script.read_bytes(),check=True)
versions={v for f in files for v in re.findall(r'\?v=([A-Za-z0-9._-]+)',f.read_text())}
assert versions=={'53'},versions
assert "const VERSION = 'v53'" in (ui/'sw.js').read_text()
assert '?v=40' not in ''.join(f.read_text() for f in files)
print('Web UI structure and updated assets OK')
for section in ('settings-general-section','settings-alarm-section','progress-sound-settings','settings-data-section'):
    assert f'<details class="settings-section" id="{section}"' in html
assert html.count('<details class="settings-section"')==4
assert 'aria-keyshortcuts="ArrowUp ArrowDown ArrowLeft ArrowRight"' in js
