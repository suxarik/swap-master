# Changelog

All notable changes to swap-master are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/). Releases are tagged `vX.Y.Z` on `main`.

## [Unreleased]

### Changed
- CI: the macOS test job may fail without failing the run, with a 10 minute cap. GitHub's macOS arm64 runners are
  often not available ("The job was not acquired by Runner"), which failed the job after a 15 minute wait and turned
  every push red. The Linux tests (amd64 and arm64), gofmt, vet and the all-targets build stay required.

## [0.10.4] - 2026-12-25

### Fixed
- A collapsed row in the tree now adds up everything under it. Before, only TOTAL did: SWAPPED and FOOTPRINT showed
  the parent alone, which understated what the folded group holds. App group headers show the group's footprint too.

## [0.10.3] - 2026-12-23

### Fixed
- A refresh no longer flashes the whole list or throws the cursor back to the top. The first event of every scan
  has the swap totals but no processes yet, and it used to rebuild the list from nothing: the rows disappeared for
  a frame, the cursor was clamped to row 0 and the list reappeared. The list now stays on screen until the new
  process table has arrived, and a scan that fails keeps the old list.
- In the flame view the selection and the zoom follow their blocks by name, so a refresh that re-sorts the
  blocks no longer moves them.
- Terminal output during a background refresh drops from about 1.7 KB/s to about 0.3 KB/s (measured with
  `--rescan 3s`, on top of the dashboard's 1 KB/s).

## [0.10.2] - 2026-12-22

### Fixed
- A background refresh no longer shrinks the process list to the few processes it measured. On macOS nearly every
  process shows some compressed memory, so the list could drop from about 460 rows to 35 and jump back at the next
  full scan.
- The history chart of a process is no longer padded with old values of processes that were not re-measured.

### Changed
- The background refresh is a trickle of small, low-priority measurements instead of one burst: every few
  seconds about five processes are re-measured (about 0.2 s of CPU) and their rows change in place. The biggest
  holders go round in about a minute, the process under the cursor is refreshed every time, and the biggest process
  that is not a holder yet is checked every round, so a new hungry app shows up quickly.
- A full scan runs every 10 minutes (it was 5). The pause between refreshes is at least 4 s on macOS and grows to
  10x the last refresh, up to 2 minutes.
- A background refresh is silent: no progress line.

## [0.10.1] - 2026-12-22

### Added
- `--rescan <duration>` sets a fixed pause between background refreshes of the process list, and `--no-rescan`
  turns them off.
- The summary line shows how old the list is (`updated 12s ago`).

### Changed
- The process list now refreshes by itself. Before, it was scanned only at start, on `r` and after a kill, so it
  drifted from the live dashboard tiles and a stopped app stayed on screen.
- On macOS a background refresh is light (the 25 biggest swap holders plus the 10 biggest processes, at low
  priority) because a full scan costs about 17 s of CPU. A full scan runs every 5 minutes and on `r`. The pause is
  at least 45 s and grows to 20x the last scan, up to 2 minutes. On Linux it refreshes every 5 s.
- A refresh keeps the list steady: only swap holders are shown, with their old values instead of `…`, and the
  cursor stays on its process when rows re-sort.

## [0.10.0] - 2026-12-22

### Changed
- The scan streams: the process list is drawn within a fraction of a second, biggest processes first, and fills in
  as swap is measured, instead of a blank screen until every process was measured. This matters on a heavily
  loaded machine.
- A refresh (`r`) keeps the old list visible with its previous values while it re-measures.
- On macOS the first 120 processes are measured at normal priority and the rest at low priority.

### Added
- A progress line (`measuring swap: N of M processes`) and `…` in the SWAPPED column for processes not measured yet.

## [0.9.0] - 2026-12-22

### Added
- README with the app colors, a banner image, a LinkedIn card, an icon (SVG, PNGs, macOS `.icns`), a user guide
  and a footprint document.
- GitHub Actions: CI (format, vet, tests on Linux amd64/arm64 and macOS, cross-compile) and a release workflow
  that builds archives with checksums for tags. Dependabot for Go modules and actions.
- MIT license, `Makefile` and tooling that regenerates screenshots from synthetic data.

### Changed
- Lower live footprint: no `top` sampling, low-priority scans and a smaller heap (about 27 MiB resident and 2.6% CPU
  for the dashboard; the binary is 4.2 MiB on macOS arm64).

## [0.8.0] - 2026-12-22

### Added
- A Linux backend: per-process swap from `/proc/<pid>/status`, a per-mapping breakdown from `smaps`, pressure from
  PSI, zram statistics, and `S` to empty swap (`swapoff -a && swapon -a`) after checking that RAM can hold it.
- A stub for unsupported operating systems, so `go build` works everywhere.

### Changed
- A platform layer: everything OS-specific moved into `*_darwin.go`, `*_linux.go` and `scan_other.go`.

## [0.7.0] - 2026-12-22

### Added
- Keyboard focus for the dashboard tiles (`tab`, arrows, `enter`).
- A hint bar that adapts its style to the width and fills it.

## [0.6.0] - 2026-12-22

### Added
- Tiles open as full screens with a big chart and the full legend (click, `1`-`5` or `enter`). The PRESSURE screen
  lists every signal with its thresholds.
- A one-row hint bar with priorities, and a `?` help screen.

## [0.5.0] - 2026-12-22

### Changed
- The header is a row of dashboard tiles (PRESSURE, CPU, RAM, SWAP, DISK), each with a bar, a sparkline and a
  border that turns orange or red under stress.

## [0.4.1] - 2026-12-22

### Fixed
- RAM is shown as app / wired / compressed / cache / free, following Activity Monitor, instead of `top`'s "used",
  which counted the reclaimable file cache and made a healthy machine look full.

## [0.4.0] - 2026-12-22

### Added
- A large per-process history chart in the details view, bound to the PID.

## [0.3.0] - 2026-12-22

### Added
- History sparklines for pressure, swap in/out, CPU and IOPS.

## [0.2.0] - 2026-12-22

### Added
- A flame view of swapped memory: all, app, process and memory category.

### Fixed
- A blank line between the header rows and between the hint-bar rows, which looked merged.

## [0.1.0] - 2026-12-22

### Added
- First release: a scanner and TUI that list which process holds swap, with PID, user and the executable path.
- Tree view (parent/child, fold and unfold), by-app grouping and a flat list.
- Live CPU, RAM and I/O stats and a LOW / MEDIUM / HIGH pressure verdict.
- Incremental search (`/`, `n`, `N`) and a filter.
- Terminate (`x`) and force kill (`X`), with a warning before killing important system processes and a typed `yes`
  for critical ones. `p` purges caches on macOS.
- A chip-style hint bar.
- `--once` for a plain report.

[Unreleased]: https://github.com/suxarik/swap-master/compare/v0.10.4...develop
[0.10.4]: https://github.com/suxarik/swap-master/compare/v0.10.3...v0.10.4
[0.10.3]: https://github.com/suxarik/swap-master/compare/v0.10.2...v0.10.3
[0.10.2]: https://github.com/suxarik/swap-master/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/suxarik/swap-master/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/suxarik/swap-master/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/suxarik/swap-master/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/suxarik/swap-master/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/suxarik/swap-master/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/suxarik/swap-master/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/suxarik/swap-master/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/suxarik/swap-master/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/suxarik/swap-master/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/suxarik/swap-master/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/suxarik/swap-master/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/suxarik/swap-master/releases/tag/v0.1.0
