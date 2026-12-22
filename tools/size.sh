#!/bin/sh
# Binary size and runtime footprint of the stripped build (see docs/FOOTPRINT.md).
# The steady-state CPU is the difference between a long and a short run, so the one-off
# startup scan is not counted against the live dashboard.
set -e
cd "$(dirname "$0")/.."
T=$(mktemp -d)
go build -o "$T/plain" .
go build -trimpath -ldflags "-s -w" -o "$T/swap-master" .
printf 'binary, default build:    %6.2f MiB\n' "$(echo "$(stat -f %z "$T/plain" 2>/dev/null || stat -c %s "$T/plain") / 1048576" | bc -l)"
printf 'binary, -trimpath -s -w:  %6.2f MiB\n' "$(echo "$(stat -f %z "$T/swap-master" 2>/dev/null || stat -c %s "$T/swap-master") / 1048576" | bc -l)"
A=$(python3 -I tools/footprint.py "$T/swap-master" 15)
B=$(python3 -I tools/footprint.py "$T/swap-master" 45)
echo "$A $B" | awk '{
  printf "memory (RSS) after %ds:  %6.1f MiB\n", $1, $2
  printf "memory (RSS) after %ds:  %6.1f MiB\n", $4, $5
  printf "startup scan (CPU, one-off, helpers included): ~%.1f s\n", $3 - 15 * ($6 - $3) / ($4 - $1)
  printf "steady state CPU (live dashboard, helpers included): %.1f%% of one core\n", 100 * ($6 - $3) / ($4 - $1)
}'
rm -rf "$T"
