# Using plugins (experimental)

TideMail can run external plugins placed in
`$XDG_CONFIG_HOME/tidemail/plugins/` (or `~/.config/tidemail/plugins/` when
`XDG_CONFIG_HOME` is unset).
When any are installed, the command palette (`:`) gains **Plugins
(experimental)**, a read-only list of installed plugins, and **Run plugin**.
Plugins receive a message's sender, recipients, subject, date, and flags, never
its body, and they never change your mail. The one exception is a PGP plugin,
which you install for that purpose (see
[PGP encryption and signing](pgp-encryption-and-signing.md)).

The command hints at the bottom of **Settings → Plugins** wrap to fit the pane.

**Installing plugins.** Open **Settings → Plugins** (or the command palette's
**Browse available plugins…**) and press `b` to list the official plugins from
the [tidemail-plugins](https://github.com/allisonhere/tidemail-plugins)
repository. Select one and press `i` to install it, `u` to update it when a
newer version exists, or `x` to remove an installed one. TideMail asks first and
shows what the plugin will be able to do; it downloads from GitHub, checks the
download against a list signed with TideMail's release key, and never runs the
plugin while installing. The new plugin
appears in the list straight away, with automatic processing still off. The
list is fetched only when you open it. Plugins from elsewhere can still be
copied into the plugins directory by hand.

**Run plugin** runs a plugin you choose on mail, whether or not it has already
been classified, for example after updating a plugin or changing its settings.
Press `p` in the message list or reader, or use the command palette. The
picker lists each plugin by name with a short description of what it does;
you pick once:

- **Run plugin on current message…** runs it on the message you are on and
  opens a result card that explains what the plugin found in plain words:
  for example **Newsletter · low priority**, followed by a short **Why**.
  Type, priority, confidence, raw tags, and technical information live under
  `d` **Details**; press `d` again to go back and `Enter` or `Esc` to close.
  When TideMail itself finds an unsubscribe option in the message, the card
  says **Available — press u**. `u` uses the same safe flow as `Ctrl+U` in the
  reader: TideMail shows the destination and requires confirmation before a
  web unsubscribe, or opens a prefilled unsubscribe draft for email links.
  Otherwise the card says **No unsubscribe option**. The plugin never receives
  the unsubscribe link and cannot unsubscribe on its own. If the plugin found
  nothing new, the card says **No changes**; if it failed or took too long, the
  card says so in plain words, with the technical reason under Details.
- With messages selected (`Space`), the same command reads **Run plugin on N
  selected messages…** and runs on the selection (asking first for 10 or
  more).
- **Run plugin on all N messages in Inbox…** (or the current folder, Unified
  Inbox, search results, Needs You, Waiting on Them, or Snoozed) runs on every
  message the list currently shows. It always asks first, with the count.
  Only mail already in TideMail's cache is used; nothing is downloaded.

After you have run a plugin, the palette also offers **Run *name* again**, which
skips the picker.

Several messages run one at a time, with progress on the status line
(`running on 312 messages in Inbox… 87 / 312`), and end with one summary card:
how many were processed, changed, unchanged, or failed, and what the plugin
found (for example **Newsletter 9**, **Automated sender 2**). Failure reasons
are under Details. A failing message does not stop the run, and its earlier
annotations are kept. **Cancel plugin run** in the palette stops a run; quitting
TideMail stops it too. The run works whether or not the plugin processes new
mail automatically, and does not affect that.

A plugin that also declares the `annotations` permission can attach short
notes to a message, such as "needs reply" or "category: github". TideMail
stores them in its local cache and shows them as tags in message rows. When
enabled, they also appear below the date and sender in the content pane:
`↩ REPLY`, `! URGENT`, `◆ IMPORTANT`, and the category name (`GITHUB`). On
narrower screens tags shrink to their
symbols, with the category becoming a single glyph chosen for that category
(`↩ ◆ ⚙` for github), then to a plain `#github`, or disappear before the
subject does. Each plugin run replaces
that plugin's notes on the message; a successful run with nothing to say
clears them. **Message annotations** in the palette lists all of a message's
annotations. Running a plugin can move messages into or out of Needs You at once;
snoozed messages stay snoozed, and Waiting on Them does not use annotations.

Correcting what a plugin decided is covered in [Tags and categories](tags.md#local-classification-corrections).
