# Theme Studio

Create, import, edit, preview and export your own TideMail themes without leaving TideMail.

| | |
| --- | --- |
| Plugin id | `theme-studio` |
| Version | 0.1.0 |
| Type | Screen plugin (`ui.screen`): TideMail draws its screens |
| Reads | Nothing from your mail. It reads theme files and the folders you browse to import one. |
| Writes | Theme files in `~/.config/tidemail/themes/` (or `$XDG_CONFIG_HOME/tidemail/themes/`). It never changes your settings. |
| Network | No |
| Needs | A TideMail version with plugin screens, on Linux or macOS. Custom themes are not available on Windows. |

## What it does

Theme Studio keeps a library of your custom themes. Each theme is one small `.toml` file. Your themes appear in the theme picker (`T`) in their own **Custom** group.

![Theme Studio library listing three custom themes, with Ocean marked active](images/plugin-theme-studio-library.png)

*The library. The dot marks the theme TideMail is using now. The action row at the bottom shows each action and its key.*

![Theme preview showing a sample inbox in the Paper theme and a note about one adjusted color](images/plugin-theme-studio-preview.png)

*Preview draws a sample inbox in the selected theme. Your own theme does not change. If a color had to be adjusted so text stays readable, the preview lists it.*

![Theme editor with color swatches for background, foreground, accent, muted, selection, surface and unread](images/plugin-theme-studio-editor.png)

*The editor. Background, foreground and accent are required. The other four colors are optional and show `unset` until you pick one.*

![Color picker with red, green and blue sliders and a hex field](images/plugin-theme-studio-color-picker.png)

*Press `Enter` on a color to open the color picker. It is the same picker TideMail uses for tag colors. Press `#` to type a hex value.*

![Theme picker with a Custom group containing Ocean, Paper and Sunrise](images/plugin-theme-studio-theme-picker.png)

*Saved themes show up in the theme picker straight away, after the built-in themes.*

## Install

Theme Studio is built from the TideMail repository (`examples/plugins/theme-studio/`) and is not in the in-app catalog yet. It needs a TideMail version that supports plugin screens, because an older TideMail rejects its manifest.

To install it by hand, build it and copy it into the plugins folder:

```sh
git clone https://github.com/allisonhere/tidemail
cd tidemail
mkdir -p ~/.config/tidemail/plugins/theme-studio
go build -o ~/.config/tidemail/plugins/theme-studio/tidemail-plugin-theme-studio ./examples/plugins/theme-studio
cp examples/plugins/theme-studio/plugin.toml ~/.config/tidemail/plugins/theme-studio/
```

Restart TideMail. Plugins are not sandboxed by the operating system: a plugin runs with your user rights. Only install plugins you trust. See [Plugin security](plugin-security.md) and [Plugin distribution](plugin-distribution.md).

## Using it

1. Press `ctrl+p`, choose **Plugins (experimental)**, select **Theme Studio** and press `Enter`.
2. Move through the library with the arrow keys. Press a letter key, or `Tab` to reach the action row and `Enter` to run an action.

| Key | Action |
| --- | --- |
| `p` (or `Enter`) | **Preview** the selected theme |
| `e` | **Edit** the selected theme |
| `x` | **Delete** the selected theme (asks first) |
| `n` | **New** theme: a blank one, or a copy of one of TideMail's built-in themes |
| `i` | **Import** a `.toml` theme file from anywhere you can browse to |
| `m` | **More**: duplicate a theme, or export a copy to a folder |
| `/` | Filter the list |

To use a theme, open **Preview** and press `a`, then confirm. This step is done by TideMail itself, not by the plugin. It works only for a saved theme, and it never changes your tag colors. You can also pick the theme with `T`.

If you delete the theme you are using, TideMail keeps the setting, shows a warning, and falls back to a built-in theme. Pick another one with `T`.

The file format and every key are described in [Themes](themes.md).

## Settings

Theme Studio has no settings.

## Privacy and permissions

Theme Studio declares one permission, `theme_preview`. It lets the plugin ask TideMail to show a sample of a theme. In the plugin list it appears as **Preview themes**.

It does not read messages, it has no network access, and it does not write annotations or tags. See [Plugin permissions](plugin-permissions.md).

The plugin itself reads and writes the theme folder and lists the folders you browse to when importing or exporting. This is ordinary file access as your user. TideMail checks theme files before it loads them: it refuses symbolic links, files over 4096 bytes, and anything that is not a plain `.toml` file with valid colors.

## Limits

- Import accepts TideMail's own `.toml` theme format only. It does not convert themes from other programs.
- Theme file names use 1 to 40 characters of `a-z`, `0-9` and `-`. TideMail reads at most 256 theme files.
- A theme is only applied from the preview, and only after it has been saved.
- Renaming a theme means duplicating it and deleting the old one.
- Linux and macOS only.

## Source

[`examples/plugins/theme-studio` in the TideMail repository](https://github.com/allisonhere/tidemail/tree/main/examples/plugins/theme-studio)
