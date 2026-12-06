# deej firmware images

This folder holds the compiled deej firmware that deej writes to a board.

Name each file `<board>-<N>.hex`:

- `<board>` is `micro`, `leonardo`, `uno` or `nano`.
- `<N>` is the number of sliders, from 1 to 6.

Example: `uno-5.hex` is the firmware for an Arduino Uno with 5 sliders.

Build the files with `scripts/build-firmware.sh` (it needs arduino-cli). The files do not
include the bootloader. If a file is missing, deej shows "No firmware for this board yet".
