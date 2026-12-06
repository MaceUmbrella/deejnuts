#!/usr/bin/env bash
# Builds the deej firmware for every board and slider count with arduino-cli,
# and copies the .hex files (without bootloader) to pkg/deej/firmware/<board>-<N>.hex.
# Needs arduino-cli with the arduino:avr core installed.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
sketch="$root/arduino/deej-firmware"
out="$root/pkg/deej/firmware"
build="$(mktemp -d)"
trap 'rm -rf "$build"' EXIT

mkdir -p "$out"

for board in micro leonardo uno nano; do
  fqbn="arduino:avr:$board"
  # the nano needs the cpu option (new bootloader, ATmega328P)
  [ "$board" = "nano" ] && fqbn="arduino:avr:nano:cpu=atmega328"
  for n in 1 2 3 4 5 6; do
    echo "Building $board with $n sliders"
    arduino-cli compile --fqbn "$fqbn" \
      --build-property "compiler.cpp.extra_flags=-DDEEJ_SLIDERS=$n" \
      --output-dir "$build/$board-$n" "$sketch"
    cp "$build/$board-$n/deej-firmware.ino.hex" "$out/$board-$n.hex"
  done
done

echo "Done. Files are in $out"
