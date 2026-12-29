#!/usr/bin/env python3
"""Linux PTY + pipe acceptance against a real Go server through a cuttable proxy."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from http.client import HTTPConnection, HTTPException
from pathlib import Path
from tempfile import TemporaryDirectory
from subprocess import Popen, run, DEVNULL, PIPE
from threading import Thread, Lock
from urllib.request import Request, urlopen
import fcntl
import json
import os
import pty
import select
import signal
import socket
import struct
import termios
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
    direct=f'http://127.0.0.1:{port}'
    proc=Popen([str(tmp/'nexttimer-server'),'serve','--listen',f'127.0.0.1:{port}','--data',str(tmp/'templates.json'),'--awtrix','','--alarm-webhook',''],env=env,stdout=DEVNULL,stderr=DEVNULL)
    lock=Lock()
    mode='offline'
    counts={'sse':0,'rest':0,'write':0}
    sockets=set()
    class Proxy(BaseHTTPRequestHandler):
        protocol_version='HTTP/1.1'
        def log_message(self,*_):pass
        def do_GET(self):self.forward()
        def do_POST(self):self.forward()
        def forward(self):
            sse=self.path=='/api/events'
            kind='sse' if sse else 'rest' if self.command=='GET' else 'write'
            with lock:
                counts[kind]+=1
                current=mode
            if current=='offline' or (sse and current=='fallback'):
                self.send_error(503);return
            conn=HTTPConnection('127.0.0.1',port,timeout=40 if sse else 3)
            pair=None
            try:
                body=self.rfile.read(int(self.headers.get('Content-Length','0')))
                conn.request(self.command,self.path,body=body,headers={'Content-Type':self.headers.get('Content-Type','application/json')})
                res=conn.getresponse()
                if not sse:
                    data=res.read()
                    self.send_response(res.status)
                    self.send_header('Content-Type',res.getheader('Content-Type','application/json'))
                    self.send_header('Content-Length',str(len(data)))
                    self.end_headers();self.wfile.write(data);return
                # A cut closes both sides of established SSE streams; new
                # attempts are rejected while in fallback/offline mode.
                with lock:
                    if mode!='live':self.send_error(503);return
                    pair=(self.connection,conn.sock);sockets.add(pair)
                self.send_response(res.status)
                self.send_header('Content-Type',res.getheader('Content-Type','text/event-stream'))
                self.send_header('Connection','close')
                self.end_headers();self.close_connection=True
                while line:=res.readline():
                    self.wfile.write(line);self.wfile.flush()
            except (OSError,ValueError,HTTPException):pass
            finally:
                if pair:
                    with lock:sockets.discard(pair)
                conn.close()
    proxy=ThreadingHTTPServer(('127.0.0.1',0),Proxy)
    thread=Thread(target=proxy.serve_forever,daemon=True);thread.start()
    url=f'http://127.0.0.1:{proxy.server_port}'
    def switch(next_mode):
        global mode
        with lock:
            mode=next_mode
            for pair in list(sockets):
                for sock in pair:
                    if sock:
                        try:sock.shutdown(socket.SHUT_RDWR)
                        except OSError:pass
    def snapshot_counts():
        with lock:return dict(counts)
    def api(path,method='GET',body=None):
        data=json.dumps(body).encode() if body is not None else None
        with urlopen(Request(direct+'/api/'+path,data,{'Content-Type':'application/json'},method=method),timeout=2) as res:
            return json.load(res)
    def wait_until(predicate,timeout=15):
        until=time.monotonic()+timeout
        while time.monotonic()<until:
            if predicate():return
            time.sleep(.05)
        raise AssertionError('condition timed out')
    class Terminal:
        def __init__(self,*args):
            self.master,slave=pty.openpty()
            fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',32,120,0,0))
            self.proc=Popen([str(tmp/'nexttimer'),'--url',url,*args],stdin=slave,stdout=slave,stderr=slave,env=env)
            os.close(slave);self.data=bytearray()
        def read(self,timeout=.1):
            if select.select([self.master],[],[],timeout)[0]:
                try:self.data.extend(os.read(self.master,65536))
                except OSError:pass
        def wait(self,text,timeout=15):
            token=text.encode()
            until=time.monotonic()+timeout
            while token not in self.data and time.monotonic()<until:
                self.read()
                assert self.proc.poll() is None,self.data[-2000:]
            assert token in self.data,(text,self.data[-2400:])
            del self.data[:self.data.index(token)+len(token)]
        def send(self,text):os.write(self.master,text.encode())
        def clear(self):
            self.read(.01);self.data.clear()
        def close(self):
            if self.proc.poll() is None:
                self.proc.terminate()
                try:self.proc.wait(timeout=4)
                except Exception:self.proc.kill();self.proc.wait()
            os.close(self.master)
    class Watch:
        def __init__(self):
            self.proc=Popen([str(tmp/'nexttimer'),'--url',url,'watch','--compact'],env=env,stdin=DEVNULL,stdout=PIPE,stderr=PIPE)
            self.data=bytearray()
        def wait(self,text,timeout=15):
            token=text.encode()
            until=time.monotonic()+timeout
            while token not in self.data and time.monotonic()<until:
                if select.select([self.proc.stdout],[],[],.1)[0]:
                    self.data.extend(os.read(self.proc.stdout.fileno(),65536))
                assert self.proc.poll() is None,self.data[-1000:]
            assert token in self.data,(text,self.data[-1000:])
            assert b'\x1b' not in self.data
            self.data.clear()
        def close(self):
            if self.proc.poll() is None:self.proc.send_signal(signal.SIGINT);self.proc.wait(timeout=5)
    terminals=[]
    watch=None
    try:
        for _ in range(100):
            try:api('state');break
            except OSError:time.sleep(.05)
        else:raise RuntimeError('server did not start')
        server_timer=api('timers','POST',{'name':'ServerTimer','duration':'40s'})
        # The backend exists, but neither URL is reachable from the client.
        term=Terminal();terminals.append(term)
        term.wait('Offline')
        term.send('n');term.wait('NEUER TIMER')
        term.send('!2m ClientLocal');time.sleep(.1);term.send('\r')
        term.wait('ClientLocal')
        term.send('\x1b');term.wait('Offline')
        assert snapshot_counts()['write']==0
        term.clear()
        switch('live')
        term.wait('Verbunden')
        term.wait('ServerTimer')
        # A forced local dashboard must not make any network request, even
        # while the configured service is reachable.
        before=snapshot_counts()
        local=Terminal('--local');terminals.append(local)
        local.wait('Nur Client')
        local.send('q');assert local.proc.wait(timeout=5)==0
        local.close();terminals.remove(local)
        assert snapshot_counts()==before
        # Compact Watch is a separate real process, sharing the same transport
        # implementation, and tracks the server countdown via its pipe.
        watch=Watch();watch.wait('ServerTimer')
        before=snapshot_counts()
        time.sleep(5.5)
        assert snapshot_counts()['rest']==before['rest'],'healthy SSE still polls'
        term.clear()
        switch('fallback')
        term.wait('REST-Fallback');watch.wait('REST-Fallback')
        after=snapshot_counts()
        wait_until(lambda:snapshot_counts()['rest']>=after['rest']+2)
        term.clear()
        switch('offline')
        term.wait('Offline');watch.wait('Offline')
        before=snapshot_counts()['write']
        # A stale selected remote timer cannot send a pause or repeat.
        term.send('r');time.sleep(.5);term.read()
        assert snapshot_counts()['write']==before
        # Server finishes while both clients are disconnected. The stale
        # watch displays an unconfirmed zero rather than a completion.
        watch.wait('Bestätigung ausstehend',timeout=50)
        wait_until(lambda:next(t for t in api('state')['timers'] if t['id']==server_timer['id'])['status']=='finished')
        term.clear()
        switch('live')
        term.wait('Verbunden')
        watch.wait('Kein laufender Timer')
        # Local countdown survives all stream/REST switches and was never
        # created remotely. The server snapshot replaces the stale timer.
        assert all(t['name']!='ClientLocal' for t in api('state')['timers'])
        before=snapshot_counts()['rest']
        time.sleep(5.5)
        assert snapshot_counts()['rest']==before,'REST did not stop after recovery'
        term.send('q');assert term.proc.wait(timeout=5)==0
        watch.close();watch=None
        print('R6.3: real SSE, REST-only, offline startup, local PTY start, compact watch, unconfirmed zero, recovery, no healthy polling OK')
    finally:
        if watch:watch.close()
        for term in terminals:term.close()
        switch('offline')
        proxy.shutdown();proxy.server_close()
        proc.terminate()
        try:proc.wait(timeout=5)
        except Exception:proc.kill();proc.wait()
