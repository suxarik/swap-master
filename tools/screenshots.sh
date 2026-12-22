#!/bin/sh
# Regenerate the documentation screenshots from synthetic demo data.
# Needs: go, python3, rsvg-convert (brew install librsvg / apt install librsvg2-bin).
set -e
cd "$(dirname "$0")/.."
mkdir -p docs/assets/src docs/assets/screens
SWAPMASTER_SCREENSHOTS=docs/assets/src go test -run TestScreenshots -count=1 ./... >/dev/null
for f in docs/assets/src/*.ansi; do
  n=$(basename "$f" .ansi)
  python3 -I tools/ansi2svg.py "$f" "docs/assets/screens/$n.svg" --title "swap-master"
  rsvg-convert -z 1.3 -o "docs/assets/screens/$n.png" "docs/assets/screens/$n.svg"
done
echo "screenshots written to docs/assets/screens"
