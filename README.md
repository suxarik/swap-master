# swap-master

Small TUI for macOS: who holds your swap, which pid/process/path, and ways to free it.

    go build -o swap-master .
    ./swap-master            # your own processes
    sudo ./swap-master       # every process, and `purge` works
    ./swap-master --once -n 30   # plain report, no TUI

    ./swap-master --once --tree   # parent/child tree report
    ./swap-master --once --apps   # grouped by application

Views (`t` cycles): **tree** (htop-style parent/child, the default), **by app** (processes grouped
by .app bundle, collapsed to one line per app) and **flat**. In tree and app views the TOTAL column
is the swap of a row plus everything under it.

Keys: ↑↓ move · ←→ collapse/expand (← on a leaf jumps to its parent) · `[` `]` collapse/expand all ·
t view · space select row · c select whole subtree/group · a all · u none · enter details
(or expand an app group) · s sort · / filter · x SIGTERM · X SIGKILL · p `purge` · r refresh · q quit.
With nothing selected, x/X act on the row under the cursor (on an app group: every process in it).
Every destructive action asks y/n.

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

Processes like launchd, WindowServer, Finder, Dock are shown in orange; killing them can log
you out or crash the machine.
