#!/bin/sh
# Regenerate icon, banner, LinkedIn card and palette (needs python3, rsvg-convert, sips, iconutil on macOS).
set -e
cd "$(dirname "$0")/.."
./tools/screenshots.sh >/dev/null
B=docs/assets/brand; S=docs/assets/src; T=$(mktemp -d)
# cropped screenshots for the banner and the card: dashboard + the top of the process list
python3 -I tools/ansi2svg.py $S/tree.ansi $T/banner.svg --lines 22 --title swap-master
rsvg-convert -z 1.6 -o $T/banner.png $T/banner.svg
python3 -I tools/ansi2svg.py $S/card.ansi $T/card.svg --title swap-master
rsvg-convert -z 1.4 -o $T/card.png $T/card.svg
python3 -I tools/brand.py $T/banner.png $T/card.png
rsvg-convert -o $B/banner.png $B/banner.svg
rsvg-convert -o $B/linkedin.png $B/social.svg
rsvg-convert -o $B/palette.png $B/palette.svg
# icon sizes + macOS .icns
for n in 1024 512 256 128 64 32 16; do rsvg-convert -w $n -h $n -o $B/icon-$n.png $B/icon.svg; done
if command -v iconutil >/dev/null; then
  I=$T/swap-master.iconset; mkdir -p $I
  for n in 16 32 128 256 512; do
    rsvg-convert -w $n -h $n -o $I/icon_${n}x${n}.png $B/icon.svg
    rsvg-convert -w $((n*2)) -h $((n*2)) -o $I/icon_${n}x${n}@2x.png $B/icon.svg
  done
  iconutil -c icns $I -o $B/swap-master.icns
fi
rm -rf "$T"
echo "brand assets written to $B"
