# Themes

![TideMail theme picker with theme families, palette swatches and a preview sample](images/themes.png)

*The theme picker groups variants by family and previews their colors across TideMail. The sample beneath the list shows text, links, quotes, status colors, and tags.*

Press `T` to open the theme picker, or pick one under Settings → Display. There
are 54 built-in themes in 24 families (Catppuccin, Tokyo Night, Rosé Pine,
Gruvbox, Nord, Solarized, Nightfox, Kanagawa, GitHub and others, plus the retro
`vt100` and `vt52`, three original palettes and the gray-only Omarchy Mono family),
grouped by family in the picker. `↑`/`↓` preview a theme across the whole app, `Enter` keeps it and saves
it, and `Esc` puts the previous one back. Press `/` and type to search: every
word must match the family, the variant, the theme's name, or `light` / `dark`
(`rose dawn`, `light`, `night`). Each row has a swatch of the theme's accent,
success, warning, error and tag colors, and a sample below the list shows how
selection, text, links, quotes and status colors look in the highlighted theme.

Every theme paints a solid background, the same color the picker shows, even when
your terminal has background opacity set (kitty, Ghostty and others). To let that
opacity show through instead, turn on **Settings → Display → Transparent
background** (`transparent = true` under `[display]`). Only the theme background
becomes see-through; selected rows, overlays and other surfaces stay solid.

Alert colors are the same in every built-in theme: green for OK, yellow for
cautions and warnings, and red for failures. Status bar pills use a fixed fill and
text color pair for each on every theme. Plain alert text uses the brighter color
on dark themes and the deeper one on light themes; for that text, the retro
`vt100` and `vt52` themes and `match-omarchy` keep their own, and the Omarchy Mono
themes use tones of gray with a glyph instead. The values are listed in
[themes.md](https://github.com/allisonhere/tidemail/blob/main/docs/themes.md#alert-colors).

Every built-in theme is checked against WCAG-style contrast minimums by
automated tests. The full list of themes and variants, with where each palette
comes from and its license, is in [themes.md](https://github.com/allisonhere/tidemail/blob/main/docs/themes.md). Saved theme names from
earlier versions keep working.

`match-omarchy` is a special entry for [Omarchy](https://omarchy.org) users: it
follows your current Omarchy desktop theme, remapped and contrast-corrected so
TideMail stays readable whatever palette Omarchy is on. It reads the palette
from `omarchy-theme-color` (falling back to
`~/.local/state/omarchy/current/theme/colors.toml`), works for both light and
dark Omarchy themes, applies the palette to both styled UI and terminal-default
text at startup, and repaints within a couple of seconds when you switch your
desktop theme — no restart. If Omarchy isn't installed it falls back to
`catppuccin-mocha`.

`match-system` follows your desktop's light/dark setting, such as GNOME's
**Settings → Appearance → Style** (Light or Dark), the same setting Ghostty and
GTK apps follow. It shows one theme while the desktop is light and another while
it is dark, and switches the moment you change the setting — no restart. With
`match-system` selected, Settings → Display shows **Light theme** and **Dark
theme** rows (`←`/`→` to choose, previewed live); in `config.toml` they are
`theme_light` and `theme_dark`, defaulting to `catppuccin-latte` and
`catppuccin-mocha`:

```toml
theme = "match-system"
theme_light = "rose-pine-dawn"
theme_dark = "rose-pine-moon"
```

The setting is read from the freedesktop Settings portal
(`org.freedesktop.appearance` `color-scheme`) over D-Bus, which GNOME, KDE and
other desktops running `xdg-desktop-portal` provide. GNOME's Light style (the
portal's "no preference") counts as light. If no portal answers — for example
over SSH, or on macOS — `match-system` uses the dark theme.

## Omarchy Mono

**Omarchy Mono** is a family of three gray-only themes for people who want the
interface to stay out of the way: `omarchy-noir` (near-black, the flagship),
`omarchy-graphite` (a softer dark) and `omarchy-paper` (light). Pick one with `T`
(search `mono`), under Settings → Display → Theme, or with `theme = "omarchy-noir"`.
Selected rows are the one inverse bar on screen; unread, starred, focused, matched
and failed things are told apart by weight, underline, glyphs (`✓` `!` `✗`) and
labels, never by hue alone. Tags use a tonal scale of grays, and a tag color you
set yourself is kept and drawn as the gray of the same lightness. A custom theme made only of neutral grays gets the same
treatment, and Theme Studio can copy Noir, Graphite or Paper as a starting point.
[themes.md](https://github.com/allisonhere/tidemail/blob/main/docs/themes.md#omarchy-mono) has the palettes and every rule.

## Your own themes

Save a TOML palette as `~/.config/tidemail/themes/<name>.toml` and it shows up in
the theme picker under **Custom**. It needs three colors (`background`,
`foreground`, `accent`) and may set `label`, `muted`, `selection`, `surface` and
`unread`. TideMail corrects low-contrast colors, uses the fixed alert colors, and
skips (with a warning) any file that is not valid. A saved custom theme whose file
goes missing is kept in `config.toml`, not reset. The format, limits and rules are
in [themes.md](https://github.com/allisonhere/tidemail/blob/main/docs/themes.md#your-own-themes).

![Theme Studio library listing three custom themes, with the active one marked](images/plugin-theme-studio-library.png)

*The Theme Studio plugin edits custom themes inside TideMail. See [Theme Studio](catalog-theme-studio.md) for more screenshots, including the preview and the editor.*
