#!/usr/bin/env python3
"""Linux acceptance of the actual CLI and Go API, with and without a PTY."""
from pathlib import Path
from tempfile import TemporaryDirectory
from subprocess import Popen, run, DEVNULL, PIPE
from urllib.request import Request, urlopen
import json
import os
import pty
import select
import socket
import struct
import termios
import fcntl
import time

ROOT=Path(__file__).resolve().parents[1]
with TemporaryDirectory() as d:
    tmp=Path(d)
    for binary in ('nexttimer','nexttimer-server'):
        run(['go','build','-o',str(tmp/binary),'./cmd/'+binary],cwd=ROOT,check=True)
    env={**os.environ,'XDG_CONFIG_HOME':str(tmp/'config'),'XDG_DATA_HOME':str(tmp/'data'),'TERM':'xterm-256color','LC_ALL':'de_DE.UTF-8'}
    with socket.socket() as sock:
        sock.bind(('127.0.0.1',0))
        port=sock.getsockname()[1]
    url=f'http://127.0.0.1:{port}'
    proc=Popen([str(tmp/'nexttimer-server'),'serve','--listen',f'127.0.0.1:{port}','--data',str(tmp/'templates.json'),'--awtrix','','--alarm-webhook',''],env=env,stdout=DEVNULL,stderr=DEVNULL)
    def api(path,method='GET',body=None):
        data=json.dumps(body).encode() if body is not None else None
        with urlopen(Request(url+'/api/'+path,data,{'Content-Type':'application/json'},method=method),timeout=2) as res:
            return json.load(res) if res.status!=204 else None
    def state():return api('state')
    def live():return {t['id']:t for t in state()['timers'] if t['status'] in ('running','paused')}
    def cli(*args,ok=True):
        result=run([str(tmp/'nexttimer'),'--url',url,*args],env=env,stdin=DEVNULL,stdout=PIPE,stderr=PIPE,text=True,timeout=8)
        assert (result.returncode==0)==ok,(args,result.stdout,result.stderr)
        return result.stdout
    def session(*args):
        before=set(live())
        master,slave=pty.openpty()
        fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',32,120,0,0))
        child=Popen([str(tmp/'nexttimer'),'--url',url,*args],env=env,stdin=slave,stdout=slave,stderr=slave)
        os.close(slave)
        output=bytearray()
        try:
            until=time.monotonic()+8
            new=set()
            while time.monotonic()<until:
                if select.select([master],[],[],.1)[0]:
                    try:output.extend(os.read(master,65536))
                    except OSError:break
                new=set(live())-before
                if len(new)==1 and b'\x1b[?1049h' in output:break
                assert child.poll() is None,output[-1000:]
            else:raise AssertionError(('PTY did not open',args,output[-1000:]))
            assert len(new)==1,(args,new)
            # Bubble Tea has entered the alternate screen and rendered the timer.
            os.write(master,b'q')
            until=time.monotonic()+8
            while child.poll() is None and time.monotonic()<until:
                if select.select([master],[],[],.1)[0]:
                    try:output.extend(os.read(master,65536))
                    except OSError:break
            assert child.wait(timeout=2)==0,output[-1000:]
            return new.pop()
        finally:
            if child.poll() is None:child.kill();child.wait()
            os.close(master)
    try:
        for _ in range(100):
            try:state();break
            except OSError:time.sleep(.05)
        else:raise RuntimeError('server did not start')
        one=api('templates','POST',{'name':'Unnumbered','duration':'1m'})
        zero=api('templates','POST',{'name':'Zero','duration':'10m','shortcut':'0'})
        three=api('templates','POST',{'name':'Three','duration':'15m','shortcut':'3'})
        local=api('templates','POST',{'name':'Local','duration':'1m','shortcut':'1','browser_only':True})
        api('templates/order','PUT',{'ids':[local['id'],three['id'],one['id'],zero['id']]})
        listing=cli('favorites')
        assert '#0' in listing and '#3' in listing and '#1' in listing and 'Unnumbered' in listing
        cli('--detach','#0')
        cli('--detach','start','#3')
        cli('--detach','1h','30m','Workshop')
        timers=live()
        assert {t['name'] for t in timers.values()}=={'Zero','Three','Workshop'}
        target=next(t for t in timers.values() if t['name']=='Zero')
        cli('-2m',target['id'][:6])
        cli('add','-2m',target['id'])
        assert live()[target['id']]['duration_ms']==360000
        for args in [('--detach','#2'),('--detach','#1'),('pause','#1'),('favorite','rm','#3'),('watch','--compact','#1'),('--local','stop','2'),('repeat',)]:
            cli(*args,ok=False)
        assert set(live())==set(timers)
        assert len(state()['templates'])==4
        # stop-next ignores paused timers; use real API state to verify ownership.
        cli('pause',target['id'])
        cli('stop-next')
        assert {t['name'] for t in live().values()}=={'Zero','Workshop'}
        cli('stop-next')
        cli('stop-next')  # 204: only paused timer remains
        assert list(live())==[target['id']]
        cli('--detach','repeat')
        assert {t['name'] for t in live().values()}=={'Zero','Workshop'}
        # A normal attached repeat only stops its own timer; keep-running does not.
        before=set(live())
        stopped=session('repeat')
        assert stopped not in live() and set(live())==before
        kept=session('--keep-running','repeat')
        assert set(live())==before|{kept}
        print('R6.2: real CLI/API, shortcut reorder, multi-part duration, delta, 204, repeat, PTY exit and keep-running OK')
    finally:
        proc.terminate()
        try:proc.wait(timeout=5)
        except Exception:proc.kill();proc.wait()
