#!/usr/bin/env python3
"""Measure a Linux PTY client (local fullscreen, 160x45, no server).

Pass already-built nexttimer binaries, e.g.
  python3 scripts/benchmark-tui.py /tmp/r66 /tmp/r67 --seconds 10
CPU is percentage of one logical CPU. RSS is sampled, not peak heap usage.
"""
import argparse
import fcntl
import json
import os
import pty
import select
import statistics
import struct
import termios
import time
from pathlib import Path
from subprocess import Popen
from tempfile import TemporaryDirectory


def counters(pid):
    # /proc/stat comm may contain spaces; parse after its last closing bracket.
    fields = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
    cpu = (int(fields[11]) + int(fields[12])) / os.sysconf("SC_CLK_TCK")
    rss = next(int(line.split()[1]) for line in Path(f"/proc/{pid}/status").read_text().splitlines() if line.startswith("VmRSS:"))
    return cpu, rss


def measure(binary, seconds):
    with TemporaryDirectory() as config:
        master, slave = pty.openpty()
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 45, 160, 0, 0))
        env = {**os.environ, "TERM": "xterm-256color", "NO_COLOR": "1",
               "XDG_CONFIG_HOME": config, "XDG_DATA_HOME": config}
        child = Popen([str(binary.resolve()), "--local", "5m Benchmark"], stdin=slave, stdout=slave, stderr=slave, env=env)
        os.close(slave)
        tail = b""
        ready = False

        def drain(wait):
            nonlocal tail, ready
            if select.select([master], [], [], wait)[0]:
                try:
                    chunk = os.read(master, 65536)
                    ready = ready or b"Benchmark" in tail + chunk
                    tail = (tail + chunk)[-4096:]
                except OSError:
                    pass
            if child.poll() is not None:
                raise RuntimeError(f"client exited early: {tail!r}")

        try:
            # Warm up terminal and glyph rendering before measuring.
            until = time.monotonic() + 2
            while time.monotonic() < until:
                drain(.05)
            if not ready:
                raise RuntimeError(f"timer frame not observed: {tail!r}")
            start_cpu, first_rss = counters(child.pid)
            samples = [first_rss]
            start = time.monotonic()
            sample_at = start + .5
            while time.monotonic() - start < seconds:
                drain(.05)
                if time.monotonic() >= sample_at:
                    samples.append(counters(child.pid)[1])
                    sample_at += .5
            end_cpu, last_rss = counters(child.pid)
            samples.append(last_rss)
            elapsed = time.monotonic() - start
            return {"binary": str(binary), "seconds": round(elapsed, 2),
                    "cpu_percent_one_core": round(100 * (end_cpu - start_cpu) / elapsed, 2),
                    "rss_median_mib": round(statistics.median(samples) / 1024, 2),
                    "rss_max_mib": round(max(samples) / 1024, 2)}
        finally:
            if child.poll() is None:
                os.write(master, b"q")
                try:
                    child.wait(timeout=3)
                except Exception:
                    child.kill()
                    child.wait()
            os.close(master)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binaries", type=Path, nargs="+")
    parser.add_argument("--seconds", type=float, default=10)
    args = parser.parse_args()
    if not 1 <= args.seconds <= 240:
        parser.error("--seconds must be between 1 and 240")
    for binary in args.binaries:
        print(json.dumps(measure(binary, args.seconds)), flush=True)
