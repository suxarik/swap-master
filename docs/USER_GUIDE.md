# swap-master user guide

How to read the screens, find what is eating your swap, and free it safely. If you only want the keys, press
`?` inside the app.

**Contents**
[1. Install and run](#1-install-and-run) ·
[2. The screen at a glance](#2-the-screen-at-a-glance) ·
[3. The dashboard tiles](#3-the-dashboard-tiles) ·
[4. The process list and its views](#4-the-process-list-and-its-views) ·
[5. Finding things](#5-finding-things) ·
[6. Process details](#6-process-details) ·
[7. Freeing memory](#7-freeing-memory) ·
[8. Recipes](#8-recipes) ·
[9. Keys and mouse](#9-keys-and-mouse) ·
[10. Linux notes](#linux-notes) ·
[11. Troubleshooting and FAQ](#11-troubleshooting-and-faq)

---

## 1. Install and run

```sh
go install github.com/suxarik/swap-master@latest      # or download a release archive
swap-master                                           # your own processes on macOS, everything on Linux
sudo swap-master                                      # every process, plus the root-only actions
```

The list appears **immediately** (process table first, `…` in the SWAPPED column) and fills in as measurements
arrive, biggest processes first, like `top`; the summary line shows "measuring swap: 312 of 860 processes". A full
scan takes a few seconds on a quiet machine and up to about 30 s on a heavily loaded one (see
[footprint](FOOTPRINT.md)), but you can use the list while it runs. The dashboard fills in as samples arrive. For a plain-text report without the interface:

```sh
swap-master --once -n 30        # the 30 biggest swap holders, plus the system numbers
swap-master --once --tree       # as a parent/child tree
swap-master --once --apps       # grouped by application
swap-master --interval 5s       # sample CPU, RAM and I/O every 5 s instead of every ~3 s
swap-master --rescan 2m         # refresh the process list every 2 minutes
swap-master --no-rescan         # refresh the process list only when you press r
```

## 2. The screen at a glance

<p align="center"><img src="assets/screens/tree.png" alt="Main screen" width="100%"></p>

From top to bottom:

1. **Title line**: the app name, the OS, and the main reason for the current pressure verdict.
2. **Dashboard tiles**: PRESSURE, CPU, RAM, SWAP and DISK. Section 3.
3. **Summary line**: how many processes hold swap and how much. A yellow line below it appears when you are not
   root and some processes cannot be fully inspected.
4. **The list**: one row per process or group. Section 4.
5. **Status line**: the result of your last action, or the search you are typing.
6. **Hint bar**: one row of key chips. It always fills the width of your terminal; on a narrow terminal the least
   important hints drop out first, and `?` shows all of them.

Colors mean the same everywhere: **cyan** keys, **green** OK, **orange** warning, **red** critical or dangerous,
**pink** the app's own name. The full palette is in the [README](../README.md#the-colors).

## 3. The dashboard tiles

Each tile shows a value, a bar, a sparkline of roughly the last six minutes (newest on the right) and two lines
of detail. A tile's **border** tells you how it is doing: green or gray is fine, orange is stressed, red is
critical.

| Tile | Shows | Look at it when |
|---|---|---|
| **PRESSURE** | A LOW / MEDIUM / HIGH verdict, a three-step meter and the top reasons | You want one answer to "is my machine struggling?" |
| **CPU** | Percent busy, load per core, user and system split | Things are slow but memory looks fine |
| **RAM** | A stacked bar of app / wired (kernel) / compressed (zram) / cache / free | You want to know where memory really is |
| **SWAP** | Percent full, used of total, swap-in and swap-out rates | You want to know if swap is *moving*, not just *used* |
| **DISK** | Operations per second, read and write split | Swapping or something else is hammering the disk |

### Open a tile

Click a tile, press `1`-`5`, or press `tab` to put keyboard focus on the tile row (a double cyan border marks the
focused tile), choose with `←` `→`, and press `enter`. `esc` goes back to the tile row, a second `esc` to the list.
Inside a tile screen, `←` `→` or `tab` switch to the next tile. The open tile gets a heavy white border.

<p align="center"><img src="assets/screens/tile-focus.png" alt="Keyboard focus on the CPU tile" width="100%"></p>

**PRESSURE** lists every signal behind the verdict with the thresholds that trigger it, and its status:

<p align="center"><img src="assets/screens/tile-pressure.png" alt="Pressure screen" width="100%"></p>

The worst signal sets the verdict. The key idea: **used swap alone is not pressure.** A machine can hold 8 GiB of
cold swapped pages forever without noticing. What hurts is swap *traffic* (in and out), a swap that is nearly
full, and the kernel's own pressure level.

**RAM** explains the memory split and why a "full" Mac is usually fine:

<p align="center"><img src="assets/screens/tile-ram.png" alt="RAM screen" width="100%"></p>

- **app memory**: what your programs are using.
- **wired** (Linux: **kernel**): pinned by the kernel; it can never be swapped.
- **compressed** (Linux: **zram**): RAM that holds compressed pages, a cheaper step before swapping to disk.
- **cache**: file cache. It is reclaimable instantly, so it counts as *available*. macOS and Linux fill spare RAM
  with it on purpose; a big cache segment is a healthy machine, not a full one.
- **free**: untouched memory; the OS keeps this small deliberately.

*Used* = app + wired + compressed. This matches Activity Monitor and is why it is lower than `top`'s "used", which
counts the cache.

**SWAP** adds a traffic chart, the swap files on disk and the five biggest holders:

<p align="center"><img src="assets/screens/tile-swap.png" alt="Swap screen" width="100%"></p>

## 4. The process list and its views

Press `t` to cycle the views.

### Tree (default)

Parent/child, like `htop`. A row with children shows `▸` (folded) or `▾` (open). Its **TOTAL** is its swap plus
everything under it, so a collapsed app shows its whole weight. `←` folds, `→` unfolds, `[` and `]` fold or unfold
everything. Processes that hold no swap themselves but have children that do are shown dimmed with `-`.

### By app

Processes grouped by application (macOS: the `.app` bundle; Linux: the executable). Each app is one line until you
open it with `enter` or `→`. This is the quickest way to see "Firefox is 3.5 GiB" when it has 20 helper processes.

<p align="center"><img src="assets/screens/by-app.png" alt="By-app view" width="100%"></p>

### Flame

An icicle flame graph. **Width is swapped bytes**, in four levels: all swap › application › process › memory
category (heap, `__DATA`, libraries...). `↓` selects a block or goes to its child, `↑` goes to the parent, `←` `→`
move between neighbours, `enter` zooms into the block, `esc` zooms out.

<p align="center"><img src="assets/screens/flame.png" alt="Flame view" width="100%"></p>

### Flat

A plain sorted list. `s` cycles the sort: swapped, footprint, resident, pid, name.

### Columns

| Column | Meaning |
|---|---|
| PID / USER | Process id and owner |
| SWAPPED | Memory this process has out of RAM. On macOS this is swapped **or** held in the compressor, which macOS does not separate per process. On Linux it is exactly the swapped amount |
| TOTAL | Swap of the row plus everything under it (tree and app views, rows with children) |
| FOOTPRINT | Physical footprint (macOS) or proportional set size (Linux) |
| NAME / PATH | The process and its executable on disk |

A **collapsed** tree row stands for everything hidden under it, so its SWAPPED and FOOTPRINT add up the whole
subtree (the label shows how many processes, like `Browser (+12)`). Expand it with `→` and the row goes back to
its own values, with the children listed below.

Rows are colored by risk: **red** processes are critical to the system, **orange** are important (system
services, root-owned, or the terminal running swap-master), the rest are plain.

## 5. Finding things

- **Search**: `/` and type. The cursor jumps to the first match as you type, matches get a `◆`, `enter` keeps the
  highlight, `n` and `N` step through matches, `esc` clears. Search covers names, paths, app names and PIDs. The
  status line shows "match 2 of 5" and how many matches are hidden inside folded rows (`]` unfolds everything).
- **Filter**: `f` and type narrows the list itself to matching processes; `esc` clears it. In the flame view it
  filters the graph.
- **Select**: `space` marks a row, `c` marks its whole subtree or app group, `a` marks everything visible, `u`
  clears marks. Marked rows are what `x` and `X` act on; with nothing marked they act on the row under the cursor.

## 6. Process details

`enter` on a process opens its details: user, path, full command line, swapped, footprint and resident size, and a
**large chart of this process's swapped memory over time** with min, max and the trend in MiB per minute, plus
small footprint and resident sparklines and the memory categories the swap comes from.

<p align="center"><img src="assets/screens/details.png" alt="Process details" width="100%"></p>

The view is **bound to the PID**, not to the cursor row: the list can re-sort behind it and you still see (and
act on) the same process. The process is re-measured every two seconds while the view is open. If it exits, the
view says so. A reused PID starts a fresh history, so two programs never share a graph.

## 7. Freeing memory

| Key | What it does | Notes |
|---|---|---|
| `x` | **Terminate** (SIGTERM): asks the process to quit | The polite way; the app can save its work |
| `X` | **Force kill** (SIGKILL): ends it immediately | Unsaved work is lost |
| `p` | Purge the disk cache (macOS `purge`, Linux `drop_caches`) | Frees RAM, does **not** empty swap. Needs root |
| `S` | **Empty swap** (Linux): `swapoff -a && swapon -a` | Needs root and enough free RAM. macOS cannot do this |

Killing a process releases its swapped pages at once; the OS shrinks the swap files later, so the SWAP tile may
fall slowly.

### Warnings

Every action asks first. Before a kill, each target is classified:

- **Normal**: `y` confirms, anything else cancels.
- **Important** (orange box): macOS Finder, Dock and similar, anything root-owned or under `/System`, Linux system
  services such as `sshd` or `dockerd`, and **the terminal or shell running swap-master** (killing it closes the
  app). The box lists each flagged process with the reason. `y` confirms.
- **Critical** (red box): launchd, WindowServer, loginwindow, kernel_task (macOS), systemd, Xorg, the desktop
  compositor, NetworkManager (Linux). Killing these can log you out, freeze the screen or crash the machine, so you
  must **type `yes`** and press `enter`.

<p align="center"><img src="assets/screens/kill-warning.png" alt="Critical kill warning" width="100%"></p>

swap-master never signals pid 0, pid 1 or itself.

## 8. Recipes

**"Why is my machine slow?"** Look at the PRESSURE tile. LOW means swap and memory are not the problem: check CPU
and DISK. MEDIUM or HIGH names the reason; press `1` to see every signal.

**"Who holds my swap?"** Press `t` until you are on the tree or by-app view, sort by swapped (default), and read
the TOTAL column. `enter` on a heavy process shows how its swap has grown.

**"Free some memory before a meeting."** By-app view, find the idle heavy apps (browsers with many tabs, language
servers, containers), select them with `space` or `c`, and press `x`. Quit apps that can save their state first.

**"Is it getting worse?"** Open the SWAP or PRESSURE tile and look at the chart: a steady line is fine, a climbing
one with swap-out traffic is the real warning.

**"Which part of this app is the problem?"** Flame view, select the app, `enter` to zoom, and compare its
processes and memory categories.

**"Empty my swap" (Linux).** Make sure the RAM tile shows enough free plus cache, press `S`, and confirm.

## 9. Keys and mouse

| Key | Action |
|---|---|
| `↑` `↓`, `pgup` `pgdn`, `g` `G` | move |
| `←` `→` | fold / unfold (`←` on a leaf goes to its parent) |
| `[` `]` | fold / unfold everything |
| `t` | cycle views: tree, by app, flame, flat |
| `s` | cycle sort |
| `/`, `n`, `N` | search, next match, previous match |
| `f` | filter |
| `space`, `c`, `a`, `u` | mark row, mark subtree or group, mark all, mark none |
| `enter` | details; opens or folds an app group; opens a focused tile |
| `tab` / `shift+tab` | focus the dashboard tiles, then `←` `→`, `enter` |
| `1`-`5` | open a tile screen directly |
| `x`, `X`, `p`, `S` | terminate, force kill, purge or drop caches, empty swap (Linux) |
| `r` | full refresh now (re-measures every process) |
| `?` | help screen with every key |
| `esc` | back, or clear search and filter |
| `q` | quit (inside a screen: go back) |

**Mouse**: click a tile to open it (click it again to close), scroll the wheel to move through the list. Mouse
mode captures text selection, so hold **Shift** (Option in some terminals) to select text.

## Linux notes

- Per-process swap (`VmSwap`) is read from `/proc/<pid>/status` and is exact for **every** process without root. The
  per-mapping breakdown (`smaps`, used by the flame view's last level and the details page) needs the process to be
  yours or root; without it a process shows a single "[no breakdown]" block.
- The RAM tile shows **kernel** instead of wired and **zram** instead of compressed. Pressure comes from PSI
  (`/proc/pressure/memory`); on kernels without PSI the available-memory percentage is used instead.
- `p` writes `3` to `/proc/sys/vm/drop_caches` (page cache, dentries, inodes). `S` runs `swapoff -a && swapon -a`,
  after checking that free RAM can hold everything swapped; if it cannot, it refuses, because `swapoff` would
  otherwise invoke the OOM killer. Both need root.

## 11. Troubleshooting and FAQ

**The list says "not root: N of M processes cannot be inspected" (macOS).** Per-process swap needs `footprint`,
which only reads your own processes without root. Run `sudo swap-master` for the full list.

**"RAM used" is lower than in `top`.** `top` counts the file cache as used. swap-master uses Activity Monitor's
definition (app + wired + compressed) and shows the cache separately. See the RAM tile.

**I killed a process but swap barely moved.** Its pages are released immediately, but the OS shrinks swap files
lazily. Watch SWAP *traffic* and the process's own row; the file total follows later.

**Why do I see `…` in the SWAPPED column at first?** The list is drawn before the measuring is finished. On macOS
per-process swap is only available through `footprint`, about 25 ms of CPU per process, so a full scan takes a
while on a loaded machine. swap-master measures the biggest processes first and updates the list as results come
in; processes that hold no swap disappear when the scan ends. Details in [FOOTPRINT.md](FOOTPRINT.md).

**The tiles move but the list looks old.** The list refreshes itself in the background, a few processes at a
time, so rows change one by one instead of the whole screen at once. Each refresh looks at about five processes:
the biggest holders go round in about a minute, the process under your cursor is refreshed every time, and the
biggest process that is not a holder yet is checked too, so a newly started hungry app appears quickly. The summary
line says `updated 12s ago`. Every 10 minutes a full scan re-measures everything, and `r` runs one at once. A
stopped app leaves the list on the next refresh of the process table. `--rescan 2s` makes it faster (more CPU),
`--no-rescan` refreshes only by hand.

**`S` says macOS cannot empty swap.** Correct: the kernel manages its swap files and exposes no way to drain them.
Quit or kill the holders, or reboot.

**The hint bar is missing keys.** The terminal is narrow; the least important hints drop out first. Press `?`.

**The screen looks cramped or the borders are broken.** Use a terminal of at least ~100 columns with a monospaced
font that has box-drawing and block characters (most do). Below ~60 columns the tiles truncate.

**Windows / BSD?** Not supported; the program builds but reports "unsupported operating system".

---

Screenshots in this guide are generated from synthetic demo data (no real processes) by `make screens`.
