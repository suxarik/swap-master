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
| First scan (one-off, helpers included) | ~21 s CPU, 8 workers | ~19 s CPU, 4 workers; **rows on screen in 0.2 s** |

What made the difference:

- **The live sampler no longer runs `top`.** `top -l 2` walks every process and cost about 0.6 s of CPU per
  sample. CPU and load now come from `iostat`, disk operations from `ioreg`, swap traffic and the RAM split from
  `vm_stat`, and the kernel pressure level from one `sysctl`: under 0.05 s per sample in total. Hardware facts
  (cores, RAM size) are read once.
- **A small, steady heap.** The GC target is lowered (`GOGC=40`) and the memory a scan allocated is handed back
  to the OS right after it finishes. History is capped: about six minutes of system samples and 400 samples per
  inspected process.
- **Scans are polite, but not at your expense.** The measurements run on four workers, biggest processes first and
  in batches. The first 120 run at normal priority so the likely holders show up quickly even on a loaded machine;
  the long tail runs at `nice 10` so inspecting a busy machine does not slow it down further.
- **Nothing runs unless it is on screen.** There is no background polling beyond the dashboard sampler
  (`--interval` slows it down; 1 s is the minimum) and the 2-second sample of the process whose details are open.

### The first scan is the expensive part, on macOS, so it streams

macOS only exposes per-process swap through `footprint`, which costs about 25 ms of CPU per process. A full scan
of 800 processes is a burst of ~19 s of CPU, and on a heavily loaded machine (load average 15 to 25) it takes about
30 s of wall time. Waiting for all of it before drawing anything was the slowest possible design, so the scan
**streams**, like `top` does:

1. The process table (`ps`, about 50 ms) is drawn at once, ordered by size, with `…` in the SWAPPED column.
2. Measurements arrive in batches of eight, **biggest processes first**, and the list re-sorts as they land. The
   likely swap holders are on screen within about a second even when the machine is struggling.
3. When the scan ends, the processes that hold no swap drop out of the list.
4. A refresh (`r`) keeps the old list on screen, with its previous values, while it re-measures.
5. **The list keeps itself current, a little at a time.** The dashboard tiles sample every couple of seconds, and
   the process list refreshes in the background too, so a stopped app drops off by itself. A full scan costs
   about 17 s of CPU on macOS, so nothing runs it in one go. Instead a *small refresh* runs every few seconds and
   measures about five processes (about 0.2 s of CPU, measured): two of the 25 biggest holders (they go round in
   about a minute), two of the smaller ones, the process under your cursor, and the biggest process that is not
   a holder yet, so a newly started hungry app shows up quickly. Rows change one by one, in place, and the rest
   of the list stays as it was. Every 10 minutes a full scan re-measures everything and finds small new holders.
   The pause is at least 4 s on macOS and 5 s on Linux and grows to 10x the time the last refresh took, up to 2
   minutes. `--rescan <duration>` sets a fixed pause, `--no-rescan` turns the background refresh off, and `r` runs
   a full scan now. The summary line says `updated 12s ago`.

## Reproduce

```sh
make size
```

It builds the default and the release binary, runs the TUI in a pseudo-terminal for 15 s and for 45 s, and
reports the memory and the CPU (the process and everything it spawned). The steady-state figure is the
difference between the two runs, so the one-off startup scan is not counted against the live dashboard.
