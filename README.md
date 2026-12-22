# swap-master

Small TUI for macOS and Linux: who holds your swap, which pid/process/path, and ways to free it.

    go build -o swap-master .
    ./swap-master            # your own processes
    sudo ./swap-master       # every process, and `purge` works
    ./swap-master --once -n 30   # plain report, no TUI

    ./swap-master --once --tree   # parent/child tree report
    ./swap-master --once --apps   # grouped by application

Views (`t` cycles): **flame** (see below), **tree** (htop-style parent/child, the default), **by app** (processes grouped
by .app bundle, collapsed to one line per app) and **flat**. In tree and app views the TOTAL column
is the swap of a row plus everything under it.

Dashboard: one row of tiles (PRESSURE, CPU, RAM, SWAP, DISK), wrapping to a second row on narrow
terminals. Each tile has a big value, a bar, a sparkline of its recent history (about six minutes,
newest on the right) and two lines of detail, and its border turns orange or red as it gets stressed.
PRESSURE is a LOW / MEDIUM / HIGH verdict that weighs the kernel's own pressure level, active swap
traffic, how full swap is, free memory, compressor size and load. Used swap alone is not pressure.

**Keyboard:** `tab` puts focus on the tile row (a double cyan border marks the focused tile), `←` `→` or
`tab` choose a tile, `enter` (or `↓`) opens it, `esc` goes back to the list. **Click a tile**, or press `1`-`5`
from anywhere, to open it directly full screen: a large chart of its history plus the full
legend. PRESSURE shows every signal behind the verdict with its warn / critical thresholds and status; CPU
splits user / system / idle; RAM is a stacked chart of app / wired / compressed / cache / free with what each
means; SWAP adds a traffic chart, swap file location and the biggest holders; DISK splits reads and writes.
`←` `→` or `tab` switch tile, `esc` / `enter` / clicking the tile again go back, the open tile gets a heavy border.
Mouse support is on, so hold Shift (Option in some terminals) to select text; the wheel scrolls the list.

The RAM tile is a stacked bar like Activity Monitor's: app + wired + compressed is "used"; **cache**
(files the OS keeps in spare RAM) is drawn apart because it is reclaimable and dropped the moment an app
needs the space. A "full" Mac with a big cache segment is healthy; `top`'s "used" counts the cache, which
is why it always looks full. The percentage next to it is the kernel's own "available" figure.

The footer is a single row of key chips that always fills the terminal width: it picks the roomiest style
that shows every hint and stretches the gaps to use the spare columns. Only when even tight chips overflow does it drop the
least important hints (the core five, ↑↓ enter x ? q, are kept), and `?` opens a full help screen with every key.

Keys: ↑↓ move · ←→ collapse/expand (← on a leaf jumps to its parent) · `[` `]` collapse/expand all ·
t view · space select row · c select whole subtree/group · a all · u none · enter details
(or expand an app group) · s sort · / search (n / N next / prev match) · f filter · x SIGTERM · X SIGKILL · p `purge` · r refresh · q quit.
With nothing selected, x/X act on the row under the cursor (on an app group: every process in it).
Every destructive action asks for confirmation. System processes get a warning box listing what you are
about to kill and why it matters: **important** ones (Finder, Dock, anything root-owned or under /System,
or the terminal running swap-master) need `y`; **critical** ones (launchd, WindowServer, loginwindow,
kernel_task ...) need you to type `yes`.

## Platforms
| OS | Status | Per-process swap comes from | Pressure signal |
|---|---|---|---|
| macOS | full | `footprint` (swapped **or** compressed; needs sudo for other users' processes) | kernel level + `memory_pressure` |
| Linux | full | `/proc/<pid>/status` `VmSwap`, exact for **all** processes without root; per-mapping breakdown from `smaps` (own processes, or root) | PSI (`/proc/pressure/memory`) |
| other | builds, reports "unsupported operating system" | - | - |

Linux specifics: the RAM tile shows app / **kernel** / **zram** / cache / free; `p` writes `3` to
`/proc/sys/vm/drop_caches`; and **`S` really empties swap** with `swapoff -a && swapon -a` (root). It refuses
unless free RAM can hold everything that is swapped, because `swapoff` would otherwise invoke the OOM killer.
macOS has no equivalent, so there `S` just explains that killing the holders is the only way.

Layout: OS-free code (TUI, charts, tiles, search, risk logic) is common; everything that touches the OS lives in
`*_darwin.go`, `*_linux.go` and `scan_other.go`. The Linux readers live in `procfs.go` without a build tag and
take a root directory, so they are tested on any OS against a fake `/proc` (`procfs_test.go`); CI also runs the
suite on Linux and cross-compiles every target. Windows is not supported (no `/proc`, no signals).

## How it works
- Per-process numbers come from `footprint` (the "swapped" column = swapped out **or**
  held in the memory compressor; macOS does not split the two per process).
- Totals come from `sysctl vm.swapusage`. Swap files live in `/System/Volumes/VM/swapfile*`.
- Without root only your own processes can be inspected.

## What "cleaning" means on macOS
There is no switch that empties swap, and the swap files cannot be deleted by hand
(they are kernel-managed and SIP-protected). What actually frees swap:
- **x / X** kill the selected processes: their swapped pages are released immediately and
  the OS shrinks the swap files later.
- **p** runs `purge` (drops the disk cache, needs root). It frees RAM but does not empty swap.
- Rebooting or quitting heavy apps (browsers, JVMs, Electron helpers) is the reliable fix.

Dangerous processes are coloured red (critical) and orange (important) in the table.

## Flame view
`t` (tree → by app → flame → flat) opens an icicle-style flame graph of your swapped memory.
Width is swapped bytes, drawn in four levels: all swap › application › process › memory category
(heap, `__DATA`, stacks ...), so you can see at a glance that "Visual Studio Code = 5 GiB, mostly in
these helpers' heaps".

`↓` select / go to child · `↑` parent · `←` `→` neighbours · `enter` zoom into the block · `esc` zoom out ·
`f` filter. `x` / `X` act on the selected block: an application kills all its processes, a process just
itself (categories are not killable). The same risk warnings apply.

## Process details
`enter` on a process opens its details. Under the facts there is a large bar chart of **that process's**
swapped memory over time (axis, "-2m10s … now", min / max and a trend in MiB/min), with small footprint and
resident sparklines. The history is bound to the PID: the view stays on the same process even when the
list re-sorts, a reused PID starts a fresh history, and `x` / `X` act on exactly that process. While the view
is open the process is re-measured every 2 seconds; samples from full scans are added as well.
