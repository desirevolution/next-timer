#!/usr/bin/env python3
"""Real client/server, Linux PTY focus, signed adjustments and owned-session acceptance."""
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
        a=api("timers","POST",{"name":"FirstTimer","duration":"90s"})
        b=api("timers","POST",{"name":"PinnedTimer","duration":"120s"})
        def timer(t):
            return next(x for x in api("state")["timers"] if x["id"]==t["id"])
        def until(predicate):
            deadline=time.monotonic()+5
            while time.monotonic()<deadline:
                read(.05)
                if predicate(): return
            raise AssertionError("state did not converge")
        master,slave=pty.openpty()
        resize(120,32,slave)
        child=Popen([str(tmp/"nexttimer"),"--url",url],env=env,stdin=slave,stdout=slave,stderr=slave)
        os.close(slave)
        wait("Verbunden");wait("FirstTimer")
        clear();send("\x1b[C");wait("Fixiert")
        clear();send("f");wait("PinnedTimer")
        # A new, shorter remote timer must not take over a pinned session.
        c=api("timers","POST",{"name":"ExternalShort","duration":"30s"})
        time.sleep(.3);read(.1)
        send("wx");time.sleep(.2);read(.1)
        assert timer(b)["status"]=="running"
        clear();send("e");wait("ZEIT ÄNDERN")
        send("\x1b[200~+30s\x1b[201~");wait("→")
        assert timer(b)["duration_ms"]==120000
        send("\r");until(lambda:timer(b)["duration_ms"]==150000)
        assert timer(c)["duration_ms"]==30000
        clear();send("s");wait("TIMER STOPPEN?")
        send("\x1b");time.sleep(.25);read(.1)
        assert timer(b)["status"]=="running"
        clear();send("a");wait("ExternalShort")
        send("p");until(lambda:timer(c)["status"]=="paused")
        assert timer(b)["status"]=="running"
        clear();send("n");wait("NEUER TIMER")
        send("\x1b[200~!2m ClientLocal\x1b[201~");wait("ClientLocal")
        send("\x1b\r");time.sleep(.35);read(.1)
        assert len(api("state")["timers"])==3
        clear();send("n");wait("NEUER TIMER")
        send("\x1b[A");wait("ClientLocal")
        send("\x1b");time.sleep(.25);read(.1)
        send("q");assert child.wait(timeout=5)==0
        os.close(master);master=None
        assert {t["id"] for t in api("state")["timers"]}=={a["id"],b["id"],c["id"]}
        # An attached CLI timer must still exit when it finishes while help
        # is displayed in the dashboard. Other timers are not touched.
        master,slave=pty.openpty()
        resize(120,32,slave)
        child=Popen([str(tmp/"nexttimer"),"--url",url,"3s OwnedTimer"],env=env,stdin=slave,stdout=slave,stderr=slave)
        os.close(slave);data.clear()
        wait("OwnedTimer")
        send("f");time.sleep(.2);read(.1)
        clear();send("?");wait("TASTENHILFE")
        # Drain the PTY while waiting for normal quit.
        deadline=time.monotonic()+8
        while child.poll() is None and time.monotonic()<deadline: read(.1)
        assert child.wait(timeout=1)==0
        assert {a["id"],b["id"],c["id"]}.issubset({t["id"] for t in api("state")["timers"]})
        print("R6.6: real PTY pin/auto, external start, adjust preview, scoped controls, cancel, local history and attached help completion OK")
    finally:
        if child is not None and child.poll() is None:
            child.terminate()
            try: child.wait(timeout=5)
            except Exception: child.kill();child.wait()
        if master is not None: os.close(master)
        server.terminate();server.wait(timeout=5)
