<div align="center">

<img src="docs/assets/brand/banner.png" alt="swap-master: see who is eating your swap, and free it" width="100%">

<br>

[![ci](https://github.com/suxarik/swap-master/actions/workflows/ci.yml/badge.svg)](https://github.com/suxarik/swap-master/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/suxarik/swap-master?color=00afff&label=release)](https://github.com/suxarik/swap-master/releases)
![platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux-00d787)
![go](https://img.shields.io/badge/go-1.24%2B-5fafff)
[![license](https://img.shields.io/badge/license-MIT-ff87d7)](LICENSE)

**A terminal dashboard that shows who holds your swap, explains how much pressure your machine is really under, and helps you free it.**

[Install](#install) · [Quick start](#quick-start) · [User guide](docs/USER_GUIDE.md) · [Keys](#keys) · [Platforms](#platforms) · [Colors](#the-colors)

</div>

---

## Why

Your Mac says 8 GiB of swap is used, Activity Monitor says memory is "full", and something is slow. Which of
those numbers matters, and which process do you quit?

`swap-master` answers that in one screen:

- **Who** holds the swap: every process, as a tree, grouped by app, or as a flame graph, with PID, user and the
  path on disk.
- **How bad** it is: a LOW / MEDIUM / HIGH **pressure verdict** built from the signals that actually hurt (swap
  traffic, kernel pressure, a full swap, load), not from "used swap", which is harmless when nothing moves.
- **What to do**: terminate or force-kill the holders, drop caches, or on Linux really empty swap, each behind
  a confirmation that warns you before you touch something vital.

<p align="center">
  <img src="docs/assets/screens/tree.png" alt="Process tree with the dashboard on top" width="100%">
</p>

## Features

| | |
|---|---|
| **Dashboard tiles** | PRESSURE, CPU, RAM, SWAP and DISK in one row, each with a bar, a sparkline of the last ~6 minutes and a border that turns orange or red as it gets stressed. |
| **Tile screens** | Click a tile or press `1`-`5` (or `tab`, arrows, `enter`) for a big chart and the full legend; PRESSURE lists every signal with its thresholds. |
| **Honest RAM** | A stacked bar of app / wired (kernel) / compressed (zram) / cache / free. Cache is reclaimable, so a "full" Mac with a big cache is healthy. |
| **Three views** | Parent/child **tree**, **by app** groups, and a **flame graph** of all swap > app > process > memory category. `t` cycles them. |
| **Process details** | A large per-process history chart (swapped bytes over time, trend in MiB/min) bound to the PID, not to the cursor row. |
| **Search and filter** | `/` jumps to matches as you type (`n` / `N`), `f` filters the list. |
| **Safe killing** | Targets are classified: *important* (Finder, root services, your own terminal) need `y`; *critical* (launchd, WindowServer, systemd, Xorg) make you type `yes`. |
| **Frees what the OS allows** | `x` / `X` terminate or kill, `p` purges caches, and on Linux `S` runs `swapoff -a && swapon -a` after checking that RAM can hold it. |
| **Keyboard and mouse** | Every screen works from the keyboard; clicking tiles and the wheel work too. A one-row hint bar fits any width, and `?` shows all keys. |
| **Small** | One static 4 MiB binary, ~27 MiB of RAM, ~2.6% CPU. No daemon, no disk, no network. See [footprint](#footprint). |

<table>
<tr>
<td width="50%"><img src="docs/assets/screens/flame.png" alt="Flame graph of swapped memory"><br><sub><b>Flame graph</b>: width is swapped bytes; zoom with enter.</sub></td>
<td width="50%"><img src="docs/assets/screens/tile-pressure.png" alt="Pressure tile screen with every signal"><br><sub><b>Pressure</b>: every signal behind the verdict, with thresholds.</sub></td>
</tr>
<tr>
<td width="50%"><img src="docs/assets/screens/details.png" alt="Process details with history chart"><br><sub><b>Process details</b>: its own swap history, bound to the PID.</sub></td>
<td width="50%"><img src="docs/assets/screens/kill-warning.png" alt="Critical process kill warning"><br><sub><b>Kill warning</b>: critical processes need a typed <code>yes</code>.</sub></td>
</tr>
</table>

## Install

**With Go** (1.24 or newer):

```sh
go install github.com/suxarik/swap-master@latest
```

**From a release**: download the archive for your OS and CPU from the
[releases page](https://github.com/suxarik/swap-master/releases), check it against `checksums.txt`, and put
`swap-master` on your `PATH`.

**From source**:

```sh
git clone https://github.com/suxarik/swap-master.git
cd swap-master
make build          # a small, stripped binary
```

## Quick start

```sh
swap-master              # your own processes (macOS) / everything (Linux)
sudo swap-master         # every process and the root-only actions
swap-master --once -n 30 # plain report, no TUI
swap-master --once --tree   # parent/child tree report
swap-master --once --apps   # grouped by application
swap-master --interval 5s   # sample CPU/RAM/IO less often
swap-master --rescan 2m     # refresh the process list every 2 minutes (--no-rescan: only on r)
swap-master --version
```

Press `?` inside the app for the key list. The [user guide](docs/USER_GUIDE.md) walks through every screen and
has recipes for the common questions.

## Keys

| Key | Action | Key | Action |
|---|---|---|---|
| `↑` `↓` | move | `x` | terminate (SIGTERM) |
| `←` `→` | fold / unfold | `X` | force kill (SIGKILL) |
| `[` `]` | fold / unfold all | `p` | purge / drop caches (root) |
| `t` | cycle views (tree, by app, flame, flat) | `S` | empty swap (Linux, root) |
| `s` | cycle sort | `enter` | details / expand group / open tile |
| `/` then `n` `N` | search, next, previous | `tab` | focus the dashboard tiles |
| `f` | filter the list | `1`-`5` or click | open a tile screen |
| `space` | select row | `r` | full refresh now |
| `c` `a` `u` | select subtree / all / none | `?` | full help |
| `esc` | go back, clear | `q` | quit |

## Platforms

| OS | Status | Per-process swap comes from | Pressure signal |
|---|---|---|---|
| macOS | full | `footprint` (swapped **or** compressed; needs `sudo` for other users' processes) | kernel level + `memory_pressure` |
| Linux | full | `/proc/<pid>/status` `VmSwap`, exact for **all** processes without root; per-mapping breakdown from `smaps` | PSI (`/proc/pressure/memory`) |
| other | builds, reports "unsupported operating system" | - | - |

macOS cannot empty swap (the kernel manages the swap files), so there the way to free it is to quit or kill the
holders. Linux can: `S` runs `swapoff -a && swapon -a`, and refuses unless free RAM can hold everything that is
swapped, because `swapoff` would otherwise invoke the OOM killer. Windows is not supported (no `/proc`, no
signals). Details in the [user guide](docs/USER_GUIDE.md#linux-notes).

## How the pressure verdict works

Used swap alone is not pressure: a machine can sit on 8 GiB of cold, swapped pages forever without ever feeling
it. The verdict combines what actually hurts, and the PRESSURE tile screen shows each input with its warn and
critical threshold:

| Signal | Warn | Critical |
|---|---|---|
| Kernel memory pressure (macOS level / Linux PSI) | warning | critical |
| Swap fullness | > 80% | > 95% |
| Swap out / swap in rate | > 5 MB/s | > 50 MB/s |
| Compressor (zram) size | > 35% of RAM | - |
| Memory available | < 20% | < 10% |
| CPU busy / load per core | > 90% / > 1.5 | - |

The worst signal sets the verdict: LOW (green), MEDIUM (orange) or HIGH (red).

## Footprint

A monitoring tool should not be the thing that needs monitoring.

| | |
|---|---|
| **Binary** | **4.2 MiB** on macOS arm64, 3.8 MiB on Linux amd64 (one static binary, stripped) |
| **Memory** | about **27 MiB** resident |
| **CPU** | about **2.6%** of one core for the live dashboard, helper processes included |
| **Disk / network** | nothing written, nothing sent |

On macOS the first scan is a burst of work (per-process swap is only available through `footprint`), so it
**streams**: the list is on screen in a fraction of a second and fills in, biggest processes first, even on a
heavily loaded machine. How the numbers are measured, what keeps them small and where the floor is:
[docs/FOOTPRINT.md](docs/FOOTPRINT.md).

## The colors

The artwork and the app share one palette: the colors the TUI draws with.

<p align="center"><img src="docs/assets/brand/palette.png" alt="Palette" width="720"></p>

| Color | Hex | Used for |
|---|---|---|
| cyan | `#00afff` | key chips, headings, reads |
| pink | `#ff87d7` | the app title, selection |
| green | `#00d787` | OK, LOW pressure, CPU |
| orange | `#ffaf00` | warnings, MEDIUM pressure, swap |
| red | `#ff0000` | critical, HIGH pressure |
| blue | `#5fafff` | app memory, charts |
| coral | `#ff5f5f` | wired / kernel memory, swap out |
| purple | `#d787ff` | compressed memory / zram |
| sage | `#87af87` | file cache |

The icon is the flame graph itself: four levels of colored blocks hanging from the top.
`docs/assets/brand/` has the SVG, PNGs from 16 to 1024 px and a macOS `.icns`.

## Development

```sh
make test      # go test ./...
make vet       # gofmt + go vet
make cross     # compile for macOS, Linux, FreeBSD, Windows
make size      # binary size and runtime footprint
make screens   # regenerate screenshots from synthetic demo data
make brand     # regenerate icon, banner and the LinkedIn card
```

- **Layout.** TUI, charts, tiles, search and risk logic are OS-free. Everything that touches the OS lives in
  `*_darwin.go`, `*_linux.go` and `scan_other.go`. The Linux readers are in `procfs.go` without a build tag and
  take a root directory, so they are tested on any OS against a fake `/proc`.
- **Tests.** Parsers, rate maths, risk rules, charts, hit testing, keyboard flows, and every tile screen. CI runs
  them on Linux (amd64 and arm64) and macOS, and cross-compiles all targets.
- **Screenshots.** `screenshot_test.go` renders the screens from synthetic data (no real processes), and
  `tools/ansi2svg.py` turns the ANSI output into SVG and PNG. Needs `rsvg-convert`.
- **Changelog.** [CHANGELOG.md](CHANGELOG.md) lists every release; add a line under *Unreleased* with each change.
- **Git flow.** `main` holds releases (tagged `vX.Y.Z`), `develop` is the integration branch, work happens on
  `feature/*` branches merged with `--no-ff`. Pushing a tag runs the release workflow.

## Safety

`swap-master` signals processes you pick, after a confirmation. Killing the wrong one can lose unsaved work or
log you out, which is why important and critical processes are flagged and gated. It never touches pid 0, pid 1
or itself, and `S` and `p` need root and say so. Use it on machines you own.

## License

[MIT](LICENSE)
