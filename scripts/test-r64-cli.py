#!/usr/bin/env python3
"""Real binary CLI, SSE watch pipe/PTY and language regression (Linux)."""
import fcntl
import json
import os
import pty
import re
import select
import signal
import socket
import struct
import tempfile
import termios
import time
from pathlib import Path
from subprocess import DEVNULL, PIPE, Popen, run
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
    children = []
    def api(path, method="GET", body=None):
        data = json.dumps(body).encode() if body is not None else None
        with urlopen(Request(url+"/api/"+path, data, {"Content-Type": "application/json"}, method=method), timeout=2) as res:
            return json.load(res) if res.status != 204 else None
    def cli(*args, ok=True, locale="de_DE.UTF-8"):
        result = run([str(tmp/"nexttimer"), "--url", url, *args], env={**env, "LC_ALL": locale}, stdin=DEVNULL, stdout=PIPE, stderr=PIPE, text=True, timeout=5)
        assert (result.returncode == 0) == ok, (args, result)
        return result.stdout if ok else result.stderr
    class Watch:
        def __init__(self, *args, width=None):
            self.master = None
            self.data = b""
            if width:
                self.master, slave = pty.openpty()
                self.resize(width, slave)
                self.proc = Popen([str(tmp/"nexttimer"), "--url", url, *args], env=env, stdin=slave, stdout=slave, stderr=slave)
                os.close(slave)
                self.fd = self.master
            else:
                self.proc = Popen([str(tmp/"nexttimer"), "--url", url, *args], env=env, stdin=DEVNULL, stdout=PIPE, stderr=PIPE)
                self.fd = self.proc.stdout.fileno()
            children.append(self)
        def resize(self, width, fd=None):
            fcntl.ioctl(self.master if fd is None else fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, width, 0, 0))
        def read(self, timeout=.1):
            if select.select([self.fd], [], [], timeout)[0]:
                self.data += os.read(self.fd, 65536)
        def wait(self, text, timeout=6):
            token = text.encode()
            until = time.monotonic()+timeout
            while token not in self.data and time.monotonic()<until:
                self.read()
                assert self.proc.poll() is None, self.data
            assert token in self.data, (text,self.data)
        def clear(self):
            self.read(.05)
            self.data = b""
        def close(self):
            if self.proc.poll() is None:
                self.proc.send_signal(signal.SIGINT)
                assert self.proc.wait(timeout=5) == 0
            if self.master is not None: os.close(self.master)
    try:
        for i in range(80):
            try: api("state"); break
            except OSError: time.sleep(.05)
        else: raise RuntimeError("server not ready")
        assert "zentraler Countdown-Service" in cli("--help")
        assert "central countdown service" in cli("--lang", "en", "--help")
        assert "zentraler Countdown-Service" in cli("--lang=de", "--help", locale="C")
        assert "central countdown service" in cli("--help", locale="fr_FR.UTF-8")
        assert "de oder en" in cli("--lang", "fr", "--help", ok=False)
        assert "Duration must" in cli("--lang", "en", "--detach", "0s", ok=False)
        assert "No completed timer" in cli("--lang", "en", "--detach", "repeat", ok=False)
        assert "Konfiguration gültig" in cli("config", "check")
        assert "Configuration valid" in cli("--lang", "en", "config", "check")
        a = api("timers", "POST", {"name":"Kaffee 日本語 ☕ extra langer Timername", "duration":"90s"})
        api("timers/"+a["id"]+"/pause", "POST")
        auto = Watch("--lang", "en", "watch", "--compact")
        auto.wait("No running timer")
        pin = Watch("--lang", "de", "watch", "--compact", a["id"])
        pin.wait("Pausiert")
        pin.wait("Kaffee 日本語")
        pin.clear()
        # Paused clock must not generate repeated identical lines.
        time.sleep(1.3); pin.read(.1)
        assert pin.data == b"", pin.data
        b = api("timers", "POST", {"name":"OtherTimer", "duration":"30s"})
        auto.wait("OtherTimer")
        pin.read(.2)
        assert b"OtherTimer" not in pin.data
        assert b"\x1b" not in auto.data and b"\r" not in auto.data and b"\x1b" not in pin.data
        # A real terminal watches the paused timer in-place and adapts width
        # even when its state is constant.
        term = Watch("--lang", "en", "watch", "--compact", a["id"], width=22)
        term.wait("Paused")
        assert b"\x1b[?1049" not in term.data  # no alternate screen
        assert "extra langer" not in term.data.decode(errors="replace")
        term.clear()
        term.resize(80)
        term.wait("extra langer Timername")
        assert b"\x1b[2K" in term.data
        assert "Timer not found" in cli("--lang", "en", "watch", "--compact", "not-a-timer", ok=False)
        api("timers/"+a["id"]+"/stop", "POST")
        pin.wait("Abschluss unbekannt")
        assert b"OtherTimer" not in pin.data
        assert "FOCUS" in cli("--lang", "en", "ls")
        assert "FOKUS" in cli("--lang", "de", "ls")
        # Full TUI gets the chosen language too, with no server access.
        local = Watch("--lang", "en", "--local", width=100)
        local.wait("Local only")
        os.write(local.master,b"n")
        local.wait("NEW TIMER")
        local.clear()
        os.write(local.master,b"\x1b")
        local.wait("Local only")
        os.write(local.master,b"q")
        assert local.proc.wait(timeout=5)==0
        print("R6.4: locales, flag precedence, localized errors/help, pipe, PTY resize, paused/pinned/automatic watch and TUI OK")
    finally:
        try:
            for child in children: child.close()
        finally:
            server.terminate()
            server.wait(timeout=5)
