#!/usr/bin/env python3
"""Measure the runtime footprint of swap-master: memory and CPU, helper processes included.

usage: footprint.py BINARY SECONDS

Runs the TUI in a pseudo-terminal for SECONDS, then reports its resident memory and the CPU
time used by it and everything it spawned (ps, footprint, iostat, ...), as a share of one core.
"""
import fcntl, os, pty, resource, select, signal, struct, subprocess, sys, termios, time


def main(binp, secs):
    pid, fd = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm-256color"
        os.execv(binp, [binp])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 45, 150, 0, 0))

    def drain(sec):
        end = time.time() + sec
        while time.time() < end:
            r, _, _ = select.select([fd], [], [], 0.2)
            if r:
                try:
                    os.read(fd, 65536)
                except OSError:
                    return

    def rss():
        out = subprocess.run(["ps", "-o", "rss=", "-p", str(pid)], capture_output=True, text=True).stdout.split()
        return int(out[0]) / 1024 if out else 0.0

    t0 = time.time()
    drain(secs)
    mem = rss()
    elapsed = time.time() - t0
    os.write(fd, b"q")
    drain(1.5)
    try:
        os.kill(pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        os.waitpid(pid, 0)
    except ChildProcessError:
        pass
    r = resource.getrusage(resource.RUSAGE_CHILDREN)
    cpu = r.ru_utime + r.ru_stime
    print(f"{elapsed:.0f} {mem:.1f} {cpu:.2f}")


if __name__ == "__main__":
    main(sys.argv[1], float(sys.argv[2]))
