#!/usr/bin/env python3
"""Real client/server, Linux PTY dashboard resize and navigation acceptance."""
import fcntl
import json
import os
import pty
import select
import signal
import socket
import struct
import tempfile
import termios
import time
from pathlib import Path
from subprocess import DEVNULL, Popen, run
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory() as directory:
    tmp = Path(directory)
    for binary in ("nexttimer", "nexttimer-server"):
        run(["go", "build", "-o", str(tmp/binary), "./cmd/"+binary], cwd=ROOT, check=True)
    env = {**os.environ, "XDG_CONFIG_HOME": str(tmp/"config"), "XDG_DATA_HOME": str(tmp/"data"), "TERM": "xterm-256color", "LC_ALL": "de_DE.UTF-8"}
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    url = f"http://127.0.0.1:{port}"
    server = Popen([str(tmp/"nexttimer-server"), "serve", "--listen", f"127.0.0.1:{port}", "--data", str(tmp/"templates.json"), "--awtrix", "", "--alarm-webhook", ""], env=env, stdout=DEVNULL, stderr=DEVNULL)
    child = None
    master = None
    def api(path, method="GET", body=None):
        data = json.dumps(body).encode() if body is not None else None
        with urlopen(Request(url+"/api/"+path, data, {"Content-Type": "application/json"}, method=method), timeout=2) as res:
            return json.load(res) if res.status != 204 else None
    def resize(w, h, fd):
        fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", h, w, 0, 0))
    data = bytearray()
    def read(timeout=.1):
        if select.select([master], [], [], timeout)[0]:
            try: data.extend(os.read(master,65536))
            except OSError: pass
    def wait(text,timeout=8):
        token=text.encode()
        until=time.monotonic()+timeout
        while token not in data and time.monotonic()<until:
            read()
            assert child.poll() is None, bytes(data[-1500:])
        assert token in data,(text,bytes(data[-2500:]))
    def send(keys):
        os.write(master,keys.encode())
    def clear():
        read(.05);data.clear()
    def resize_live(w,h):
        clear()
        resize(w,h,master)
        child.send_signal(signal.SIGWINCH)
    try:
        for i in range(80):
            try: api("state"); break
            except OSError: time.sleep(.05)
        else: raise RuntimeError("server not ready")
        for i in range(8):
            group="Kitchen" if i<4 else "Work" if i<7 else ""
            body={"name":f"Fav-{i} 日本語", "duration":"5m", "group":group, "browser_only":i==7}
            if i==0: body["shortcut"]="0"
            if i==5: body["shortcut"]="3"
            api("templates","POST",body)
        a=api("timers","POST",{"name":"Kaffee","duration":"90s"})
        b=api("timers","POST",{"name":"Pizza","duration":"120s"})
        c=api("timers","POST",{"name":"Laundry","duration":"2m"})
        api("timers/"+c["id"]+"/pause","POST")
        master,slave=pty.openpty()
        resize(160,45,slave)
        child=Popen([str(tmp/"nexttimer"),"--url",url],env=env,stdin=slave,stdout=slave,stderr=slave)
        os.close(slave)
        wait("Verbunden");wait("Kitchen");wait("Work");wait("Fav-7");wait("Pizza")
        # All eight favorites are reachable without a numeric assignment.
        for _ in range(7):
            send("j");time.sleep(.07);read(.02)
        for w,h in [(120,32),(80,24),(72,19),(60,16),(40,12)]:
            resize_live(w,h)
            wait("Fav-7")
        clear();send("\r")
        wait("Fav-7");wait("lokal")
        # The last favorite is browser-only: no new server timer.
        assert len(api("state")["timers"])==3
        clear();send("\x1b");wait("FAVORITEN")
        clear();send("?");wait("TASTENHILFE")
        # Scroll through a dialog shorter than its content.
        for _ in range(18):
            send("j");time.sleep(.045);read(.01)
        wait("Ctrl+C")
        clear();send("\x1b");wait("FAVORITEN")
        clear();send("n");wait("NEUER TIMER")
        send("\x1b");time.sleep(.25);read(.1)
        send("q");assert child.wait(timeout=5)==0
        # Dashboard/compact navigation has no owned server timer to stop.
        assert {t["id"] for t in api("state")["timers"]}=={a["id"],b["id"],c["id"]}
        print("R6.5: actual PTY six sizes, grouped favorites, selected unassigned local favorite, scrollable help, dialog and safe exit OK")
    finally:
        if child is not None and child.poll() is None:
            child.terminate()
            try: child.wait(timeout=5)
            except Exception: child.kill();child.wait()
        if master is not None: os.close(master)
        server.terminate();server.wait(timeout=5)
