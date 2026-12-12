# Popup looks: research notes

How each system shows its volume popup, and what deej copies. All values are logical px at 96 dpi.
Confidence: **H** = from source code or official docs, **M** = from reviews and screenshots in memory,
**L** = best reconstruction (not confirmed). deej recreates the look with GDI shapes, colors and the
system icon fonts (Segoe Fluent Icons or Segoe MDL2 Assets). No system logos, artwork or icon files are used.
The slider title stays in every look (deej has several sliders).

Web access during research was limited. Official pages that were read: GNOME Shell
`js/ui/osdWindow.js` and `data/theme/gnome-shell-sass/widgets/_osd.scss`, Cinnamon `js/ui/osdWindow.js`
and `_osd.scss`, Microsoft geometry docs. The rest comes from reviews and news reports.

## Windows 11 (24H2/25H2)

| Item | Value |
|---|---|
| Position | Bottom center, just above the taskbar (since 22H2). Newer builds let the user pick top-left, top-center or bottom-center (M) |
| Size | About 320 x 56 for one bar (L) |
| Corner | 8 px radius, the Microsoft rule for transient flyouts (H) |
| Background | Acrylic/Mica: dark #2c2c2c, light #f3f3f3, follows the app theme (M) |
| Icon | Speaker glyph left of the bar, Segoe Fluent Icons (M) |
| Bar | Horizontal, thin (4 px) track, fill in the system accent color, round thumb (M) |
| Number | Plain number (no % sign) at the right end (M) |
| Font | Segoe UI Variable, regular (M) |
| Label / animation | None; about 2 s, fades out (M) |

Sources: https://learn.microsoft.com/en-us/windows/apps/design/signature-experiences/geometry ,
https://www.windowscentral.com/microsoft-finally-addresses-outdated-volume-ui-windows-11 ,
https://beebom.com/windows-11-feature-lets-you-relocate-volume-brightness-flyouts/amp/

## Windows 10

| Item | Value |
|---|---|
| Position | Top-left, about 24 px from the edges (H for position) |
| Size | About 300 x 60 (L) |
| Corner | Square (M) |
| Background | Near black / dark gray #1f1f1f, always dark, slightly translucent (M) |
| Icon | Speaker glyph, Segoe MDL2 Assets, left (M) |
| Bar | Thin, square ends, white fill on a gray track, no thumb (M) |
| Number | Larger plain number at the right (M) |
| Font | Segoe UI, light for the number (M) |

Unconfirmed: some sources call the Windows 10 popup a "vertical slider". Early builds were vertical.
deej uses the horizontal form (the one with the media area above it) because one vertical bar cannot
show several sliders.
Sources: https://www.howtogeek.com/269011/how-to-hide-the-volume-pop-up-display-on-windows-8-and-10/

## macOS current (Sequoia, Tahoe 26)

| Item | Value |
|---|---|
| Position | Top-right, under the menu bar, about 14 px from the right edge (H: MacRumors, AppleInsider on Tahoe) |
| Size | Capsule, about 260 x 60 (L) |
| Corner | Full capsule (M) |
| Background | Liquid Glass: light frosted #f0f0f2 or dark #2c2c2e, translucent (M) |
| Icon | Speaker glyph at the left (M) |
| Bar | Thin (6 px), round ends, white or dark fill on a translucent track, no thumb (M) |
| Number | None (H) |
| Font | SF Pro, semibold small title (M) |

Sources: https://www.macrumors.com/2025/06/11/macos-tahoe-all-the-little-changes/ ,
https://appleinsider.com/articles/25/06/11/liquid-glass-is-more-than-skin-deep-on-macos-tahoe

## macOS classic (10.x to 10.15, also 11 to 15 with the large HUD)

| Item | Value |
|---|---|
| Position | Horizontally centered, in the lower third, about 120 px above the bottom edge (M) |
| Size | 200 x 200 square (M) |
| Corner | About 18 px radius (M) |
| Background | Dark translucent gray, about #2a2a2a at 85 percent, same in light and dark mode (M) |
| Icon | Large speaker with waves, about 80 px, light gray, centered in the upper part (M) |
| Bar | 16 square segments in one row at the bottom, lit = white, unlit = dark gray, gap 2 px (M) |
| Number | None (M) |
| Font | Lucida Grande / SF, small (M) |
| Animation | Fades after about 2 s (M) |

## GNOME Shell 47/48/49 (Ubuntu, Fedora Workstation, Bazzite GNOME)

| Item | Value |
|---|---|
| Position | `x_align: CENTER, y_align: END`: bottom center of the work area (H) |
| Size | Padding 12 x 18 px, icon 32 px, level at least 160 px wide (H, `_osd.scss`) |
| Corner | Pill (full radius) (M) |
| Background | Dark translucent (about 85 percent black), always dark (M) |
| Icon | Symbolic speaker icon at the left, vertically centered across label and level (H) |
| Bar | Level bar 6 px high, round, white fill, dark track (H for height) |
| Number | None. An optional label line above the bar (H) |
| Font | Cantarell / Adwaita Sans, bold label (M) |
| Animation | Fade 100 ms, stays 1500 ms (H) |

Sources: https://github.com/GNOME/gnome-shell/blob/main/js/ui/osdWindow.js ,
https://github.com/GNOME/gnome-shell/blob/main/data/theme/gnome-shell-sass/widgets/_osd.scss

## KDE Plasma 6 (Bazzite, Kubuntu, Fedora KDE, SteamOS desktop)

| Item | Value |
|---|---|
| Position | Bottom center of the screen, well above the panel (M; exact offset L) |
| Size | About 300 x 64 (L) |
| Corner | About 8 px radius, Breeze (M) |
| Background | Breeze window color, light #eff0f1 or dark #232629, slightly translucent (M) |
| Icon | 32 px Breeze speaker icon at the left (M) |
| Bar | Plasma progress bar, thin, accent-colored fill (M) |
| Number | Percent with "%" at the right of the bar (M) |
| Font | Noto Sans, regular (M) |
| Animation | Fades after about 1.5 s (M) |

Confirmed by source: not possible (the QML path could not be fetched). Reconstruction from screenshots.

## Cinnamon (Linux Mint)

| Item | Value |
|---|---|
| Position | Same as GNOME code it forked: `x_align: CENTER, y_align: END`, bottom center of the work area (H) |
| Size | About 280 x 76 (L) |
| Corner | About 10 px radius (L) |
| Background | Dark translucent, always dark (M) |
| Icon | Large (about 32 px) symbolic speaker at the left (H for layout: icon beside a vbox of label and level) |
| Bar | Level bar with a green or theme accent fill (Mint-Y) on a dark track (M) |
| Number | None (M) |
| Font | Noto Sans (M) |
| Animation | Fade 100 ms, 1500 ms (H) |

Source: https://github.com/linuxmint/cinnamon/blob/master/js/ui/osdWindow.js

## Steam Gaming Mode (SteamOS, Bazzite gaming mode, Steam Deck)

| Item | Value |
|---|---|
| Position | Bottom center (L, could not be confirmed) |
| Size | About 300 x 56 (L) |
| Corner | About 12 px radius (L) |
| Background | Dark blue-gray, about #1a1d24, translucent (L) |
| Icon | Speaker glyph at the left (L) |
| Bar | Steam blue (#1a9fff) fill on a gray-blue track (L) |
| Number | None (L) |
| Font | Motiva Sans (L) |

No official description was found; reconstructed from the Steam UI style.
