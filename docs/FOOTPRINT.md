# Footprint

A tool that watches your memory should not be one of the things eating it. These are the numbers, how they are
measured, and what keeps them small. `make size` reproduces them on your machine.

## Binary size

Release builds use `-trimpath -ldflags "-s -w"` (no symbol table, no DWARF, no build paths), which is what
`make build` and the release workflow do.

| Target | Default build | Release build |
|---|---|---|
| macOS arm64 | 6.1 MiB | **4.2 MiB** |
| macOS amd64 | - | 4.5 MiB |
| Linux amd64 | 5.6 MiB | **3.8 MiB** |
| Linux arm64 | 5.3 MiB | 3.7 MiB |

It is one static binary (`CGO_ENABLED=0`): no runtime, no shared libraries, no daemon, nothing written to disk,
no network access. Most of the size is the Go runtime plus the terminal UI libraries (Bubble Tea and Lip Gloss);
the program's own code is a small fraction. UPX-style compression is deliberately not used: it saves little, slows
startup, breaks macOS code signing and trips antivirus tools.

## Runtime (macOS, Apple Silicon, ~800 processes)

| | Before | Now |
|---|---|---|
| Memory (RSS), steady | ~42 MiB | **~27 MiB** |
| CPU of the live dashboard, helpers included | ~20% of one core | **~2.6% of one core** |
| First scan (one-off, helpers included) | ~21 s CPU, 8 workers | ~19 s CPU at low priority, 4 workers |

What made the difference:

- **The live sampler no longer runs `top`.** `top -l 2` walks every process and cost about 0.6 s of CPU per
  sample. CPU and load now come from `iostat`, disk operations from `ioreg`, swap traffic and the RAM split from
  `vm_stat`, and the kernel pressure level from one `sysctl`: under 0.05 s per sample in total. Hardware facts
  (cores, RAM size) are read once.
- **A small, steady heap.** The GC target is lowered (`GOGC=40`) and the memory a scan allocated is handed back
  to the OS right after it finishes. History is capped: about six minutes of system samples and 400 samples per
  inspected process.
- **Scans are polite.** The per-process measurements run at `nice 10` with four workers, so inspecting a busy
  machine does not slow it down further.
- **Nothing runs unless it is on screen.** There is no background polling beyond the dashboard sampler
  (`--interval` slows it down; 1 s is the minimum) and the 2-second sample of the process whose details are open.

### The first scan is the expensive part, on macOS

macOS only exposes per-process swap through `footprint`, which costs about 25 ms of CPU per process. A full scan
of 800 processes is therefore a burst of ~19 s of CPU, spread over four low-priority workers (a few seconds of
wall time), at startup and on every refresh (`r`) or after a kill. That is the floor with the tools macOS
provides; running the whole thing with `sudo` does not make it cheaper. Linux has no such cost by design: `VmSwap` comes
straight from `/proc/<pid>/status`, and the per-mapping `smaps` is only read for processes that actually have
swap (the Linux runtime numbers have not been measured yet; only the binary sizes above).

## Reproduce

```sh
make size
```

It builds the default and the release binary, runs the TUI in a pseudo-terminal for 15 s and for 45 s, and
reports the memory and the CPU (the process and everything it spawned). The steady-state figure is the
difference between the two runs, so the one-off startup scan is not counted against the live dashboard.
