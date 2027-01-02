# Changelog
Please report bugs ;)
-allie

All notable changes to TideMail are documented in this file.

## Unreleased

### Security

- TideMail no longer sends an IMAP password unencrypted. If **IMAP TLS** is off for
  a server that isn't on your own computer, it now stops and says so. Turn on
  **IMAP TLS** (usually port 993). If your server can't do that and you accept the
  risk, set `imap_allow_unencrypted = true` for the account in `config.toml`.
  Reported by [@stemberajan](https://github.com/stemberajan).
- A sender's name or address can no longer add another recipient to your reply.
  This includes replies to mail that is already downloaded, when its headers are
  stored. Reported by [@stemberajan](https://github.com/stemberajan).
- In agent mode, `messages search` no longer matches body text unless the agent
  also has `messages.read`. Before, an agent without it could work out what a
  message said by searching for words. Searches outside agent mode are unchanged.
  Reported by [@stemberajan](https://github.com/stemberajan).

### Added

- **Sync in background** (right-click a folder, or the command palette) keeps a
  folder current without adding it to the Unified Inbox. New mail there sends no
  desktop notification. Suggested by [@cm4rs](https://github.com/cm4rs)
  ([#332](https://github.com/allisonhere/tidemail/issues/332)).

### Fixed

- The highlighted message keeps its unread, answered and `✓` selected markers.
  The `→` cursor used to cover them. Reported by
  [@cm4rs](https://github.com/cm4rs)
  ([#331](https://github.com/allisonhere/tidemail/issues/331)).
- **OpenAI-compatible** AI servers on your local network now work over plain
  `http://`, as in `http://192.168.1.5:8080/v1`. Before, only a server on this
  computer could be used without `https://`.
- **OpenAI-compatible** AI servers now list their models in Settings, so you can
  pick one with `←`/`→` as with a local server. Press `Enter` to type a name
  instead. Servers with more than 30 models keep the text field.
- New email layout: delivery trackers, such as Amazon's, are drawn as one line
  with a dot for each step. They used to be broken into colored blocks. A line
  beside a heading now fills the rest of the row.

## v1.17.2

### Security

This release finishes the fix in 1.17.1, which could be bypassed, and closes the
other problems found in a full security review. Everyone should update.

- A sender's name could send control sequences to your terminal from the message
  list, without the message being opened. HTML mail could still do it after
  1.17.1 by splitting a character code across formatting. TideMail now also checks
  every finished screen and lets through only its own colors and links.
- Error messages and folder names from a mail server, text from an AI provider,
  update notes and Omarchy theme names are cleaned the same way, and so are the
  C1 control characters some terminals act on.
- A line break in a sender's name could draw a false `PGP: good signature` line.
  Header values are now always one line, and a long name no longer hides the
  address.
- View in Browser: a crafted style sheet could send the browser to the sender's
  website.
- Messages with thousands of links, thousands of nested parts, huge style sheets
  or many large images no longer freeze TideMail, stall sync or use up memory.
  When a style sheet is too large to apply, TideMail ignores it, so text the
  sender hid may show.
- A link whose address can't be read no longer hides where it goes.
- A mail server can no longer use up memory with an enormous search result.
- Sender checks passed to plugins can no longer be forged through the envelope
  sender's address or hidden by a malformed header.
- Exported contacts are readable only by you, and an existing `contacts.vcf` is
  kept.
- The release build no longer uses a shared build cache, the AUR package is
  published only after the release signature is verified, and the manual install
  check stops if a signature is wrong.

## v1.17.1

### Security

- An HTML message could send control sequences to your terminal through doubly
  encoded characters. Opening the message was enough for it to clear or redraw the
  screen or, in terminals that allow it, replace the clipboard. TideMail now shows
  `?` in place of such characters. The new email layout was not affected. Reported
  by [@stemberajan](https://github.com/stemberajan).

## v1.17.0

### Security

- The list of available plugins is now signed with TideMail's release key, which
  is kept off GitHub. TideMail checks the signature before it shows or installs
  anything, so someone who takes over the plugins repository can't offer a changed
  plugin. Plugins you already installed are not affected. Suggested by
  [@stemberajan](https://github.com/stemberajan)
  ([#328](https://github.com/allisonhere/tidemail/issues/328)).

### Added

- **New email layout (preview)** in Settings → Display draws HTML mail the way it
  was designed: columns side by side, centered text, colored buttons and banners,
  and the sender's colors adjusted to stay readable on your theme. This is the
  rendering planned for TideMail 2.0, off by default while it is tested. Turn it
  on and report anything that looks wrong. The command palette switches between it
  and the classic layout.
- **Plain text mail.** `Alt+T` in compose sends a message as plain text only, with
  long lines wrapped at 72 columns. Each account has a **Format**: HTML, plain
  text, or match, which writes plain text but answers HTML mail in HTML.
  `tidemail send --format plain` does the same on the command line. Asked for by
  [@assistcontrol](https://github.com/assistcontrol)
  ([#320](https://github.com/allisonhere/tidemail/discussions/320)).
- Compose underlines text that will be sent as a link in HTML mail. Suggested by
  [@assistcontrol](https://github.com/assistcontrol).
- `o` on a line with more than one link lists them so you can choose.

### Fixed

- Scrolling through the folder list no longer stalls behind a large folder.
  TideMail stops loading a folder as soon as the cursor leaves it. Measured by
  [@praffulomg](https://github.com/praffulomg)
  ([#236](https://github.com/allisonhere/tidemail/discussions/236)).
- Mail from Outlook and Exchange that packs its attachments into one `winmail.dat`
  now lists the files inside it, with their real names. If the message's text is
  only in there, TideMail shows it. This applies to newly synced mail. Reported by
  [@vitallish](https://github.com/vitallish), who also wrote the first version and
  tests ([#330](https://github.com/allisonhere/tidemail/issues/330)).
- TideMail accepts PGP signatures made with SHA-3 when sending signed mail. The PGP
  plugin needs an update too. Reported by
  [@stemberajan](https://github.com/stemberajan)
  ([#329](https://github.com/allisonhere/tidemail/issues/329)).
- Text a sender hides with a style sheet, such as a newsletter's preview line, no
  longer appears at the top of the message.
- A single line break in HTML mail no longer leaves a blank line, so addresses and
  product details stay together.
- Retention works on mail servers that reject date searches, such as Seznam's.
  TideMail now reads the messages' dates and compares them itself there, instead
  of failing with "Bad token (expecting date specification)".

## v1.16.0

### Security

- The install command no longer runs `install.sh` from the `main` branch, which
  no release signature covered. The installer and the launcher icon now ship with
  each release and are listed in its signed `SHA256SUMS`, and the installer checks
  the icon before using it. The install command names one release's installer,
  whose files GitHub no longer lets anyone change; it still installs the latest
  TideMail. If you saved the old command, replace it with the new one. The
  installation guide shows how to check the installer against a copy of the
  release key kept outside GitHub before running it. When TideMail can't write to
  its install folder, it no longer suggests the install script: it downloads and
  verifies the update itself, then gives the command that copies that verified
  file into place. Thanks to [@sgmakgg](https://github.com/sgmakgg) for the report
  and much of the fix
  ([GHSA-75c4-92vc-62gm](https://github.com/allisonhere/tidemail/security/advisories/GHSA-75c4-92vc-62gm)).
- Microsoft sign-in checks that the address you paste back belongs to the sign-in
  you started, and refuses one from any other attempt or site. Reported and fixed
  by [@sgmakgg](https://github.com/sgmakgg)
  ([GHSA-6mmr-8v97-mjjv](https://github.com/allisonhere/tidemail/security/advisories/GHSA-6mmr-8v97-mjjv)).
- Google sign-in opens your browser the same checked way as every other link, and
  on macOS a link can't be read as an option. Reported and fixed by
  [@sgmakgg](https://github.com/sgmakgg)
  ([GHSA-fwrc-rj35-xv8x](https://github.com/allisonhere/tidemail/security/advisories/GHSA-fwrc-rj35-xv8x)).
- The match-system theme follows light and dark changes only from the desktop
  itself, so another program can't fake one. Reported and fixed by
  [@sgmakgg](https://github.com/sgmakgg)
  ([GHSA-m6r7-9987-x87x](https://github.com/allisonhere/tidemail/security/advisories/GHSA-m6r7-9987-x87x)).

## v1.15.1

### Fixed

- When Google ends a Gmail account's Google sign-in, TideMail says to enter a
  Google App Password. It used to say "press M to re-authenticate", which isn't
  possible while Google sign-in is off. A refused password now has its own message.
- `install.sh` no longer mentions Google's approval when it updates TideMail, only
  on a first install.

## v1.15.0

This release fixes more security problems, so please update soon. It also adds
quick tagging with `#`.

### Security

- Releases are now signed. The updater and `install.sh` check the signature and
  install nothing if it is missing or wrong, so a swapped download can't get in.
  Reported by @sgmakgg.
- Huge messages and mailboxes full of large ones no longer use up the memory. A
  message over 100 MB shows the start of its text and a note, without its
  attachments, and one message loads at most 100 remote images. Reported by
  @sgmakgg.
- A plugin can only run a program inside its own folder. If a plugin stopped
  loading because its command is a link to somewhere else, copy the file into the
  plugin's folder. Reported by @sgmakgg.
- The TideContacts app that comes with its plugin asks for your approval before
  it runs the first time and after it changes. Plugins you install are readable
  only by you. Reported by @sgmakgg.
- Messages opened in the browser are kept in your own cache folder instead of the
  shared temporary one, and only web and email links in them work. Reported by
  @sgmakgg.
- TideMail opens only web and email links in the browser. Reported by @sgmakgg.
- A signed PGP message shows a warning when the plugin gives no result for its
  signature. It used to say "not signed". Reported by @sgmakgg.
- Saved AI summaries are readable only by you and never replace another file.
  Reported by @sgmakgg.
- The secret of your own Google client is kept in the system keychain instead of
  the settings file, the next time settings are saved. Reported by @sgmakgg.
- Saved attachments no longer get names that Windows can't open, such as
  `con.txt`. Reported by @sgmakgg.

### Added

- Press `#` to tag mail quickly: type a few letters of the tag and press `Enter`.
  It works on the open message, on everything you selected, across accounts, and on
  a collapsed conversation. The tag you used last is at the top, then the ones you
  use most, so tagging a run of messages is `#`, `Enter` each time. `Enter` on a tag
  they all have removes it, `Tab` keeps the list open, and a new name creates a
  tag. Requested by @norik1931
  ([#295](https://github.com/allisonhere/tidemail/issues/295)).
- The move picker (`m`) lists folders in the sidebar's order, including the order
  you set with `Shift+J` / `Shift+K`, instead of by name. Requested by @norik1931
  ([#317](https://github.com/allisonhere/tidemail/issues/317)).
- **Settings → Display → Highlight in account color** draws the highlighted
  message in its account's color in Unified Inbox, Needs You, Waiting on Them,
  Snoozed and search results. It is off by default. Requested by @norik1931
  ([#313](https://github.com/allisonhere/tidemail/issues/313)).

### Fixed

- `install.sh` no longer prints a stray `\n` in its error messages.
- `install.sh` no longer deletes your other copies of TideMail when you choose the
  folder with `INSTALL_DIR`. It tells you if one would still run first.
- Checking for updates in a copy you built yourself no longer says it is up to
  date. TideMail can't compare that version, so it says so and names the latest
  release instead.
- Update messages and the quit window say TideMail instead of Tide.
- The tags above an open message update right away when you change them, when a
  plugin or a sync does, and when you rename or recolor a tag. They stayed as they
  were until you resized the window or restarted.
- `c` copies an AI summary, as its window says, and `m` saves it. Only capital `C`
  and `M` worked.

## v1.14.1

This release fixes security problems, so please update soon. The first one
affects every version since v1.10.0.

### Security

- A crafted attachment name can no longer send commands to your terminal, such
  as changing the clipboard, when you open the email. Reported by @sgmakgg.
- One-click unsubscribe refuses links that lead to your own computer or network,
  and no longer opens them in the browser. It is only used for secure (HTTPS)
  links; others open in the browser. Reported by @sgmakgg.
- Testing a Gemini API key no longer shows the key when the connection fails,
  and API keys are never sent on if an AI service redirects to another site.
  Reported by @sgmakgg.
- Text pasted into a signed or encrypted message can no longer replace its
  attachments. Reported by @sgmakgg.
- A line break in an address or reply header can no longer add headers to a
  message you send. Reported by @sgmakgg.
- `install.sh` checks the download against the release's published checksum
  before running it, and stops if it doesn't match. Reported by @sgmakgg.
- Updates are only downloaded from GitHub, even when a download is redirected.
  Reported by @sgmakgg.

### Fixed

- A filter that deletes mail no longer erases it for good when the account has
  no Trash folder. TideMail now creates the folder and moves the mail there. If
  the server won't allow that, the mail stays where it is and the error is
  shown.

## v1.14.0

### Added

- Set `embed_signature_images = true` in an account's TOML block to send
  relative PNG, JPEG, and GIF signature images as inline MIME parts. For example,
  use `<img src="logo.png">` with `logo.png` beside the signature HTML file.
  Remote URLs stay remote. For an unsupported local image, set
  `data-remote-src="https://example.com/logo.svg"` on the image to use that URL
  instead. This setting is off by default. Contributed by @nathansizemore.
  ([#289](https://github.com/allisonhere/tidemail/pull/289))
- Help has guides. Press `?`, then `g` (or choose **Guides** at the bottom of
  the list) to read the TideMail guides without an internet connection. `/`
  searches all guides, `Tab` and `Enter` follow links, `Backspace` goes back,
  and `o` opens the online edition with screenshots and diagrams. Press `g`,
  or `←` in the guide list, to return to the shortcuts.
- Save a message as an `.eml` file, exactly as the server stores it, for an
  archive or another mail app. Press `s` in the message source view
  (`Ctrl+O`), or choose **Save message as .eml file…** in the command palette
  (`:`), then pick a folder. Existing files are never overwritten. From scripts,
  use `tidemail messages export cache:ID --out DIR`. Suggested by @deutschem1.
  ([#297](https://github.com/allisonhere/tidemail/issues/297))
- `Alt+M` reads the open message full screen, as it maximizes compose. The
  folder and message panes step aside and the text rewraps to the full width;
  every reading key still works. `Alt+M` again or `Esc` brings the panes back
  with the same message selected. Suggested by @dhullazaran.
  ([#298](https://github.com/allisonhere/tidemail/issues/298))

### Changed

- TideMail starts faster. It no longer asks the keyring for secrets that are
  not saved there, and it loads the spell check dictionary after the first
  screen is drawn, not before.
- Actions that could lose or change mail by surprise now ask first:
  - `R` (mark all read) names the folder, or every folder of the account, and
    how many messages are unread, and waits for `y`. It says when it is done,
    and in Unified Inbox it asks you to pick a folder.
  - `d` in Drafts asks before deleting the draft, which can't be undone.
  - In Manage filters, `a` runs every rule on all mail only on a second press.
  - Settings asks **Discard unsaved changes?** when you close it with edits;
    `F2` now saves there too, like `Ctrl+S`.
- On a collapsed conversation, `m`, `Alt+D`, `*` and `Z` now act on the whole
  conversation, like `d` and `a`. In the reader, `a`, `d`, `m`, `Z` and
  `Alt+D` act on the email on screen, even when messages are selected in the
  list, and the selection stays.
- In compose with Vim keys, `Ctrl+D` and `Ctrl+R` in the body belong to the
  editor (`Ctrl+R` redoes), so they no longer send the message or remove an
  attachment. `Ctrl+S` and `:w` still send.
- Settings no longer has a **Support** page. **Support Tidemail** on the About
  page and in the command palette opens GitHub Sponsors in your browser, set to
  a one-time amount.

### Fixed

- Filters no longer act on mail in Sent, Drafts, Trash, Spam or Archive. An
  unread message moved to one of these folders was taken for new mail there. A
  filter could then move it out again, and a filter that deletes mail could
  erase it from Trash for good. Running every filter by hand (`a` `a` in Manage
  filters) still covers the other folders, but now skips Trash too.
- `d` no longer deletes mail for good without warning when the account has no
  Trash folder. It now asks first, names the account, and suggests adding a
  Trash folder.
- A retention age with an enormous number, such as a 19-digit count of weeks,
  is now refused. Before, the number could wrap around and be read as a few
  days or months, so the policy would move mail far sooner than intended.
  Contributed by @baimocn. ([#305](https://github.com/allisonhere/tidemail/pull/305))
- Mail sent while offline now goes out by itself once there is a connection.
  Before, TideMail gave up after three tries, a minute apart, and the message
  stayed in the Outbox as failed until you retried it. Scheduled mail that came
  due while the computer slept is now sent when it wakes, not hours later.
- Sending no longer fails with "Helo command rejected: … you're lying about who
  you are" on servers such as azet.sk's. On a computer without a full network
  name, TideMail introduced itself with the domain of your email address. It now
  gives the computer's IP address, for example `[192.168.1.20]`, as the mail
  standard asks. Reported by @stemberajan, diagnosed by @sgmakgg.
  ([#309](https://github.com/allisonhere/tidemail/issues/309))
- Sync no longer fails with "uid search: …" on mail servers that reject date
  searches, such as Seznam's and azet.sk's. TideMail now looks for new mail by
  message number on those servers. Reported by @stemberajan, with the azet.sk
  cause traced by @sgmakgg.
  ([#292](https://github.com/allisonhere/tidemail/issues/292),
  [#310](https://github.com/allisonhere/tidemail/issues/310))
- One message with an incomplete sender or recipient address no longer stops a
  whole folder from syncing with "in envelope: … in address: … expected SP".
  When the server describes such a message in a form TideMail can't read,
  TideMail connects again and reads the messages' own headers instead. Reported
  by @stemberajan. ([#312](https://github.com/allisonhere/tidemail/issues/312))
- Mail that arrives while the Inbox is syncing now shows up right after that
  sync. Before, it could take until the next new message or up to 30 minutes.
- Input methods such as Mozc, fcitx and ibus now show uncommitted text and
  their candidate list at the cursor in text fields, including compose's
  Subject and message body, instead of in the bottom-left corner. Reported by
  @norik1931. ([#293](https://github.com/allisonhere/tidemail/issues/293))
- Clicking **Read** or the notification body now brings TideMail to the front on
  KDE Plasma 6 too, not only on Hyprland, so the notified message opens in a
  visible window. KDE activation only raises a terminal process with a single
  window; ambiguous multi-window terminals report an error, and TideMail
  reports an error unless the window actually becomes active. KWin's activation
  policy still decides whether another virtual desktop switches. Contributed
  by @sgmakgg. ([#303](https://github.com/allisonhere/tidemail/pull/303))

## v1.13.0

### Changed

- The selected row flashes briefly when focus moves to another pane, so it is
  easy to see where you are. A pane with no selected row flashes its title.
- Help search (`?`, then `/`) understands plain words. `file attachment`,
  `atach` or "how do I send an email" now find the right shortcut; word order,
  endings, everyday synonyms and small typing errors are fine. The best matches
  come first, on one page.
- **Go to folder** (`G`) now also lists the views at the top of the sidebar:
  Unified Inbox, Needs You, Waiting on Them and Snoozed. They come first, so
  `G` then `Enter` opens the Unified Inbox. Suggested by @andreas-bulling.
  ([#279](https://github.com/allisonhere/tidemail/issues/279))
- `d` and `a` in the message list now delete or archive a whole collapsed
  conversation. They used to remove only its first message, and the next one took
  over the same line, so nothing seemed to happen. Delete asks first, and `o` there
  deletes only the first email. `Ctrl+Z` restores them all.
  Expand the conversation, or open an email, to remove a single one.
- Retention: `6m` and `1y` now mean calendar months and years, not 180 and
  365 days. The policy form and the preview show the exact cutoff day
  ("received before 11 Jun 2026"), so the counts can be checked against server
  tools. Policies saved earlier keep their age in days. Suggested by @cm4rs.
  ([#216](https://github.com/allisonhere/tidemail/issues/216))
- Settings: `j` and `k` no longer type into a text row such as **Ollama URL**.
  A text row is highlighted until `Enter` opens it for typing; `Enter` keeps the
  edit, `Esc` puts the old value back, and moving to another row keeps it. A
  click still opens it at once. Reported by @andreas-bulling.
  ([#225](https://github.com/allisonhere/tidemail/issues/225))
- Deleting a filter now takes a second press of `d` on the same rule; any other
  key cancels.
- Reply and reply all to a PGP-encrypted message start with **Encrypt** on, so
  the answer to private mail isn't sent unencrypted by accident. `Alt+E` turns
  it off for that reply. Needs a PGP plugin. Suggested by @deutschem1.
  ([#224](https://github.com/allisonhere/tidemail/issues/224))
- Settings → AI: the **Ollama** provider is now **Local server**, and its
  **Model** row lists the models your server has, with the loaded one chosen
  if you have not picked one. It used to offer five fixed names, and saving
  Settings replaced an `ollama_model` set in `config.toml` with `llama3.2`. If
  no server answers you can type a model name. Suggested by @andreas-bulling.
  ([#225](https://github.com/allisonhere/tidemail/issues/225))

### Added

- Settings → Display → **Conversations start open** (`conversations_open`) shows
  conversations expanded in the message list until you close them.
- Conversation rows have a speech-bubble icon before the sender, with icons on and a
  Nerd Font tag style.
- Filters can add a tag: choose **Add tag** in the form, or write `tag mail from
  nixihost with #servers`. Typing a new name after `#` offers **+ create tag**, and
  the tag is created when the rule is saved. It is stored on the mail server. Rules
  after an Add tag rule still run on the same message.
- Settings → Display → **Tag colors** also lists your server tags, so a tag made by
  a filter can be colored there, for every account at once.
- Message rows mark messages that carry a file attachment: `@` next to the
  star, or a paperclip when you use a Nerd Font tag style. Embedded images and
  signature files don't count, so newsletters with a logo stay unmarked. The
  marker takes one cell right after the star, so subjects stay aligned.
  Suggested by @cm4rs. ([#246](https://github.com/allisonhere/tidemail/issues/246))
- Replied-to mail is marked: a read message you have answered shows `↪` in
  the read-status column (`r` with icons off, as in mutt). Sending a reply
  sets the IMAP `\Answered` flag on the original once the reply is delivered, in every
  folder it is in, and mail answered from other clients shows up after the
  next sync. The arrow points away from `↩`, which means "needs a reply" in
  the tag column. Suggested by @cm4rs.
  ([#247](https://github.com/allisonhere/tidemail/issues/247))
- Unified Inbox, Needs You, Waiting on Them and Snoozed: a message that is not
  in an Inbox shows its folder's name, in a muted color, just before its date,
  so you can tell mail from a folder included in the Unified Inbox, such as
  `Lists/golang`, from Inbox mail. Inbox rows have no label, nor do your sent
  messages in Waiting on Them, so with no folders included the Unified Inbox
  and Needs You look as before. Waiting on Them and Snoozed gather mail from
  every folder, so their rows can name any folder. On a narrow pane the label
  is left out rather than the subject. Suggested by @cm4rs.
  ([#245](https://github.com/allisonhere/tidemail/issues/245))
- **OpenAI-compatible** AI provider: point TideMail at any server with the
  OpenAI API, such as OpenRouter, 9Router, LiteLLM, vLLM or a company gateway.
  **Preset** fills in known addresses. The API key is optional and kept in the
  keychain for that address only. A remote server must use `https://`. Proposed
  by @Jelloeater.
  ([#188](https://github.com/allisonhere/tidemail/issues/188))
- **Empty Trash** and **Empty Junk**: right-click either folder, or use the
  command palette. TideMail counts every message in it on the server, including
  mail it never downloaded, shows the number, and deletes exactly those for good
  once you confirm (twice from 1,000 messages). Mail arriving meanwhile stays.
  Suggested by @cm4rs.
  ([#233](https://github.com/allisonhere/tidemail/issues/233))
- Passwords from a password manager. In the account form, the **Password cmd**
  row takes a command that prints the account's password, like msmtp's
  `passwordeval`, for example `pass show mail/work`. **SMTP Pass cmd** under
  Advanced does the same for a separate SMTP password. In `config.toml` they are
  `password_command` and `smtp_password_command`. TideMail uses the first line
  the command prints, so `pass`, `rbw`, `bw`, `op` and your own scripts all
  work. It asks once per session, before the screen opens so terminal prompts
  work, and asks again only if the server rejects the password. `tidemail`
  commands that only read the local cache never run it. The password is kept in
  memory only, never in the keychain or `config.toml`, and a failed command
  never falls back to an old saved password. Thanks
  [@andreas-bulling](https://github.com/andreas-bulling).
  ([#223](https://github.com/allisonhere/tidemail/issues/223))
- Local AI servers other than Ollama. The **Local server** provider also works
  with llama.cpp's `llama-server`, LM Studio and other servers that have the
  OpenAI-compatible API. With the default **Server URL**, TideMail looks on
  ports 11434, 8080 and 1234 and fills in the one that answers.
  ([#225](https://github.com/allisonhere/tidemail/issues/225))
- The buttons on the Settings Support and About pages are clickable with mouse
  support on: one click presses them.
- **Settings → Support** has a **Star on GitHub** button beside the sponsor
  buttons, for people who are not able to sponsor: a star is free and helps other
  people find TideMail. It opens the repository.
- Open one attachment with your default application without saving it first:
  `Alt+O`, or **Open attachment…** in the command palette. TideMail keeps a
  temporary copy in a private folder and deletes it when it closes. Ordinary
  documents, images and media open at once; programs, scripts, macro-enabled
  Office files, web pages, archives, unfamiliar types and files that look
  disguised (a program named like a document, hidden characters in the name) ask
  first with a warning, and only `y` confirms. Attachments of encrypted (PGP or
  S/MIME) or decrypted mail are never opened this way, since that would write them
  to disk unprotected. ([#219](https://github.com/allisonhere/tidemail/issues/219))
- Retention. The second tab of **Manage filters** (and **Settings → Filters →
  Retention**) moves mail out of a folder once it is older than a number of days:
  for example alerts to Trash after two weeks. It never deletes anything; mail
  goes to Trash, Archive, or a folder you choose, and starred and unread mail stay
  by default. Age counts from the day the server received a message, and the
  server is asked for old mail, so messages TideMail never downloaded are
  covered. A new policy shows a preview (how many would move, how many stay) and
  only runs on its own after you agree; it then runs every few hours while
  TideMail is open, at most 500 messages at a time, and `l` shows what every run
  did. **Run retention policies** pauses them all (`retention_enabled`).
- Filters recognize tags. A rule can ask whether a message has a tag, such as
  `move #billing mail to Receipts` or `archive newsletters not tagged #reply`,
  using the built-in reply, urgent and important tags, categories, and IMAP tags
  like Work and To Do. The AI is told which tags exist and never invents one. A
  rule matches a tag by its whole name, so a rule for `#git` does not catch
  `#github`; an IMAP tag is matched by its keyword, so renaming it keeps the rule
  working. Rules that test a tag run again when a plugin stores its result for a
  message, since plugin tags arrive after the mail.
- Typing `#` in the filter description box or the search box opens a list of tags,
  each in its own color. `↑`/`↓` choose, `Tab` or `Enter` insert the tag, and
  `Esc` closes the list.
- Build a filter by hand, with no AI. **Manage filters → n** (or **Settings → Filters →
  Build by hand**) opens a form: pick the account, whether all or any conditions
  must hold, and each condition's field, operator and value, then the action and
  folder. Tag and folder cells list what exists as you type, and under the form
  the rule is shown in words with how many cached messages in the inbox it would
  match. It ends on the same review screen as an AI-written rule.
- **Settings → Filters**, after AI, shows your filters at a glance and starts a
  new one, so they are easy to find. **Run filters on new mail** pauses every
  filter on arriving mail without deleting any (`filters_enabled` in
  `config.toml`); testing and running a filter by hand still work.
- Edit an existing filter: `e` in **Manage filters** opens it in the form, and
  saving replaces it in place, keeping its position, account, and on/off state.
  `E` rewords it instead, reopening its description for the AI to rebuild. On
  the AI review screen, `f` opens the rule in the form to adjust it by hand.
- Typing `!` in the filter description box opens a list of folders, for the move
  target (`move #billing mail to !Receipts`). A `!name` that is not an existing
  folder is still a new folder to create. A line at the bottom of the box reminds
  you that `#tag` and `!folder` bring up lists.
- A separate SMTP password. Set **SMTP Password** under Advanced in the account
  form (or `smtp_password` in `config.toml`) when your provider issues one
  password for IMAP and another for SMTP; it overrides `password` for SMTP only,
  and a blank one reuses the account password. Like the account password it is
  kept in the system keychain, and clearing the field removes it. It is not used
  with OAuth sign-in. ([#207](https://github.com/allisonhere/tidemail/issues/207))
- French spell check. Pick **Français** under **Settings → Editor → Spell check
  language** (or `compose_spell_lang = "fr"`). It uses the Dicollecte `fr_FR`
  dictionary, accepts elided words such as `l'ami`, `qu'il` and `jusqu'à` when
  the word after the apostrophe is right, and corrects a typo after the prefix
  while keeping it (`l'ordinatuer` becomes `l'ordinateur`). It works offline,
  like English and Español. ([#208](https://github.com/allisonhere/tidemail/issues/208))

### Fixed

- The theme picker's key hints no longer push its right border one column out
  of line. Enter was drawn as an emoji that some terminals show one cell wide
  where TideMail counted two; it is now `↵`.
- Deleting, archiving or moving several selected messages now leaves the cursor
  on the next message in the list. With the cursor on a selected row it used to
  skip ahead, by one message for each selected row above it.
- Starting TideMail now waits up to a minute for you to answer your keyring's
  prompt, as saving a password already did. It used to give up after three
  seconds and start without your saved passwords. A line in the terminal says
  what it is waiting for. Reported by @deutschem1.
  ([#266](https://github.com/allisonhere/tidemail/issues/266))
- TideMail asks the keyring for each saved password once at startup, and no
  longer stores a test entry first when a password reads back: one request for
  a saved password where there were five. KeePassXC asks you to allow every
  request, so that meant a row of dialogs, and could leave an `ok-…` entry behind.
  ([#266](https://github.com/allisonhere/tidemail/issues/266))
- The message editor's cursor is now a solid block in every mode, with the
  character under it still readable. In vim Insert mode it was a thin bar that
  hid the next character, and the plain editor's cursor hid it too.
- TideMail no longer asks to unlock GNOME Keyring at startup when it has nothing
  saved there, for example when every account uses a **Password cmd** (#262,
  reported by @deutschem1). It used to store a test entry first, which needs an
  unlocked keyring.
- Saving a password, API key or plugin secret now gives you up to a minute to
  unlock your keyring. It used to give up after three seconds and put the password
  in `config.toml` without saying so. If the keyring stays locked, TideMail now
  tells you where the password went. Reported by @deutschem1.
  ([#262](https://github.com/allisonhere/tidemail/issues/262))
- Deleting or archiving an email that reached two of your accounts now clears it
  from the Unified Inbox and Needs You in one press. Only one copy was removed
  before, so the row stayed where it was, still highlighted. Each copy goes to
  its own account's Trash or Archive, and `Ctrl+Z` restores them all.
- Delete, archive and move now work while a message's read/unread change is
  still being saved. Pressing `d` soon after opening a message used to do
  nothing, with no explanation, until the mail server answered, and deleting a
  conversation left that message behind. While a whole folder is being marked
  read these keys still wait, but now say so.
- Security: TideMail is now built with Go 1.26.12. The Go version used before
  had known vulnerabilities in code TideMail relies on, including secure
  connections to mail servers and reading message headers. Reported and fixed
  by @sgmakgg, who also added a vulnerability scan to the project's checks.
  ([#248](https://github.com/allisonhere/tidemail/issues/248),
  [#249](https://github.com/allisonhere/tidemail/pull/249))
- Text fields in the account form, the identity editor and Settings now scroll
  as you type past their right edge, so the cursor and the end of the text stay
  in view. A long **Password cmd** used to run off the field and hide the
  cursor. Reported by @deutschem1.
  ([#240](https://github.com/allisonhere/tidemail/issues/240))
- The account form no longer limits passwords to 256 characters. A longer
  password set in `config.toml` was cut short when the account was edited and
  saved.
- Reader: a URL too long for the reading pane wraps onto several lines, and
  Ctrl+click on any piece now opens the whole address. It used to open only
  the part on the first line, or nothing from the later lines; `o` on the
  focus line had the same problem. Reported by @git-dimiz.
  ([#243](https://github.com/allisonhere/tidemail/issues/243))
- Contacts: in the new and edit contact form, `↑` and `Shift+Tab` now go to
  the previous field; `↑` used to move down like `↓`. `j` and `k` type as
  letters instead of moving between fields, so a name such as "Jakob" can be
  entered. Reported by @deutschem1.
  ([#241](https://github.com/allisonhere/tidemail/issues/241),
  [#242](https://github.com/allisonhere/tidemail/issues/242))
- Mouse support now keeps working after TideMail hands the terminal to another
  program: a password command that asks for a passphrase when you save or
  test an account, a plugin's terminal program, or the advanced contacts app.
  Clicks and the wheel used to stop until mouse support was turned off and on
  again in Settings. Reported by @deutschem1.
  ([#244](https://github.com/allisonhere/tidemail/issues/244))
- Password commands that ask for a passphrase on the terminal, such as
  `openssl enc -d …` or `gpg --decrypt` with a terminal pinentry, no longer
  print their prompt over the TideMail screen and hang when you save or test
  an account. The screen steps aside while such a command runs, then comes back.
  A command that runs later in the session, when it cannot ask, now fails at
  once with its error. Reported by @deutschem1.
  ([#223](https://github.com/allisonhere/tidemail/issues/223))

- Newsletter calls to action such as "Read the story →" and "Get the deal →" are
  now buttons in the reader, and Ctrl+click opens them in a terminal that supports
  hyperlinks. They used to be plain text because they were styled as text links or
  got their colour from the table cell around them.
- Clicking **About** or **Support** in the Settings section list now starts the page's
  animation; it used to sit on its first frame until you pressed an arrow key.
- Archive (`a`) works on Gmail accounts in any language. It looked for English
  folder names, so "Tutti i messaggi" and other localized "All Mail" folders were
  not found. It now uses the server's own `\Archive` or `\All` marking first.
  ([#218](https://github.com/allisonhere/tidemail/issues/218))
- Sending works on servers that offer `AUTH LOGIN` and not `AUTH PLAIN`, such as
  on-premises Exchange. It used to fail with "504 5.7.4 Unrecognized
  authentication type". Reported by @andreas-bulling.
  ([#223](https://github.com/allisonhere/tidemail/issues/223))
- **Test connection** for a local model no longer fails when the model was
  pulled without a tag: `llama3.2` now matches the `llama3.2:latest` that Ollama
  lists. When a model is missing, the error lists the ones the server has.

## v1.12.0

### Added

- `match-system` theme: follows your desktop's light/dark setting (GNOME
  Settings → Appearance, or any desktop with `xdg-desktop-portal`) and switches
  live when you change it, like Ghostty and GTK apps do. Choose the two themes
  under Settings → Display → Light theme / Dark theme, or with `theme_light` and
  `theme_dark` in `config.toml` (defaults `catppuccin-latte` and
  `catppuccin-mocha`). See [Themes](docs/guide.md).
- "Include in Unified Inbox" for any folder, from the command palette or the
  folder's right-click menu. The folder's mail then shows in the Unified Inbox,
  its unread count, Needs You, `messages list`, the plugin `inbox` scope, and
  background sync. Push accounts with such a folder also check every 5 minutes.
  Useful for the `Unbekannt` folder on WEB.DE, GMX and Mail.com. The setting is
  local to TideMail. See [Managing folders](docs/guide.md).
  ([#195](https://github.com/allisonhere/tidemail/issues/195))
- On Linux, a new-mail notification closes by itself once its mail has been
  read, deleted, archived, or moved, whether in TideMail or in another client.
  A notification for several messages stays until all of them are handled;
  until then its actions cover only the messages still unread.
- Sending identities: one account can send as several addresses, each with its
  own signatures, without syncing the mailbox twice. Add them under
  **Accounts → Edit → Identities**; each has a From address, a text signature
  and an HTML signature file, and either signature left blank uses the
  account's. Identities appear in the compose From picker, replies to mail sent
  to one pick it, and reply all leaves them off Cc. They are saved as
  `[[account.identity]]` in `config.toml`; existing `aliases` work as before.
  See [Sending identities](docs/guide.md#sending-identities).
  ([#203](https://github.com/allisonhere/tidemail/issues/203))

### Changed

- Packaged builds no longer check GitHub for updates. Their package manager
  owns updates, so the in-app checker and the `U` prompt are disabled; Settings
  → Updates names the package manager and shows its update command instead.
- A mail connection that sat unused while the computer slept is replaced at once instead of being
  tested first, and testing a kept connection gives up after five seconds. An action no longer
  spends its time limit waiting on a connection the network has dropped.
- `fetch.log` now records the start of a folder's first sync and the end of its
  server message-list step, with message counts and timings. A sync that never
  finishes used to leave nothing in the log, which made a hang on a very large
  mailbox hard to diagnose. ([#210](https://github.com/allisonhere/tidemail/issues/210))
- Syncing a large mailbox no longer downloads every message's flags each time.
  TideMail compares the mailbox's counters with the last sync and skips the flags
  fetch when nothing changed; with CONDSTORE it fetches only the changed flags.
  A removal, a manual sync (`s`), a UIDVALIDITY change or a periodic check (every
  five minutes without CONDSTORE) still rechecks everything, so a flag changed in
  another client can take up to five minutes to appear on a server without
  CONDSTORE. ([#211](https://github.com/allisonhere/tidemail/issues/211))
- With conversation grouping, a conversation's parent is now always its oldest
  message and its children run oldest to newest, however the list is ordered.
  It used to be the message that ranked first under Starred First, Unread First
  or newest-first, so the last reply could become the parent and a read-state
  change could reparent a conversation. The list still places each conversation
  by that message. Replying to, deleting or starring a collapsed conversation now
  acts on its oldest message. **Settings → Display → Newest message is the
  parent** (`conversation_newest_parent = true`) reverses this: the newest
  message is the parent and children run newest to oldest.
  ([#204](https://github.com/allisonhere/tidemail/issues/204))

### Fixed

- Waiting on Them, the snoozed row's `↗` line, and plugin reports now count your
  email aliases and sending identities as your own addresses. Mail you send
  from an alias or identity starts a wait, is no longer listed as someone you
  are waiting on, and counts as yours in `latest_from_me`, `sent` and contact
  analytics. ([#206](https://github.com/allisonhere/tidemail/issues/206))
- SMTP: TideMail now announces a fully-qualified name in EHLO (this machine's
  hostname, else your sender address's domain, else the local IP in brackets)
  instead of `localhost`, so servers that reject non-FQDN HELO names (Postfix
  `504 5.5.2 Helo command rejected`) accept the message. (#201)

- The Inbox pinned under each account in the sidebar is always the account's real Inbox. A folder
  deeper in the tree that is named `Inbox` (for example `Archive.Work.Inbox`) no longer takes its
  place, and such folders now appear under Labels like any other folder instead of being hidden.
  ([#197](https://github.com/allisonhere/tidemail/issues/197))
- Text taken from an HTML-only message (its preview, and the text shown when there is no plain-text
  part) no longer starts with a stray `96` or other leftovers from the comments that only Outlook
  reads, such as `<!--[if mso]>…<o:PixelsPerInch>96</o:PixelsPerInch>…<![endif]-->`.

## v1.11.0

### Added

- Delete forever (`Alt+D`, or **Delete current message forever** in the command palette)
  removes the selected message(s) without moving them to Trash. It asks first and only
  `y` confirms; the six-second undo window then applies. On Gmail the message is also
  erased from All Mail and every label, with nothing left in Trash. See
  [Delete forever](docs/guide.md).
- Omarchy Mono, a family of three gray-only themes: `omarchy-noir` (near-black),
  `omarchy-graphite` (softer dark) and `omarchy-paper` (light). Selected rows are
  one inverse bar; alerts are tonal pills with `✓` `!` `✗` glyphs instead of
  green, yellow and red; every tag key has a gray default tone, with its usual
  label and glyph. A tag color you set is kept, and drawn as the gray of the same
  lightness so the theme stays monochrome. See
  [Omarchy Mono](docs/themes.md#omarchy-mono).
- A custom theme made only of neutral grays is drawn as a monochrome theme, and
  Theme Studio can copy Noir, Graphite and Paper as starting points. The theme
  file format is unchanged.
- `demoseed -showcase -theme NAME -now TIME` builds a fictional, triaged mailbox
  for screenshots (see `docs/demo/README.md`).
- `reply_focus_body` in `[display]` (also **Settings → Editor → Reply opens in the
  body**): reply and reply all open with the caret in the message body, above the
  quote, instead of on the first header field. Off by default; forward is unchanged.
- `Ctrl+J` / `Ctrl+K` scroll the open message one row down or up while the message
  list keeps focus, so a long message can be read without moving to the reader.
  `J`/`K` still page the list.
- Custom themes. Save a TOML palette as `~/.config/tidemail/themes/<name>.toml`
  and pick it from the theme picker (`T`) or Settings; it is stored as
  `theme = "user/<name>"`. Files are validated strictly, colors are
  contrast-corrected, and the folder is rescanned whenever the picker or
  Settings opens. See [Themes](docs/themes.md#your-own-themes).
- Plugin screens and terminal hand-over (experimental). A plugin that declares
  the `ui.screen` capability opens declarative lists, forms and views that
  TideMail draws in its own windows and theme; every plugin call follows a key
  press, and color fields use the same picker as the tag colors editor. A plugin
  that declares `ui.terminal` runs its own program on the terminal after you
  approve that exact program (revocable under the plugin's settings). `enter` in
  the plugin list runs a plugin's default (`default_action` when it has
  several); `o` opens the others. Views gain a `swatch` block. See
  [plugins/ui.md](docs/plugins/ui.md).
- Theme Studio, a first-party plugin built from `examples/plugins/theme-studio/`,
  to create, import, edit, preview, export and delete custom themes. Plugins with
  the new `theme_preview` permission can ask TideMail for an isolated theme
  preview; applying a theme stays a separate, confirmed TideMail action
  (`a` in the preview). See [Themes](docs/themes.md#theme-studio).
- `tidemail plugin test` checks `ui.screen` plugins (`--screen-fixture` replays
  events) and confirms a `ui.terminal` program exists without running it. A JSON
  Schema and example responses for screens are published in `docs/plugins/`.

### Changed

- Drafts now sync to the server. Each draft you write or edit is uploaded to the account's
  Drafts folder, so Gmail, webmail and your phone show the same text; editing a draft that came
  from the server updates it instead of leaving a stale copy there. The upload waits until you
  stop typing, and closing the draft uploads at once. Each upload replaces the previous server
  copy, and discarding or sending a draft removes its server copy. On Gmail the old copy is
  erased through Trash so nothing is left behind. Drafts set to PGP sign or encrypt are never
  uploaded. Turn it off with **Settings → Editor → Sync drafts to the server**
  (`sync_drafts = false`). Drafts edited in the last 14 days that were saved before this update
  are uploaded the next time their Drafts folder syncs. See [Draft sync](docs/guide.md).
- The Support page's Pac-Man now catches the coffee on the first pass instead of the
  second, and the animation plays once: after the broom sweeps him away the counter
  stays empty, with the lane in the panel's own background, until you reopen the
  page. The plain (VT52) Support page is unchanged.
- A tag color you choose is adjusted when it is drawn so it works on any theme: it
  keeps its hue and saturation, moves lighter or darker until it stands out from the
  row it sits on, and gets readable text. A color that already works is unchanged.
  Per-tag IMAP colors are fitted the same way. On the monochrome themes the color is
  drawn as the gray of the same lightness.
- On monochrome themes the Settings About and Support illustrations are drawn in
  gray and per-account accent colors are not drawn (they are kept and return on any
  other theme).
- Every folder sync now shows the spinner in front of its folder in the sidebar, the
  same one pressing `s` shows, so you can see which folders are being fetched. That
  covers the sync at launch, the timer, push updates, refreshes after waking from
  sleep and the refresh when you rest on a stale folder; since v1.0.19 only a sync
  you started spun. The `syncing...` status line still appears only for the syncs you
  start and the one TideMail runs at launch, so a background fetch never puts text
  there while you read.

### Fixed

- Moving from the message list to the preview pane in Drafts (`→`, `l`, `Tab`, or a click) opened the draft
  in the editor instead of letting you read it. It now only previews the draft; `Enter` or `c` opens it for
  editing, from the list or the preview pane. In Drafts, `c` therefore opens the draft under the cursor;
  press it from another folder or the sidebar to start a new message.
- Bulleted and numbered lists lost their markers in the styled reader (`First item`
  instead of `• First item`, `1One` instead of `1. One`): the glamour theme blanked
  the item and enumeration prefixes. Present since v1.1.1.
- A bounce (delivery failure) no longer lists its delivery-status report and the
  copy of your original message's headers as `attachment.bin` files. Those
  machine-readable parts are hidden, and the explanation in the message text is
  unchanged. An attached message is named `attachment.eml`.
- The mail cache was readable by other users on the machine: the data directory
  was created `0755` and `mail.db` (with its `-wal` and `-shm` files) was `0644`,
  although it holds message bodies, headers and attachments. New installs now use
  `0700` for the directory and `0600` for the database, and an existing cache is
  tightened the next time TideMail starts.
- A saved theme that cannot be found (for example a custom theme whose file was
  removed) is no longer replaced by the default when you save other settings.
- Terminal default colors are written only when they are plain `#rrggbb` values.
- The plugin list now shows a granted `theme_preview` permission as
  "Preview themes"; it was missing from the permission checklist.
- Opening a signed or encrypted message now shows the "Press D to decrypt or
  verify" hint straight away; it only appeared after the pane was redrawn.
- The `suspicious` tag category (set by Spam & Phishing Guard) now has its own
  editable tag color, red by default; it was drawn in the generic category
  color because the category was missing from the list of known ones.
- Installing a plugin from the catalog now makes a `ui.terminal` plugin's
  separate `terminal_command` program executable, so such plugins can be
  installed in the app. The program still asks for your approval on first launch.

## v1.10.3

### Added

- Press `/`, type a query, then `Ctrl+G` in mail search to find and cache
  uncached matches on IMAP servers (up to 25 per folder; 20 seconds per folder,
  two minutes overall). The status bar reports **Searching servers…**, then
  **Server search** with any folders that were unavailable or limited. Outside
  message search, `Ctrl+G` keeps its other meanings, such as the grammar check in
  Compose.

- `mailboxes list` reports `server_count`, the number of messages the server
  held when a TUI sync last listed that folder, and `server_count_at`, when it
  did. Both are null until then. Comparing
  `server_count` with `cached` shows how much of a folder is in the cache; the
  CLI itself never syncs, so the count can be out of date. Thanks to @kgemici.
- Fuzzy folder filter, suggested by @drjackyl. `G` opens **Go to folder**: type
  part of a folder's path (`acin` finds `Projects/Acme/Invoices`) and press
  Enter to jump to it, across all accounts, opening collapsed parents on the
  way. In the move picker (`m`), `/` filters every folder in the account the
  same way and Enter moves straight there. The command palette has a "Go to
  folder" entry.
- Set `TIDEMAIL_AGENT=1` to enforce configured agent capability checks on every
  mail command in a session (cached reads, drafts, sends, interactive compose
  actions and outbox actions), even when a command omits `--agent` or passes
  `--agent=false`. It grants no capability, send approval still applies, and the
  generated agent skill now tells agents to set it. Thanks to @kgemici.
- `messages list` and `messages search` take `--account ID`, repeatable
  `--mailbox NAME`, `--since` / `--before` (`YYYY-MM-DD`), `--starred` and
  `--sort date|relevance`. Filters run before pagination, so totals and pages
  describe the selected scope. Scoped searches sort newest first, an empty
  search query matches everything in scope, and an unscoped list still opens on
  the unified inbox. Thanks to @kgemici.
- `mailboxes list [--account ID]` lists cached folders with raw and display
  names, special-use flags and local cached/unread counts. In agent mode it
  needs `messages.metadata`. Thanks to @kgemici.
- Cached read commands accept options before or after an ID or query, `--`
  makes the remaining arguments literal, and flags that do not apply to a
  command are rejected. Thanks to @kgemici.
- Search now finds words in HTML-only messages. When a message has no plain
  text, the index holds text extracted from the HTML: link labels are kept;
  link URLs, scripts, styles and document metadata are not, and nothing is
  fetched. Stored bodies are unchanged. Thanks to @kgemici.
- `messages search` accepts "quoted phrases" for adjacent words, a trailing `*`
  for a prefix on any word, and `--exact` to match whole words only (the last
  word is otherwise still a prefix, as before). Thanks to @kgemici.
- `messages read` also returns `text` and `text_source` (`plain`, `html` or
  `none`) beside `body_text` and `body_html`. Thanks to @kgemici.
- `messages read` also returns `reply_to`, `in_reply_to`, `references` and the
  message's attachments (id, name, size, type, inline, and whether the contents
  are cached), never the contents. `--headers` adds the raw header block; it is
  kept for mail cached from now on, so older messages may have none.
  Thanks to @kgemici.
- `messages thread cache:ID` returns a conversation's metadata, oldest first,
  across every cached account and folder, using the same threading as the
  client. It needs `messages.metadata` under `--agent`. Thanks to @kgemici.
- `messages list` and `messages search` accept `--dedupe`, which collapses
  copies of one Message-ID (a message in both Inbox and Archive) before the
  total and the page are counted. Thanks to @kgemici.
- `messages attachments cache:ID --out DIR` saves a message's attachments,
  inline parts included, using cached contents or fetching them over IMAP
  without marking the mail read. Under `--agent` it needs the new
  `attachments.read` capability, which is denied by default and not implied by
  `messages.read`. Files are never overwritten (`name-1.ext`), names are
  cleaned with the same rules as `Ctrl+D` (`Report Q3.PDF` → `report-q3.pdf`,
  names over 100 bytes shortened), and the fetch is refused unless the stored mailbox UIDVALIDITY
  matches the server's. Thanks to @kgemici.

### Changed

- The bottom status bar's action hints are clickable when Mouse support is on.
  Clicking a hint presses its displayed shortcut, including uppercase keys;
  plain status text and navigation hints remain inert.
- Opt-in mouse support now works in dialogs: click footer actions, select and
  open list rows, scroll lists and Help, and focus Settings, account, contact,
  classification, schedule, and Compose controls. Clicks outside a dialog do
  not dismiss it.
- **`messages list` and `messages search` now leave out Trash, Junk, Spam and
  Deleted folders by default** (detected by the `\Trash` / `\Junk` flags, then
  by name). Pass `--include-trash`, or name the folder with `--mailbox`, to get
  them back. Scripts that relied on results from those folders will see fewer
  messages. Thanks to @kgemici.
- Text output of message lists shows the date and the folder name.
  Thanks to @kgemici.
- The search index is rebuilt once after upgrading, to cover HTML-only mail. A
  cache of more than 2000 messages is rebuilt in the background in batches, so
  start-up is not delayed; search results fill in as it proceeds, and a command
  that exits early resumes the work on the next run. Thanks to @kgemici.
- Saving attachments with `Ctrl+D` keeps only the last part of a name that
  contains a path (`../../etc/passwd` → `passwd`, previously `....etcpasswd`)
  and removes leading dots, so an attachment such as `.zshenv` can no longer
  create a hidden file. Thanks to @kgemici.

### Fixed

- Drafts preserve the selected From alias and PGP settings. Closing a draft
  containing only a Bcc recipient offers to save it. Editing signed-and-encrypted
  Outbox mail restores both toggles when the queued record has both settings.
- Compose footer actions accept clicks. The status bar remains visible in short
  terminals and shows search controls while a query is being edited.
- Mail search shows progress until the current query completes.
- Text in angle brackets, such as `<name>`, is no longer missing from the HTML
  version of sent mail. HTML typed or quoted in a message is sent as text.
- Long paragraphs no longer produce lines over SMTP's length limit, which some
  servers reject or re-wrap. Message text is now sent quoted-printable.
- Plugins load on Windows. Every plugin was rejected as "not executable".
- Snooze "Later today" wakes on the hour after 5:00 PM in half-hour time zones,
  such as India, instead of at half past.
- Replies and inline forwards preserve nested quotes from HTML emails without
  copying terminal quote bars into the outgoing message.
  Thanks to @nathansizemore.
- Scrolling a message containing keycap emoji (such as 1️⃣) no longer breaks the
  layout. The reader shows the plain digit or symbol instead.
- A dialog opened over a message containing emoji (such as ☀️ or ▶️) no longer
  draws with a ragged, shifted border. An emoji cut in half by the dialog's
  edge is now drawn as a blank cell instead of moving the rest of the row.
- Accounts on servers that ignore a login sent before their greeting, such as
  QQ Mail, can now connect. They previously failed with `unexpected EOF`.
  Thanks to @east4ming.
- Folders sync on NetEase accounts (163.com, 126.com, yeah.net), which refused
  every folder with `Unsafe Login`. TideMail now identifies itself to IMAP
  servers that support the `ID` command. Thanks to @east4ming.

## v1.10.2

### Added

- **Settings → General → Downloads folder** sets where saving attachments (`Ctrl+D`),
  the log and plugin reports starts. Left blank it follows `XDG_DOWNLOAD_DIR` (the
  variable, or `user-dirs.dirs`) and then `~/Downloads`. It is saved as `download_dir`
  at the top of `config.toml`. (#162, thanks @firecat53.)
- `send` and `draft create` take `--in-reply-to cache:ID` to thread a message
  as a reply to a cached message (an ID from `messages list`). It sets
  In-Reply-To and References, so CLI and agent replies group under the original
  in TideMail and in the recipient's mail client. Under `--agent` it needs the
  `messages.metadata` capability. Thanks to @kgemici.

### Changed

- Settings has a new **General** section. **Browser command**, **Confirm before
  quitting**, **Desktop notifications** and **Mouse support** moved there from
  Display, which is now only about how things look. Their settings in `config.toml`
  are unchanged.

### Fixed

- Deleting a message that another TideMail instance (or a sync) had already
  removed from the local cache no longer reports a failed cache update. The
  server delete succeeded, so there is nothing left to do.

## v1.10.1

### Fixed

- The contact manager no longer shows a note about a separate address book to
  people who are not using one.

## v1.10.0

### Added

- An account can set an **SMTP User** (`smtp_user`) that overrides its login for
  SMTP only, falling back to the account's login when blank. This lets a
  Microsoft 365 shared mailbox accessed by delegation keep its shared address
  for IMAP while authenticating SMTP as the account the credentials actually
  belong to. (#151)
- Use Read or click a Linux new-mail notification to open its first message in the reader.
  On Hyprland, the identified TideMail terminal comes forward across workspaces.
  Composers and dialogs remain intact; navigation waits until they close.
- On Linux, a notification for new mail offers **Mark Read**, **Delete**, and
  **Read** actions. Mark Read and Delete cover the whole batch; Read opens the
  first message, and dismissing ignores the notification. Delete keeps
  TideMail's normal six-second undo window.

- Always load remote images from a sender you trust: press `I` in the reading
  pane to load this message's images and add the sender to
  `[display] trusted_image_senders`; later messages from them load images on
  open, and `Ctrl+B` opens them with images straight away. Press `I` again to
  stop. Entries starting with `@` trust a whole domain; `I` on one sender of a
  trusted domain excludes just that address (a `!` entry). Trust is checked per
  message, so untrusted senders in the same view keep the blocked-by-default
  behaviour.

- Button-style links in HTML bodies (rendered as `[Confirm your email]`) are
  now OSC 8 terminal hyperlinks to the same destination as their LINKS entry,
  so terminals can open them with Ctrl+click. A label that wraps is linked on
  every line, and prose that only looks like a button is never linked.
  TideMail's own click handling is unchanged.
- Passwords, AI API keys, and OAuth refresh tokens are now actually saved to
  the macOS Keychain, via `security`, the same way Linux already uses
  `secret-tool`. Previously macOS had no working backend and every secret
  silently fell back to plaintext in `config.toml` despite the docs claiming
  Keychain support. (#130)
- **Settings → Advanced → View Logs** can copy the log to the clipboard (`c`)
  or save it to a file (`s`) through the same folder browser attachments save
  to, so you can pick the destination. Both are in chronological order (oldest
  first), the reverse of the pane's own display, with errors marked.
- Import a whole folder of contact files: in the contact import picker, the
  first row reads every `.vcf` file in the folder you are in (a vdirsyncer or
  Nextcloud address book is one folder of `.vcf` files). One unreadable file
  no longer stops the rest. (#125, #116)
- Configure additional From addresses on one account, choose them in compose,
  and keep the chosen address through drafts and queued retries, so iCloud+
  custom domains and other aliases can be sent from (#113).
- An account can use an `.html` file as its signature in the HTML part of sent
  mail (**HTML Signature** in the account form, `Alt+F` to browse); the text
  signature remains the plain-text part. Files that are not HTML, or that
  contain scripts, frames or forms, are refused when chosen and again at send.
- Page through the message list and the reading pane with `PgDn` / `PgUp` or
  `Shift+J` / `Shift+K`. In the sidebar and Accounts, `Shift+J` / `Shift+K`
  keep reordering.
- Search can limit a word to one header with `from:`, `to:`, `cc:` and `subject:`.
  `to:work@example.com` finds mail addressed to that address in To or Cc, which
  separates a shared inbox such as iCloud+ custom domains (#113). Operators
  combine with words and `#tags`.
- Search remembers the last 30 searches you keep with `Enter`. An empty search
  box lists them (`↑`/`↓`, `Enter` to run), `↑`/`↓` on typed text opens the list
  filtered by it, `Tab` completes from history and `Ctrl+D` forgets an entry.
  **Clear search history** is in the command palette.

### Changed

- When pending sends or archive/move/delete actions fail while quitting, the
  error now counts the failures, names up to three subjects, gives the first
  cause and says where they stand: unsent messages stay in the Outbox, and
  failed actions leave the messages unchanged in their folders. A message that
  was sent but whose cleanup failed is labelled as sent, so it is not retried.
  If the UI itself exits with an error, TideMail also prints what was still
  pending and what became of it. Thanks to @kgemici.

- Field help in Settings and the Account Manager stays muted and faint until
  its related control receives focus, making active guidance easier to pick out.

### Fixed

- The attachment file picker now follows symlinks: a link to a folder can be
  entered, and a link to a file shows its real size. Before, such links were
  listed as files and Enter tried to attach them. Thanks to @kgemici.
- Reject message UID zero in IMAP fetch, read/star, move, and delete operations;
  an unknown UID can no longer target the newest message. Invalid batches are
  rejected without modifying any messages.
- Headless mail commands now save rotated OAuth refresh tokens to the keychain,
  preventing later sign-in failures after `send` or `outbox process` refreshes
  credentials. Unavailable credential storage reports an authentication error.
- Attachment filenames decode MIME encoded words, including in cached mail, and
  preserve Unicode when saved without splitting UTF-8 characters during truncation.

- Editing an unconfirmed ("uncertain") delivery in the Outbox now asks first,
  the same way retrying one already did — it used to silently turn into a
  draft with no warning, which, if the first attempt actually reached the
  server, meant a duplicate send and the loss of the only record that an
  unconfirmed delivery existed. The transient status line after a send also
  no longer calls an uncertain delivery "failed" (the Outbox pane itself
  already said "unconfirmed"), which invited a needless retry and a
  duplicate if delivery had actually succeeded.
- The save-attachment picker no longer crashes when its starting folder cannot
  be read, such as a missing `~/Downloads`; it shows an error instead.
- Contact marks follow the contact, not its row position, so adding, editing or
  importing no longer leaves marks on different contacts, which `d` then deleted.
- Clicking, right-clicking or drag-selecting in the reading pane no longer leaves
  an unread message with a spinner that never finishes and is never marked read.
- On a server without IDLE, push accounts now fall back to checking every five
  minutes as documented, instead of silently waiting for the 30-minute safety
  poll.
- Saving Settings no longer blanks an open search; it is run again.
- Deleting or hiding a folder no longer leaves an empty message pane under the
  newly highlighted folder; that folder now loads.
- Deleting an account now also removes its drafts, their attachments and its
  queued outbox mail, which used to stay behind in the local database. The
  confirmation says what is removed. Rows that cannot be tied to exactly one
  account are kept rather than risk deleting another account's data.
- Inline images were blank inside tmux: the Kitty graphics escapes were sent
  raw and tmux dropped them. They are now wrapped in tmux's DCS passthrough
  (needs `allow-passthrough on`).
- The recent-searches list is correct again after you clear the search box (it
  no longer shows a leftover filtered subset), closes when deleting its last
  matching entry, and clicking an entry highlights it instead of selecting a
  hidden message.
- `y` copies a mouse-drag selection in the reader, like `ctrl+c`, instead of
  reporting "nothing to copy".
- Microsoft browser sign-in also listens on IPv6 loopback, so it works where
  `localhost` resolves to `::1` first.
- Quitting now exits with status 1 when a pending send or message action fails
  to flush, instead of 0, so scripts can tell a failed send from a clean exit.
- A message with a stored "plugin" classification correction no longer drops out
  of Needs You while keeping its Needs Reply badge.
- A status message is no longer wiped early by the clear timer of an earlier
  one, and an error no longer flashes away.
- A complete address in `to:`, `cc:` or `from:` now matches only that address.
  `to:work@example.com` no longer also finds `work@example.com.au` or
  `network-work@example.com`, as the guide already said.
- The command palette no longer offers reply, archive, move, delete and other
  message actions while Drafts is selected, where they acted on an unrelated
  cached message or did nothing.
- Opening a message's source, decoding PGP, or loading older mail no longer acts
  on stale cached UIDs after a folder was recreated on the server; it asks you to
  sync instead of showing the wrong message.
- Storing a synced message is now all-or-nothing with its search entry and
  attachments, so a failure part-way no longer leaves a message permanently
  missing attachments.
- A slow send, such as a large attachment, is no longer marked uncertain by
  another TideMail instance or `tidemail outbox process` after two minutes; the
  window is now 15 minutes.
- Mail keeps arriving after the computer resumes from suspend. TideMail now
  detects the wake, reconnects the push (IDLE) connections, and syncs at once,
  instead of waiting for a manual sync. (#129)
- Recipient suggestions for names containing a comma (such as "Doe, John") are
  inserted in quotes, so they no longer block sending, and a comma inside a
  quoted name no longer splits the recipient being typed.
- Importing contacts now says how many cards it skipped because they have no
  email address, instead of importing fewer contacts without a word. (#116)
- The contact import picker can show hidden files and folders with `.`, like
  the attachment picker. (#124)
- A read or unread change that never finished no longer leaves the message
  showing the working spinner forever and ignoring later toggles. After 45
  seconds TideMail releases it and says so. Pressing `x` on a message that is
  still saving now says so instead of doing nothing.
- TideMail would not start on Windows since v1.8.0: it exited with `error
  opening database: init db: SQL logic error: out of memory (1)`. The database
  path was handed to SQLite as `file://C:/...`, so SQLite took `C:` for a host
  name and refused to open it; it is now `file:///C:/...` (#109,
  thanks @OmiChrome).

## v1.9.1

### Added

- Select and copy text in the reading pane with the mouse. With Mouse support on,
  drag over text and press `Ctrl+C` to copy it; dragging past the top or bottom
  scrolls and extends the selection, and keyboard navigation clears it. Thanks to
  @jchristophm.

### Changed

- Opening and closing the compose window is faster: the dimmed background and
  modal overlays are cached instead of redrawn on every update. Thanks to
  @jchristophm.
- With Unread first or Unread only on, a message marked read when you open it
  now stays in its place while you read it. It moves to the read messages (or
  out of the Unread only list) when you leave the reader or open another
  message, and the cursor stays where it was, on the next unread message,
  instead of following the read message to the bottom of the list.

### Fixed

- Inline images now work inside Herdr. TideMail recognises Herdr from its environment,
  and the startup Kitty-graphics probe added in v1.9.0, which never actually sent its
  query on a real terminal, now works for other multiplexers too. Reported by
  @SteveMcGrath (#47).
- Quitting during a sync could hang forever on "Safely Quitting…". Sync all
  queues one fetch per folder on each account's connection, and quitting had to
  wait for every queued fetch to reconnect and run. Queued fetches now stop as
  soon as quitting starts, and the in-flight one is cut off by closing its
  socket rather than only expiring a deadline the IMAP library could reset.
- Forwarding with `f` dropped the original's attachments; only Forward from the
  command palette or the right-click menu kept them. The key now loads them the
  same way, from the message list or the reading pane.
- `keybindings.csv` listed `Ctrl+A` for attach file and `Ctrl+P` for paste in
  compose; the keys are `Alt+F` and `Ctrl+V`, as Help and the guide say.
- Replying to a sender whose name contains a comma (`Merk, Philipp <…>`) no
  longer fails with "invalid email: mail: missing '@' or angle-addr". Reply now
  quotes the name the way reply all does, and reply all keeps the whole name
  instead of dropping the part before the comma (#102).
- Claude grammar checks and summaries failed with every model Settings offered,
  because those names (`claude-sonnet-4`, `claude-haiku`, `claude-opus-4`) aren't
  API model IDs. Settings now offers `claude-haiku-5-5` (default),
  `claude-sonnet-5-5`, and `claude-opus-5-5`, and a saved old name maps to the
  model of the same tier, so no settings change is needed. **Test connection**
  now tries the selected model, Claude replies that open with a thinking block
  are read correctly, and a failed grammar check shows the reason (#103).

## v1.9.0

### Added

- Expandable conversations. With conversation grouping on (`g`), a conversation
  is one row marked `▸`; `Enter` expands it (`▾`) and shows its emails with muted
  tree connectors. Every row previews only its own email, and delete, archive,
  move, star and `Space` act on that email alone. `x` on a collapsed conversation
  marks every member read (or unread); marking mail read moves to the next one.
- Word wrapping and mouse support in the compose body. Text now wraps between
  words instead of mid-word (turn it off in **Settings → Editor → Wrap at word
  boundaries**, or `compose_word_wrap = false`); wrapping is visual only and never
  changes your message. With **Mouse support** on, click to place the caret, drag to
  select (dragging past the top or bottom scrolls), double-click to select a word,
  and use the wheel to scroll.
- Inline images inside terminal multiplexers such as Herdr. When the environment
  doesn't identify a Kitty-graphics terminal, TideMail asks the terminal at
  startup and uses Kitty graphics if it answers. `TIDEMAIL_IMAGE_PROTOCOL=kitty`
  or `none` still forces the choice.
- On Linux, the installer adds TideMail to your app launcher (icon and desktop
  entry under `~/.local/share`); it opens in your default terminal.
- **Settings → Display → Transparent background** (`transparent = true` under
  `[display]`) lets your terminal's background opacity show through the theme
  background. Selected rows, overlays and the other surfaces stay solid.

### Changed

- Every theme now has a solid background, the same color the theme picker shows.
  Terminals such as kitty apply their background opacity to any cell whose color
  equals the terminal's default background, and TideMail set that default to the
  theme's own background, so with opacity configured the whole app looked
  see-through. `vt52`'s background is now pure black, like `vt100`'s.
- Alert colors are now fixed color pairs: green (`#70C68E` fill, `#1A5E33` text)
  for OK, yellow (`#FCD05F` / `#AA7B18`) for warnings and red (`#DD6A6A` /
  `#8C1A22`) for failures. Status bar pills use each pair exactly on every theme,
  and errors in the status bar are now a red pill. Plain alert text uses the first
  color on dark themes and the second on light ones; for that text `vt100`, `vt52`
  and `match-omarchy` keep their own.
- Deleting a message hides it at once, like archive and move, and keeps it hidden
  through folder switches, searches and reloads during the six-second undo window
  and while the server works. A refused delete, or one the server never answers
  within 90 seconds, brings the message back with an error. The cursor stays on its
  message unless that message was removed, so deleting a selection made elsewhere
  no longer moves it. Mark-all-read is blocked while a read or
  delete is pending in the same mailbox.
  The pending state (`delete pending · ctrl+z undo`) of a delete, archive or move
  is one yellow status bar pill that drains like a fuel gauge over the undo window
  (the drained part swaps the two yellows; plain themes show the seconds left). While
  the server confirms, it reads `deleting ⠋` (or `archiving`/`moving`) with a spinner,
  then fades into the green confirmation, or into a red pill if the action failed.

### Fixed

- Gmail's temporary `NO System Error` reply to a move is treated as success when
  the message has left the source folder, and TideMail no longer sends the move a
  second time when it can't confirm that.
- On Gmail, a deleted message no longer lingers in All Mail, Sent Mail or labels
  (even after a restart) until those folders sync: its copies there are hidden
  while the delete is pending and removed from the cache once Gmail confirms.
- Search keeps the spaces you type between words; `E2E 0` used to search for
  `E2E0`.
- The folder path in the move, save-attachments and contact-import pickers stays
  on one line instead of wrapping.
- When a delete, archive or move fails and the message comes back, the cursor
  returns to it if you haven't moved, so a retry acts on the same message rather
  than the one that took its place.

## v1.8.0

### Added

- Find and replace in compose. `Ctrl+F` opens Find with live match highlights and
  a match count; `Ctrl+R` in the bar shows Replace. `Enter` in Find goes to the next
  match, `Alt+Enter` replaces all in one undo step, `Alt+C` toggles match case and
  `Alt+R` toggles regex (turn it on in **Settings → Editor → Advanced regex
  search**). In vim mode, `/`, `?`, `n` and `N` search.

### Changed

- Support links (Settings → Support, README, release notes and the repository
  Sponsor button) now point to GitHub Sponsors instead of Ko-fi.
- The compose footer is a fixed three rows. The recipients/message headings are
  gone, Esc is always first on the last row, the main shortcuts stay in place
  when focus moves, and vim mode shows vim keys instead of Ctrl shortcuts. The Find/Replace bar
  sits in the footer with its keys printed on each button.
- The sign/encrypt toggles stay visible when a long status message shows, and
  send errors stay visible while Find is open.

### Fixed

- Server-set status keywords such as `$HasNoAttachment` are no longer shown as
  message tags, and tag definitions saved for them by earlier versions are removed.
- Message-list navigation keeps the cursor within the viewport on very short
  terminals, and resize clamps the list offset for messages and drafts.
- Single-account compose starts in To and accepts typing immediately; multiple
  accounts still start at the sender picker.
- IMAP envelope subjects and address names decode legacy MIME charsets, including
  ISO-8859-1, Windows-1252, and Shift_JIS, with or without live update callbacks.
- Plain-text and Reddit body layout reserves its left inset before wrapping so
  full-width lines retain their final character.
- Adding an address that is already a contact, or importing a vCard without a
  name, keeps the contact's saved name instead of erasing it. A new name still
  replaces it, and editing a contact can still clear it.
- Snoozes and stop-waiting dismissals no longer miss, or get pruned at startup
  for, messages whose Message-ID has stray whitespace (tabs, line breaks) or
  non-ASCII capitals. TideMail now computes the message key one way everywhere.

- OAuth authentication requires TLS for IMAP and SMTP, including loopback hosts.
  Plaintext configurations fail before connecting or refreshing credentials;
  SMTP XOAUTH2 independently checks the actual TLS state before returning token
  bytes. SMTP port 465 continues to use implicit TLS.

- Account deletion removes its cached search-index rows in the same transaction
  as the account, preventing orphan FTS entries and unnecessary startup rebuilds.
- SQLite replacement connections retain foreign-key enforcement, the five-second
  busy timeout, and WAL settings through connection DSN initialization. Database
  filenames containing query/fragment punctuation are escaped correctly.

- Reject Unicode line/paragraph separators in link destinations so LINKS rows
  cannot activate a different URL from the one displayed. Labels stay single-line.
- Strip bare carriage returns from parsed and rendered mail while preserving
  CRLF line boundaries, preventing preformatted content from overwriting pane borders.

- Message deletion commits the tombstone, attachment removal, search-index cleanup,
  and message removal together; any failure rolls back all changes.
- Threaded Needs You dismiss/restore actions are atomic. Failed undo keeps its
  history for retry, and overlapping dismissal writes are serialized.

- Recover source cleanup on a fresh connection after malformed COPYUID, without
  repeating COPY; report partial moves if cleanup cannot be confirmed.
- Isolate OAuth refreshes by account and discard refreshes for forgotten credentials.
- Allow grammar-check cancellation with Esc, preserve editable text, and ignore late results.

- Drafts no longer route message actions to hidden IMAP rows. Autosaves are
  serialized, stale replies are ignored, and failed saves retain compose text.
- Remote moves evict source cache rows instead of retaining source UIDs in the
  destination. Filter deletes wait for server success and report failures.
- Mark-all-read updates server flags, including uncached mail, and persists badges.
- Incremental sync fetches bounded pages and continues without skipping backlog.
- Actionable links reject terminal controls in text and HTML destinations.
- Update the HTML parser dependency to address two reachable security issues.
- SMTP uploads have a ten-minute submission budget with bounded setup. Multipart
  messages use stable boundaries and omit a redundant nested MIME preamble.

- `Ctrl+Z` no longer cancels a scheduled send or one waiting to retry; it only
  takes back a send still in its undo delay.
- Reading, starring, moving and deleting refuse to act when the server has
  renumbered the mailbox since the last sync, instead of touching whichever
  message now holds that number.
- On servers without UIDPLUS, delete and move no longer expunge messages other
  clients marked deleted.
- Update downloads are no longer cut off by the 15-second request timeout; they
  fail only after 30 seconds without data. Leftover update files are cleaned up.
- Non-ASCII subjects and sender names are encoded properly when sending.
- Moving onto a very large draft no longer freezes TideMail for seconds. The
  Drafts preview shows the first 64 KB and says how much is hidden, and a
  draft's preview is reused until the draft changes.

## v1.7.1

### Added

- One friendly, one-time note about supporting TideMail appears after about a
  week of use. It never repeats, and **Settings → Display → Support reminder**
  (`support_reminder = false`) turns it off.
- README support section and badges, and a support line in release notes.
- Links in the reader show a readable label and their destination host, and a
  `!` warns when a link's text names a different site than the link goes to.
  Open-tracking pixel links are left out of the LINKS list.
- Press `Ctrl+B` to open an HTML message in your default browser. It uses the
  browser you configured, blocks remote content, and a second `Ctrl+B` reopens it
  with remote images. Exported files are pruned.

### Changed

- The theme picker (`T`) now comes from tideui, so TideMail and Tide share one
  implementation. Family grouping, `/` search, swatches and the live preview are
  unchanged for you.
- The theme collection is now 51 themes in 23 families. Shades of Purple was
  removed upstream, so a saved `shades-of-purple` falls back to the default theme.
- `Enter` and `o` open a link only after you deliberately select it, from the
  LINKS list or with the keyboard. Clicking the message body never opens a link.
- The status bar shows `N links` until you select one, then `link i/N`.

### Fixed

- Typing in the composer no longer lags.
- The Drafts list refreshes live while you compose.
- Scrolling up in the reader brings the message header back into view.

## v1.7.0

### Added

- Recognize Thunderbird/IMAP tags, map their names and colors per account, search
  by tag name or keyword, and add or remove tags online from the `e` editor.
  Thunderbird-compatible choices share the existing Category controls; selecting
  one saves its server tag, while Space toggles individual tags. Other tags and
  AI/JEV behavior stay unchanged. Optional Tag icons in Settings use colored
  tag-shaped glyphs with an ASCII fallback.
- Settings → Display can hide the Needs You and Waiting on Them rows from the sidebar.
- A new theme collection: 52 themes in 24 families, including every variant of Catppuccin, Tokyo Night, Rosé Pine, Gruvbox, Solarized, Nightfox, Kanagawa, Ayu and GitHub, plus Dracula, Nord, One Dark Pro, Everforest, Night Owl, Palenight, SynthWave '84, Shades of Purple, Oxocarbon and Cyberdream. Palettes are copied from each project's source; see [docs/themes.md](docs/themes.md) for sources and licenses. Saved theme names keep working.
- The theme picker (`T`) groups themes by family, searches with `/`, shows a color swatch for each, and previews the highlighted theme with a sample of selection, text, link, quote and status colors.
- Themes now supply link, quote, search-match, success, warning, tag and cursor colors, so those follow the theme.

### Changed

- `vt52` now uses a charcoal-black background instead of pure black.
- Quoted text uses its theme's quote color, a category tag without its own color follows the theme's tag color, and starred rows use the warning color.

### Fixed

- iCloud mailboxes no longer fail to sync with `expected (, got ")"`: TideMail no
  longer requests BODYSTRUCTURE, which iCloud sends in a form the IMAP parser
  rejected, so one message could block a whole mailbox (#62).
- Windows builds work again (tideui v0.3.1).

## v1.6.0

### Added

- Message templates: `F6` in compose opens a picker with built-in templates and
  your own files from the templates folder; `e` edits one, `n` saves the body
  as a new one, `tidemail templates list` and `tidemail send --template NAME`.
- A spell-check language setting (English, Spanish).
- Plugin reports can be copied (`c`), saved (`s`) or printed (`p`).
- An optional native password dialog (`Alt+P`) on the account form, through
  `zenity` or `kdialog`, with the terminal field as the fallback.
- A man page: `man tidemail`, or `tidemail man`.
- `Ctrl+O` shows a message's complete source, fetched from the server without
  marking it read; `c` copies it to the clipboard. Also in the command palette
  as "View message source". Thanks @jaytaph

### Fixed

- Inline images no longer sometimes print their raw data as text under the screen
  the first time they load: image uploads and screen redraws are now written to
  the terminal one at a time.

### Changed

- Forwards keep attachments, and replies and forwards quote the readable text
  of HTML mail.
- Sending PGP mail with a missing recipient key now says which address and how
  to fix it, and the guide, help and man page list the setup steps.
- Waiting on Them on a new install only counts mail you send after TideMail was
  first set up, so the first sync of old Sent mail doesn't fill the view.
  Existing installs keep their current waits.
- The compose footer shows `f6 templates` in every field, not only the body.

## v1.5.0

### Fixed

- Changing or clearing an address after server discovery now clears its inferred
  settings, so another address can be looked up in the same account form.
- Attachment headings and rows now paint the reading pane background, including
  on signed and encrypted messages.
- The account form's Signature box no longer shows the terminal's own background through
  the field, whether empty, typed in, or focused; its cursor now uses the accent colour like
  the other rows.
- The grammar check preview no longer runs off the bottom of the screen on a long email: it fits the
  terminal, keeps the accept/cancel hints in view, and scrolls with the arrow keys, `PgUp`/`PgDn`,
  and `Home`/`End`.

### Added

- Adding a Custom account can now look up its servers from the email address. The
  address is now the first row of the account form (**Email**, or **Email / login** on
  Custom) and new and edited accounts start there. Leaving it with an address (or pressing
  `Ctrl+L`) looks the domain up: RFC 6186 SRV records first, then MX records that show the
  domain is hosted by Google, Microsoft 365, iCloud or Yahoo (which switch the form to that
  provider), then the Mozilla autoconfig file the domain itself publishes over HTTPS, as
  cPanel hosts do. Only the user's own domain is asked; Thunderbird's shared database is
  not. Results only pre-fill the form; nothing connects or saves until you test or save.
- Plugins now receive the sender-check results the mail server recorded (SPF, DKIM and DMARC as
  pass/fail values, plus the server's spam flag) as an `auth` field in the message metadata, never the
  headers themselves. A new `suspicious` tag category (a warning color) is available to plugins.
- **Browse and install plugins from inside TideMail.** In Settings → Plugins (or the
  command palette's *Browse available plugins…*), press `b` to see the official plugins from
  the plugins repository; `i` installs, `u` updates, `x` removes. TideMail asks first and lists
  the plugin's permissions, downloads only from GitHub over HTTPS, checks the release's
  SHA-256, unpacks plain files only, and never runs the plugin while installing. The plugin
  list updates without a restart. The list is fetched only when you open it.
- **PGP through a plugin.** Plugins can now be granted two new permissions,
  `message_raw` (decrypt and verify mail you open) and `message_compose` (sign and
  encrypt mail you send), with matching `message.decode` and `message.prepare`
  methods in Plugin API v1. Press `D` on a PGP message to decrypt and verify it;
  the result is shown in the reading pane and kept in memory only. In compose,
  `Alt+S` signs and `Alt+E` encrypts (PGP/MIME; `F8`/`F9` also work where the terminal passes them on); the plugin runs before the message is
  queued, so the Outbox and the Sent copy hold the protected message, and any
  failure (no key for a recipient, cancelled passphrase) sends nothing. The
  `pgp` plugin in the plugins repository uses your own
  GnuPG keyring. Plugins also inherit `GNUPGHOME`, `DISPLAY`, `WAYLAND_DISPLAY`
  and `XDG_RUNTIME_DIR` now. An encrypted message says so in the reading pane (instead of
  "No message body.") and the key hints offer `D decrypt` while it is selected. The subject and
  headers of encrypted mail are not encrypted, `tidemail send` does not sign or encrypt, and attachments inside
  encrypted mail are not shown yet.

- Settings → Editor → **Spell check in compose** (off by default): misspelled words are underlined
  in the message body as you type, and `F7` steps through them with suggestions, skip, ignore, and
  add-to-dictionary. It is English-only, works offline with no AI provider, and never checks quoted
  or forwarded text. Your added words are saved in TideMail's database. The word you are typing is
  not underlined until you move on, names and domains of people you correspond with are accepted,
  and suggestions rank swapped letters, doubled letters, sound-alikes and everyday words first.
  Settings → Editor → **Personal dictionary** lists the words you added and lets you add or remove them.
- Experimental Windows builds (x86_64 and ARM64) are now attached to each release as zip files.
  In-app updates and keychain storage are not available on Windows yet; passwords are stored in
  the config file.

## v1.4.0

### Added

- Settings → Display: an opt-in **Mouse support** toggle (off by default) adds click-to-select
  for sidebar rows, message rows, and panes, and click-to-open for links in the reading pane, plus
  scroll-wheel scrolling over each pane, double-click to open a message (like `Enter`), right-click
  to select a row and open a context menu of just that row's actions (folder, account, or message),
  and click-the-search-row to resume editing a search.
  Leaving it off keeps the terminal's native click-drag text selection available, as before.
- An account's color now also tints its own messages in the Unified Inbox, Needs You, Waiting on
  Them, and Snoozed views, so accounts stay visually distinct even when a single mailbox pane
  (and its usual header/border accent) isn't selected.
- Settings → Changelog: read TideMail's release notes inside the app. The notes are bundled with
  the build, so they work offline and always match the installed version.
- Settings → About is now an animated "Ocean night" scene (twinkling stars, a crescent moon, a
  self-drawing TIDEMAIL wordmark, and rolling waves), and Settings → Support is an animated
  "Café" scene with the same Ko-fi Open/Copy link buttons. Plain (VT52) themes keep the original
  static pages.

### Security

- Updated `golang.org/x/net` to v0.55.0 and `goldmark` to v1.7.17, fixing known vulnerabilities in
  HTML parsing (used when finding unsubscribe links) and Markdown autolink rendering (used when
  composing).

## v1.3.1

### Added

- **CLI for shell scripts and AI agents**: `tidemail messages`, `draft`, `send`, and `outbox`
  share the client's configured accounts and durable queue. Cached inbox list/search/read,
  account and outbox metadata, Markdown and attachment support, and JSON output throughout.
  `tidemail cli` opens a guided command menu, and `tidemail send` without `--yes` walks through
  a step-by-step composer with an attachment browser, review, and undo. `install-skill` packages
  a portable agent skill for Codex, Claude, Pi, and Hermes; capabilities and an
  invocation-approval step separate reading, drafting, and sending. See the
  [CLI reference](docs/cli.md).
- **Settings → CLI**: switches for quitting after a send or draft, skipping the review step
  (drafts, or sends with an undo countdown), and a default for the wizard's signature choice.
  Scripted, JSON, and agent runs ignore all three.
- `Up`/`Down` step through compose's From, To, Cc, Bcc, and Subject fields like
  `Tab`/`Shift+Tab`, without wrapping from the top row into the body. The recipient suggestion
  dropdown and the body editor keep their own Up/Down handling.

### Fixed

- `outbox process` now marks queued entries whose account is no longer configured as failed
  instead of reporting them on every run. Unknown `messages`/`accounts`/`outbox` subcommands
  name the supported ones and point to `messages search`.
- Gmail's standard folders (Sent Mail, Drafts, and others) stay visible under their unselectable
  server containers instead of disappearing from the sidebar.

## v1.3.0

### Fixed

- The update checker's state (last check time, dismissed version) is kept in the database instead of
  `config.toml`, so a config file kept in a dotfiles repo no longer changes on every update check.
  Values from an older config are carried over once.

## v1.2.0

### Added

- Folders are now a tree in the sidebar: nested folders (`Work/Projects`) collapse and expand
  (`Enter`, `Space`, `←`/`→`), the choice is remembered, and a collapsed folder shows the unread
  count of everything inside it.
- Manage folders from the sidebar: `n` creates a folder or subfolder, `r` renames (subfolders come
  along), `d` deletes after a confirmation that names the subfolders that go with it. The Inbox and
  system folders are protected. `H` hides a folder from TideMail's sidebar only, "Show hidden
  folders" in the command palette lists them again, and `Shift+K` / `Shift+J` walk a folder up or down the
  tree: reorder siblings, move it into an open folder, or out of its parent. `>` nests it under the
  folder above even when that folder is empty, and `<` moves it back out.
  All are also in the command palette. A second folder rename, move or delete is refused until the
  first finishes, so a fast repeat keypress can't fail with "Unknown source folder". Deleting a folder that contains a
  system folder is refused, a rename or move whose subfolders would clash with existing folders is
  refused before it reaches the server, and hiding hidden folders clears the list of a folder that
  just disappeared.
- Reply all (`Ctrl+R`, or "Reply all" in the command palette): To is the sender or Reply-To,
  Cc is the other recipients minus your own addresses. Replies now also carry the full
  `References` chain.

### Fixed

- Renaming or moving a folder whose name has non-ASCII characters (`Café`) now carries its
  subfolders and their hide/order settings along. Settings follow the account's own folder
  delimiter, a stale setting left at the new name can no longer abort the rename, and settings of
  folders removed on the server are cleaned up.
- Creating a folder is held back while a folder rename, move or delete is still running.
- A timer tick that was already pending no longer fetches a manual-only account.
- A folder rename remains visible if saving its new order fails afterward. TideMail reports the
  order error without reverting the completed rename in the sidebar.
- `fetch.log` is rotated to `fetch.log.1` once it passes 5 MB instead of growing forever.
- If a folder rename or move succeeds on the server but TideMail can't record it locally, it now says
  so and re-lists the folders instead of just reporting a failure.
- Plugin secrets shorter than 6 characters are refused when saved, because error text from a
  plugin is scrubbed of secret values and shorter ones could not be masked. Older shorter secrets
  no longer reach plugin processes: they appear unset and must be re-entered.
- Manual-only accounts (`sync_minutes = -1`) no longer fetch their inbox at launch; they still list
  their folders once so the folder tree stays current.
- The sidebar highlight stays on its folder when folders are added, removed or hidden above it, and
  the reading pane clears when the open folder is removed.
- Outgoing mail is built with CRLF line endings, so the copy saved to Sent matches the bytes sent
  on the wire.
- The Needs You count in the sidebar updates immediately when you delete, archive or move a message.
- Servers with a flat folder namespace (no hierarchy delimiter) are no longer treated as having a
  NUL delimiter.
- The note about the status bar at the top of help is now a titled, wrapped section instead of two
  clipped lines.
- Long To/CC/BCC lines in compose scroll sideways to follow the cursor instead of running off the
  edge of the field.
- Text files attached to a message (parts marked as attachments) are now shown as attachments
  instead of being mistaken for the message body.

## v1.1.1

### Added

- Press `e` in the message list or reading pane to edit a message's tags and
  classification. The command palette also offers **Edit tags / Correct classification**.
- Show inline images in Rio through its Kitty Unicode-placeholder support.

### Fixed

- foot now uses labelled text placeholders for images. foot supports Sixel, but
  TideMail's inline renderer requires Kitty Unicode placeholders.

## v1.1.0

**Release highlights:** experimental plugins can classify mail from message
metadata, add local tags, and build reports without receiving message bodies.
New Needs You, Waiting on Them, and Snoozed views help track what needs action.

### Added

- **NEW - Experimental plugin support. FINALLY** Install trusted plugins, run one on a
  message, a selection, or the current list, and inspect a plain-language
  result card. Opt in to automatic processing of newly arrived unread mail;
  plugin settings live in Settings → Plugins, with secrets in the system
  keychain. Plugins receive header-level metadata, never message bodies.
- **Local annotations and attention views.** Plugin tags appear in message
  rows and feed Needs You. Waiting on Them finds conversations awaiting a
  reply without a plugin. Snooze hides messages or conversations until a
  chosen time; dismiss and stop-waiting controls let you clear each view
  without changing mail on the server.
- **Classification controls.** Correct a plugin's needs-reply, urgency,
  importance, or category decision locally; corrections survive plugin
  reruns. Search for tags with `#tag`, and choose tag styles and colors in
  Settings → Display → Appearance.
- **Plugin reports.** Plugins with the appropriate permissions can ask
  TideMail read-only questions about cached mail and show totals, tables,
  charts, and heatmaps in the current theme. The Plugin API v1 documentation,
  examples, and `plugin scaffold`, `validate`, and `test` commands are
  available for plugin authors.
- **Support page and batch mark-read action.** Settings → Support offers
  TideMail's Ko-fi link, and selected messages can be marked read together.

### Fixed

- Table code blocks and image labels use the reading pane background.
- About-page links stay visible at the bottom of shorter Settings panes.

## v1.0.28

**Release highlights:** images in HTML mail now render inline in the reading
pane on Ghostty and Kitty, sized to fit without distortion and loaded in
the background so moving through the list stays quick. Remote images stay
blocked until you press `i`. Receipts keep their item and price columns, and
newsletter cards stay together with a rule between them.

### Added

- Receipt tables retain item/price columns and merged-cell totals, including
  simple receipts without semantic headers. Amounts align on the right; narrow
  panes switch automatically to labelled records or label/value pairs.
- Newsletter cards stay together. Each card's image, heading, description, and
  button render as one block, and a thin rule separates neighbouring cards.
  Side-by-side cards stack left to right, then top to bottom. Quoted and
  forwarded mail is left as is.
- Add an Auto/Off image selector under Settings → Display → Reading, with
  terminal capability information. Saving applies the preference immediately.

- **Real inline images in the reading pane.** On terminals with Kitty graphics
  support (Ghostty, Kitty), images embedded in HTML mail — CID
  parts, inline `data:` URIs, and content-location references — are now decoded
  and drawn as raster images inside the reading pane, scaled to the pane width,
  aspect-ratio preserved, and scrolling/clipping/reflowing with the document.
  Remote images stay blocked until the reader presses `i` in the content pane,
  which loads them for the current message (or the whole conversation in
  threaded view). `[display] images = "off"` forces text placeholders
  everywhere.

  *Architecture*: a new `internal/richmail` package owns image parsing,
  resolution (CID/data/remote), decode limits, layout, and the URL/SSRF policy;
  `internal/termimage` owns terminal capability detection and the Kitty Unicode
  placeholder backend; `internal/ui/rich_images.go` wires them into the existing
  HTML pipeline. Images render by emitting Kitty Unicode placeholder cells into
  the text, so the viewport moves them like ordinary document text rather than
  fighting Bubble Tea for cursor control. The historic `[image: alt]`
  placeholders remain the fallback and are unchanged on unsupported terminals.
  MIME parsing now preserves `Content-ID`, `Content-Disposition`,
  `Content-Location`, and inline status (`attachments` gains four
  backwards-compatible columns). Remote fetches have a timeout, redirect cap,
  byte cap, content-type validation, and reject loopback/private/link-local
  hosts at both URL-parse and dial time. Decoded images are bounded by bytes,
  dimensions, and pixel count, and are cached per message. An image-heavy
  message is no longer mistaken for an empty HTML body.

  *Known limitations*: animated GIFs show only the first frame; side-by-side
  table-cell image rows stack vertically rather than forming a two-column grid;
  foot and WezTerm do not display inline images.

### Fixed

- Inline images honour the sender's height as well as width, fitting inside
  both without distortion, and are re-laid out when the terminal font size
  changes instead of keeping placements sized for the old cells.
- Moving through the message list no longer stalls on messages with loaded
  images. Images upload in the background once the cursor settles, and
  recently shown images stay in the terminal (up to 48 images or 64 MiB of
  pixels), so returning to a message is instant. TideMail removes its images
  from the terminal on exit.
- MIME image parts now have a byte and entry cache budget, and clearing a
  terminal image also releases its stored pixel data.
- Remote images reuse decoded pixels after download-cache eviction. If both
  copies have been evicted, the reader offers `i` to reload instead of staying
  on a loading placeholder without an active fetch.
- Absolute Content-Location references resolve from embedded MIME parts before
  considering a remote download, including when `i` is pressed.
- **WezTerm inline images are currently unsupported.** Use text placeholders
  automatically: basic Kitty graphics support does not provide the Unicode
  placeholders and virtual placements TideMail requires. Email text and
  attachment saving still work.
- A malformed private-use marker sequence (adjacent `U+E000`/`U+E001`) in a
  message body can no longer panic the renderer.
- Pressing `i` in a threaded conversation now loads remote images for every
  message in the thread, not just the representative one, so each reply's
  images appear.
- Inline images that cannot be drawn — no graphics terminal, `images = "off"`,
  plain UI, or a decode failure — stay in the attachment list and remain
  saveable. Images that *are* drawn inline are hidden from the displayed list
  but still included when saving attachments.
- Remote image data is now evicted under a bounded byte/entry budget instead of
  being retained for the life of the process.

## v1.0.27

### Added

- **TideMail has an icon.** A white envelope inside a curling blue wave on a
  rounded tile, saved as a 1024×1024 PNG with a transparent background
  (`images/tidemail-icon.png`). It heads the README, and a new desktop entry
  (`packaging/linux/tidemail.desktop`) uses it, so TideMail can appear in app
  launchers. The `tidemail-bin` AUR package installs both, starting with the
  first release that includes them. The guide shows how to install them by hand.

### Fixed

- **Background updates no longer close the window you are working in.** When a
  sync or reload left the message view empty, the cleanup that followed also
  closed whatever window was open, so an account form you were halfway through
  could vanish the moment a notification appeared, taking what you had typed
  with it. Only the in-message search bar is closed now. (#29)
- **The account manager scrolls to the account you select.** With more
  accounts than fit in the window (about eight on a typical screen), moving
  down past the last visible one left the selection off screen, so the rest
  could not be reached to edit, delete, reorder or make default. The list now
  scrolls to keep the selected account in view. (#28)
- **Settings uses the room a wide terminal gives it.** The Settings window was
  capped at 62 columns however wide the terminal was, which left each control
  about 17 columns: theme names, the View Logs hint and other values were cut
  off with `…`, and changing the font size or display scaling did not help. It
  now grows with the terminal, up to 96 columns, so they fit on one line. Small
  terminals keep the same size as before. (#30)

## v1.0.26

## v1.0.25

## v1.0.24

## v1.0.23

### Fixed

- **A multi-line signature arrives with its lines intact.** The plain-text part
  was always correct, but the HTML part ran the signature through the Markdown
  renderer along with the message body, and Markdown folds consecutive lines into
  one paragraph — so anyone whose mail client prefers HTML, which is most of
  them, saw the whole signature run together on one line. It is now rendered as
  its own block, with the `-- ` delimiter and a break between each line, spaced
  to match the single blank line the plain-text part has.

## v1.0.22

### Changed

- **The signature field takes real lines now.** It was a single-line box that
  made you type a literal `\n` where you wanted a line break — a convention to
  learn, and an awkward key to reach on a Nordic keyboard. It is a four-line box:
  `Enter` starts a line, arrow keys walk them and step to the next field at the
  top and bottom, `Tab` moves on from anywhere, and `Ctrl+S` still saves. Existing
  signatures appear as the lines they already were.

### Fixed

- **Upgrading no longer duplicates every account.** A TideMail older than
  v1.0.20 does not know about stable account IDs, so saving its settings strips
  them from `config.toml` — which an instance left running across an upgrade will
  do on its next save. The newer build then saw a config it did not recognise and
  imported the whole account list again, once per restart. It now reconnects the
  existing rows instead, keeping their cached mail, and only creates an account
  when there is genuinely nothing to reconnect to.
- **Adding an account after editing one no longer inherits its signature** or
  refresh interval; the form was not clearing either.

## v1.0.21

### Fixed

- **An AUR install is now told how to update itself.** TideMail correctly
  refuses to overwrite a package-managed binary, but the command it offered in
  Settings → Updates was `sudo pacman -Syu tidemail-bin`, which fails with
  "target not found" — pacman cannot update a package it did not install from a
  sync repo. It now offers your AUR helper (`yay -S tidemail-bin`, or paru,
  pikaur or trizen), falling back to a `makepkg` line from the AUR when no
  helper is installed. The README said the same wrong thing and has been
  corrected.
- **`U` now works whatever way TideMail was installed.** It used to be hidden
  from the status bar for a package-managed install, and pressing it did
  nothing, so the only route to an update was buried in Settings. The status bar
  now offers `U update` for everyone: it installs in place where it can, and
  otherwise opens a window explaining why it cannot, showing the command to run
  with `C` to copy it. The update windows share one layout now, so they wrap
  properly in a narrow terminal, and the "install target is not writable" window
  can have its command copied too.

## v1.0.20

### Fixed

- **Multiple accounts keep their own settings and credentials.** Accounts now
  have stable internal IDs instead of using their editable display names as a
  join key. Adding, renaming, or deleting an account cannot overwrite a peer,
  attach a mailbox to the wrong server, or clear another account's keychain
  entry. Existing configurations are backed up and migrated automatically.
  Missing account settings now stop affected actions with a useful status
  message, malformed configs name the file to repair, and account database
  updates run asynchronously without blocking the interface.

## v1.0.19

### Fixed

- **`match-omarchy` now applies and follows the real desktop palette.** TideMail
  previously set the terminal's default foreground and background from a
  Catppuccin placeholder, then loaded the Omarchy palette only for styled UI
  elements. Unstyled message text could therefore keep the wrong colors until
  the desktop theme changed. Live following could also stop after switching
  away from and back to `match-omarchy`; each selection now starts a fresh,
  stale-tick-safe watcher. Omarchy's explicit selection color is honored too.
- **The Sent folder now fills in.** Opening any folder other than the inbox
  fetches it — previously only inboxes were ever synced, so Sent, Archive and
  every label stayed empty no matter how long you waited. Resting on a stale
  folder refreshes it silently after a short pause; superseded refreshes are
  cancelled so scrolling stays responsive. `Enter` fetches a folder immediately.
  Background syncs — timers, push nudges, the startup sweep and this resting
  refresh — no longer flash `syncing...` on the status line; only a sync you
  start yourself (`s`, `F`, `Enter`, or the commands) shows progress.
- **Mail you send is saved to the server's Sent folder.** TideMail delivered
  over SMTP but never filed a copy, so on a custom domain nothing you sent
  appeared in Sent at all. Gmail is left alone, since it files submitted mail
  itself and a second copy would show everything twice.
- **A first fetch of a large folder no longer fails.** Asking for a hundred
  whole messages at once made Gmail drop the connection partway through Sent,
  where attachments accumulate. Folders outside the inbox now start with a
  smaller page and fill in the rest as you scroll.
- **A sync key that cannot act now says why** instead of doing nothing, and the
  message list advertises `s sync`.

## v1.0.18

## v1.0.17

### Added

- **`Enter` opens the link on the focus line.** In the reading pane `Enter` now
  does what `o` does — open the focused line's link, falling back to the
  selected content link. Reddit digest post titles are openable too, alongside
  their `[Read post]` action, so a post opens from wherever the highlight sits.

- **Scrolling through drafts shows the draft.** Moving the cursor in the Drafts
  folder now renders the draft under it — subject, recipients, when it was last
  saved, the body, and any attachments — instead of leaving the reading pane on
  whatever was there before.

- **TideMail is on the AUR.** Arch users can install `tidemail-bin` with
  `paru -S tidemail-bin`, which packages the official release binary so Gmail
  sign-in works without registering a Google app. Updates arrive through
  `pacman -Syu`.

### Fixed

- **A package-managed install no longer self-updates into a second copy.** When
  TideMail is installed by a package manager (the AUR's `tidemail-bin`, a `.deb`,
  an `.rpm`), it can no longer write an update beside the packaged binary — that
  left a stale copy in `~/.local/bin` shadowing the real one while `pacman`
  reported everything up to date. Settings now shows your package manager's
  upgrade command instead.

### enjoy -allie

## v1.0.16

### Added

- **Automatic Gmail sign-in.** Adding a Gmail account now opens Google's consent
  page in your browser and completes the OAuth exchange on its own, instead of
  making you copy a URL and paste a code back. `Ctrl+P` still switches to the
  manual URL-and-paste flow, `Ctrl+O` retries after a timeout or a denial, and
  `Esc` cancels; if no browser can be opened, the sign-in URL is shown to open
  yourself.
- **Scheduled send.** Composed mail can be held and delivered later from a
  picker offering presets such as "In one hour" alongside a custom date and time
  chosen on a calendar.
- **An arrow marks the current message row**, so the focused message stays
  obvious when a row's colours are hard to tell apart.

### Fixed

- **New mail no longer scrolls out of view at the top of the list.** When the
  message list was already scrolled to the top, mail arriving above the focused
  row pushed the view down with it, so the new message landed just off the top
  edge and was never seen. The list now stays at the top in that case and the
  arrival is visible; the selection stays on the message it was on. Scrolled
  anywhere else in the list, the focused row still holds its screen line.
- **OAuth tokens survive a failed write.** A refresh token that could not be
  written to the account store was previously left only in memory, so the next
  run silently fell back to re-authenticating. The write is now retried before
  the token is used or refreshed again, and a persistence failure surfaces as an
  error instead of passing quietly.

## v1.0.15

### Added

- **Toggleable pane header bars.** The title-and-shortcut row above each pane can
  now be turned off at **Settings → Display → Pane header bars**
  (`display.show_pane_headers` in `config.toml`, on by default). When off, those
  rows disappear to give content more room and the focused pane's title and
  shortcuts move to the bottom status line; global message search still gets a
  dedicated row above the message list while active.
- **`--disable-google-oauth` preview flag.** A runtime-only override that clears
  the app-level Google OAuth client, so the account manager renders the Gmail
  App Password form that a user without a configured client sees. It never
  rewrites saved credentials, and an existing Gmail OAuth account keeps using
  OAuth. Outlook is untouched. See `docs/flags.md`.

### Fixed

- **HTML email bodies no longer lose legitimate content.** The old noise
  stripper was aggressive enough to drop real body sections, long messages, and
  the inner text of tables and quoted replies. Rendering now runs a conservative
  DOM normalisation that removes only what is genuinely hidden (`display:none`,
  `font-size:0` text with no visible descendants, `hidden` / `aria-hidden`
  nodes), tracking pixels, and non-content elements (`script`, `style`, `head`,
  form controls), while preserving document structure, table and quote text, and
  message ordering at every width.
- **Deleting several emails in a row no longer scrolls the list back to the
  top.** The mailbox reload that follows a delete (and a background sync) now
  keeps the focused row on the same screen line, shifting the scroll offset with
  it, instead of resetting to the first message.

## v1.0.14

### Added

- **`match-omarchy` theme.** For [Omarchy](https://omarchy.org) users, a theme
  that follows the current Omarchy desktop theme: it reads the live palette from
  `omarchy-theme-color` (falling back to
  `~/.local/state/omarchy/current/theme/colors.toml`), remaps it onto TideMail's
  theme, and contrast-corrects every colour to the same WCAG-style bar as the
  built-in themes. Works for light and dark Omarchy themes, and repaints within
  a couple of seconds when you switch your desktop theme — no restart. Falls
  back to `catppuccin-mocha` when Omarchy isn't present. Pick it with `T` or at
  **Settings → Display → Theme**.

### Changed

- **The stock theme palettes now come from the shared
  [`tideui`](https://github.com/allisonhere/tideui) toolkit** rather than a
  local copy (`ui.Theme` is now an alias of `tideui.Theme`), so an upstream
  palette fix reaches TideMail on a version bump. No visible change — the 17
  shared palettes were verified byte-identical; vt52/vt100 keep TideMail's
  contrast-tuned accents. See `docs/tideui-migration.md`.

### Fixed

- **The `T` theme picker no longer spills past its border on a short
  terminal.** The list now scrolls a fixed-height window that keeps the
  selected row and the footer hints inside the frame.
- **On the vt52 theme, every modal now carries its title flush in the top
  border** (`+- tidemail · <title> --+`) instead of as a separate row below it,
  matching the other themes.

## v1.0.13

No code changes — the `v1.0.13` tag re-points at the `v1.0.12` commit to correct
release metadata.

## v1.0.12

### Added

- **An outbox.** Press `O` to open it and inspect every outgoing message by
  state — queued, sending, failed, sent, or uncertain. `r` retries a failed
  message; `e` pulls an unsent one back into compose. The queue is persisted, so
  failed and pending deliveries survive a restart.
- **Automatic send retries.** A failed delivery is retried after one minute, up
  to `display.send_max_attempts` total tries (default `3`; set it to `1` to
  disable retries) — adjustable at **Settings → Editor**. A delivery interrupted
  mid-send is marked *uncertain* rather than blindly retried, since the server
  may already have accepted it; check Sent mail before retrying those by hand.

## v1.0.11

### Fixed

- **Emoji in a subject no longer corrupts the content-pane title on repaint.**
  Content and thread titles now get the same emoji-grapheme stripping the
  message list already uses, and that stripper also catches `✌` (U+270C) and `‼`
  (U+203C) — bare text-default symbols that some terminals draw as width-1 emoji,
  slipping past the width-based check.
- **The installer now removes a stale binary anywhere on `PATH`, not just the
  first match.** `install.sh` canonicalises each `PATH` directory before
  comparing (so a symlink, `..`, or trailing slash can't hide a stale copy or
  endanger the fresh one), walks the whole `PATH` removing writable stale copies
  before and after the install dir, uses `sudo rm` for a copy in a non-writable
  dir (works under `curl … | sh`), and warns about any shadowed copy it still
  can't remove instead of staying silent.

## v1.0.10

### Added

- **Modal overlays now cast a soft drop shadow.** Confirm dialogs, the compose
  window, the theme and account pickers, and every other overlay get a
  contrast-aware shadow blended into whatever is behind them — a real
  alpha-blend of the underlying cells, not a flat cutout, so it reads on both
  light and dark themes. On by default; toggle it at **Settings → Display →
  Modal drop shadow** (`display.shadow` in `config.toml`).

## v1.0.9

### Fixed

- **A locked or unreachable system keychain no longer silently breaks stored
  accounts.** "Is `secret-tool` installed?" is not the same as "can it read a
  secret" — a locked gnome-keyring `login` collection (common on a box that has
  only had SSH sessions since boot) let every stored password/token come back
  empty, and the account then failed with a cryptic *"NO Empty username or
  password"* or a misleading *"sign-in expired"*. TideMail now probes the
  keychain with a bounded round-trip at startup; when it isn't usable it falls
  back to the plaintext `config.toml` (no secrets are moved into or blanked from
  the file), and shows one clear message: *system keychain unavailable — saved
  passwords couldn't be loaded; unlock your login keychain, or re-enter with M*.
  Every `secret-tool` call is now time-limited so a hung prompter can't freeze
  startup.

## v1.0.8

### Fixed

- **v1.0.7's auth-method migration could mis-stamp an OAuth account as
  `password`** — e.g. if the keychain was momentarily unavailable during that
  load, or the token was only in `config.toml`. The account then tried IMAP
  LOGIN with an empty password ("NO Empty username or password"). The migration
  now runs on every load and self-heals: an OAuth-capable account with a refresh
  token (in the keychain *or* the config) and no password anywhere is treated as
  OAuth regardless of a previous wrong stamp. A genuine app-password account
  always has a password, so it is still never promoted. `stripSecrets` also no
  longer wipes a token off an account it believes is password-only, so a wrong
  classification is recoverable rather than destructive.

## v1.0.7

**Release highlights:** fixes a v1.0.6 regression where an app-password account
could be silently switched to OAuth.

### Fixed

- **An app-password account is no longer flipped onto OAuth.** v1.0.6 decided
  "this account uses OAuth" from the presence of a refresh token alone, so a
  leftover keychain entry (from an earlier build, an aborted sign-in, or a
  deleted-then-re-added account), or a stray arrow key on the account form's
  Provider row, could route a working app-password account through XOAUTH2 and
  break sync. The auth method is now an explicit, persisted per-account setting
  (`auth_method = "password" | "oauth2"` in `config.toml`); OAuth is opt-in via
  the `‹ ›` selector or a completed `Ctrl+O` sign-in. Existing accounts are
  migrated on load — an account keeps OAuth only if it has a keychain token and
  no password anywhere. New Gmail accounts default to App password (Outlook,
  which has no password option, still defaults to OAuth). Deleting an account
  now also clears its keychain secrets.

## v1.0.6

**Release highlights:** Gmail and Outlook can now sign in with OAuth instead of
an app password, plus two compose-form rendering fixes.

### Added

- **OAuth sign-in for Gmail and Outlook.** The account form's Gmail/Outlook
  **Auth** row is a `‹ ›` selector (App password ⇄ OAuth); the guidance shows
  only while that row or its sub-controls are focused. Gmail is bring-your-own
  client (`TIDEMAIL_GOOGLE_CLIENT_ID` / `_SECRET`) with a device-code flow;
  Outlook uses Thunderbird's shared public client by default (paste-back flow)
  or a custom `TIDEMAIL_MS_CLIENT_ID` (device-code). The **Outlook** provider
  covers Outlook.com, Hotmail, and Microsoft 365 / Exchange Online. Both
  authenticate IMAP and SMTP with XOAUTH2; the refresh token is stored in the
  keychain and rotation-persisted. Revoked tokens surface a "press M to
  re-authenticate" hint. (On-premises Exchange is unchanged — use the Custom
  provider with a password.)

### Fixed

- **Installing to `~/.local/bin` now handles stale earlier binaries.** The
  installer removes writable older `tidemail` binaries that appear earlier on
  `PATH`, and both the installer and in-app updater show the cleanup command
  when a privileged old binary would still run first.
- **Compose: the sender (From) row lines up with the recipient fields.** It now
  reads as its own control — a vertical chevron, the shared value column, and a
  spacer below it — instead of sitting a column out from To / CC / BCC.
- **Compose: empty To / CC / BCC / Subject fields no longer leak the terminal
  background.** The placeholder padding on an unfocused empty field is styled
  like the rest of the row.

## v1.0.5

**Release highlights:** installs now land in the user-local bin path by default,
the in-app updater has a progress popup with restart handoff, and link cleanup
handles another bit of Reddit tracking noise.

### Added

- **The in-app updater now shows install progress.** Update installs keep the
  popup open with a progress bar, then offer a restart action once the new binary
  is ready.

### Changed

- **The release installer now defaults to `~/.local/bin`.** It no longer asks for
  `sudo` just because `/usr/local/bin` is not writable.
- **The self-updater falls back to the user-local install path.** When the
  current binary directory is not writable, TideMail installs the update at
  `~/.local/bin/tidemail` and shows the manual command if automatic replacement
  is not possible.

### Fixed

- **The installer verifies staged binaries before replacing an existing
  install.** Failed downloads, bad archives, or broken staged binaries leave the
  current `tidemail` binary untouched and remove temporary install files.
- **SMTP reconnects no longer hang on stale post-suspend sessions.** SMTP
  commands now use deadlines so dead connections fail and reconnect instead of
  blocking indefinitely.
- **Reddit links drop trailing tracking fragments like `[Read/` and `V`.** The
  Links view no longer opens malformed Reddit URLs caused by leftover email CTA
  text at the end of the extracted URL.

## v1.0.4

**Release highlights:** noisy HTML emails are easier to read in the terminal:
Reddit digests render as compact post summaries, newsletter-style templates shed
more boilerplate, and tracking redirects resolve to cleaner actionable links.

### Fixed

- **Reddit digest emails now render as compact terminal-native post summaries.**
  TideMail extracts the subreddit, author, age, post title, excerpt, vote/comment
  counts, and read action instead of showing the raw email-template scaffolding.
- **Noisy newsletter-style HTML gets a cleaner fallback view.** Bulky table-heavy
  templates with preheaders, spacer cells, and footer boilerplate now prefer
  meaningful article text and CTA labels when the extractor can do so
  confidently.
- **Actionable links are cleaner for tracked email links.** Reddit click wrappers
  and common redirect parameters such as `url=`, `u=`, `target=`, and `redirect=`
  are normalized so the Links list points at the real destination when possible.

## v1.0.3

**Release highlights:** you can always tell which pane you're in now — a full
colored border wraps the active pane, the current row actually stands out
instead of a faint tint, and pane corners are yours to round off in Settings.

### Added

- **Folders are created for AI move filters.** A rule that moves mail to a folder
  that does not exist yet now creates it, inside the account's own personal
  namespace rather than at the server root.
- **Pane corners are a Display setting.** Pick square (the original look) or
  round, right below Layout density in Settings → Display.

### Fixed

- **Filter rules run against their own scope**, not whatever the sidebar happened
  to have selected, so running a rule from the manager no longer depends on the
  current view.
- **Filter operation failures are handled atomically** — a failed toggle, delete,
  or reorder surfaces its error and leaves the rule list untouched instead of
  half-applied.
- **Full-row message selection highlight** now covers the whole row.
- **Starred rows keep their background continuity** when selected.

### Changed

- **Every pane always shows a full 4-sided border**, not just a single dim
  edge — or none at all, for the Content pane. The focused pane now lights up
  in the theme's accent color on all four sides while the other two stay
  dim, the same treatment you'd get from a tmux or Vim split, and nothing
  resizes as you `Tab` between panes.
- **The focused-pane border and the current selection highlight now guarantee
  real contrast** instead of a fixed color shift that went nearly invisible
  on several themes. Both are checked against a contrast floor (7:1 for the
  pane border, 3:1 for the selection background) and verified automatically
  across all 19 built-in themes.
- **The Go module path is now `github.com/allisonhere/tidemail`.** It previously
  declared `github.com/allisonhere/tide`, which belongs to a separate published
  project, so `go install github.com/allisonhere/tide@latest` fetched the wrong
  program. Internal-only change; no effect on the binary or on installs via
  `install.sh` or GitHub Releases.
- `STATUS.md` rewritten to describe the current system; the June 2026 review docs
  moved to `docs/archive/`.

## v1.0.2

**Release highlights:** mail history goes back further than the first 100
messages, search matches as you type, and `sync_minutes = 0` now means push
instead of nothing.

### Added

- **Older mail loads on demand.** The first sync of a mailbox only caches the
  100 most recent messages, and nothing ever reached past that — the archive
  simply ended, and because search only covers cached mail, it quietly limited
  search too. Moving down past the last message now pulls the next 100 from the
  server, repeatedly, until the mailbox is fully paged back.

### Fixed

- **Search matches partial words.** Search runs on every keystroke, but only
  whole tokens matched, so results vanished mid-word and reappeared once the
  word was finished. The final term is now a prefix match.
- **Search combined with the unread-only toggle no longer hides results.**
  Together they fell through to a subject-only substring filter applied on top
  of the full-text results, dropping every message that matched on sender or
  body.

### Changed

- **`sync_minutes = 0` is now push, not off.** An account set to `0` previously
  got neither polling nor IMAP IDLE, so it refreshed only on launch or a manual
  `s` — with nothing in the UI to say so. It now runs IDLE, delivering mail as
  the server announces it, backed by a 30-minute safety poll for connections
  that wedge without dropping. **Existing accounts set to `0` change behavior**
  and will start refreshing in the background; set `-1` for the old
  manual-only behavior.
- **The account form's sync field is now `Refresh`**, with an inline hint for
  all three modes, and it rejects values it cannot parse. Previously any
  unparseable entry silently became `0`, which was harmless when `0` meant
  "off" but now would opt an account into a persistent connection.

### Fixed

- **Overlapping syncs of the same mailbox are no longer started.** Launch
  timers, the startup sweep, and IDLE nudges all target the inbox and could
  stack up on it. The concurrent DB writes collided (`SQLITE_BUSY`), aborting
  one sync partway through storing messages while another advanced the
  last-synced timestamp past them — so those messages fell outside the next
  sync window and never arrived. A manual sync of an already-syncing mailbox
  now reports "sync already in progress" instead of doing nothing.

## v1.0.1

**Release highlights:** cleaner newsletter rendering and a polished in-app log
viewer.

### Fixed

- **HTML newsletters render with less noise.** TideMail now hides common email
  preheaders, spacer cells, tracking-only elements, and boilerplate-only HTML
  before converting messages for the terminal.
- **Image placeholders stand apart from normal message text.** Useful image alt
  text still appears as `[image: ...]`, now with its own readable theme color in
  rich terminal mode.
- **The Settings log viewer no longer leaks the terminal background at the right
  edge of log rows.** Log lines now fill the same modal width as the title and
  command rows.

### Changed

- **Plain text beats boilerplate HTML.** When an HTML part only says things like
  "View in browser," TideMail falls back to the real plain-text body while still
  storing the original HTML.

## v0.9.6

**Release highlights:** correct display of non-English/legacy-encoded email, plus
a few layout hardening fixes.

### Fixed

- **Emails in non-UTF-8 encodings now display correctly.** Messages in
  ISO-8859-1, Windows-1252, Shift_JIS, and similar legacy charsets used to show
  garbled `�` characters, and an unrecognized encoding could silently drop the
  rest of the message. TideMail now decodes these to proper text. (Messages
  already synced keep their earlier garbling until re-synced.)
- **A message with attachments no longer crashes the content pane on a very
  narrow terminal.**
- **Long attachment filenames are truncated instead of overflowing** and pushing
  the file-size column off-screen.

### Changed

- AI summary and grammar requests no longer clip a multi-byte character in half
  when trimming long content before sending.

## v0.9.5

**Release highlights:** fixes a layout glitch where certain emails pushed the
interface out of alignment.

### Fixed

- **Some messages no longer break the layout by wrapping or shifting the UI up a
  line.** Emails carrying a Unicode line separator (U+2028) and related hard-break
  characters used to render an extra line the width model couldn't see,
  overflowing the message pane. TideMail now normalizes these to real line breaks
  before layout, so the frame stays aligned. Reported against a newsletter from
  ecobee.
- **Undecodable characters no longer nudge a line out of alignment.** The
  replacement glyph shown for bytes that fail to decode occupies a terminal cell
  the width model counted as zero; it's now measured correctly.

## v0.9.4

**Release highlights:** stable message previews in terminals with color emoji,
plus quieter starred-message styling.

### Fixed

- **Scrolling across emoji-heavy messages no longer leaves ghost rows or shifts
  the message pane.** TideMail removes emoji from list-focused previews to keep
  terminal cell widths stable, then restores the original message when you
  enter the content pane.

### Changed

- **Starred messages use a subtle warm row tint instead of a star glyph.** The
  subject column stays aligned and the cursor highlight still takes priority.

## v0.9.3

**Release highlights:** send cancellation, per-account signatures, sender
selection, one-key unsubscribe, and contact suggestions in compose.

### Added

- **Cancel a send with `ctrl+z`.** TideMail holds outgoing mail for five seconds
  by default. Press `ctrl+z` during that window to reopen the message. Change
  the delay in Settings → Editor, or set it to `0` for immediate sending.
- **Each account can use its own signature.** Set a signature in the account
  manager. TideMail adds it when you send from that account.
- **Choose the sender from the From row.** New messages, replies, forwards, and
  reopened drafts share the account picker. `ctrl+u` still cycles accounts.
- **Unsubscribe from the content pane with `ctrl+u`.** TideMail uses the standard
  unsubscribe header when available and can fall back to a labeled unsubscribe
  link in the message.
- **Compose suggests more addresses.** To, CC, and BCC search saved contacts
  first, then addresses found in synced mail.

### Changed

- **The account editor now groups related fields.** Account identity, incoming
  mail, outgoing mail, credentials, sending identity, and sync settings have
  their own sections.
- **README and in-app help cover the new compose and message actions.**

## v0.9.2

**Release highlights:** undo for destructive message actions, more faithful
HTML email rendering, and a living violet Pride DNA signature in About.

### Added

- **Delete, archive, and move actions can be undone.** Message actions disappear
  immediately but wait six seconds before syncing to the server; press `ctrl+z`
  to restore the latest pending single or bulk action.
- **The About screen now carries a living Pride DNA signature.** A responsive
  violet double helix hides a cinematic six-color message for curious
  visitors to discover.

### Changed

- **HTML email rendering is more readable and predictable.** Newsletters,
  semantic tables, reply quotes, calls to action, image descriptions, and wide
  preformatted blocks retain useful structure without loading remote content.

## v0.9.1

**Release highlights:** server-synced message stars, starred-first sorting, and
faster startup with immediate loading feedback and on-demand search indexing.

### Added

- **Messages can be starred and synced with the mail server.** Press `*` to
  toggle IMAP `\Flagged` on the current message or selection. Press `t`, or use
  the new Display setting, to keep starred messages and threads at the top.
- **Initial mailbox loading now has visible progress.** The message pane shows
  an animated loading state until the first account and message load finishes.

### Changed

- **Startup avoids unnecessary full-text index rebuilds.** TideMail now records
  the FTS schema version and only rebuilds when the schema changes or the index
  falls out of sync with the message cache.

### Fixed

- **Quitting no longer appears frozen on slow or wedged IMAP connections.**
  Active operations are interrupted, account sessions close concurrently with
  bounded network waits, and `Safely Quitting...` shimmers in the terminal
  while the remaining database and connection cleanup completes.

## v0.9.0

### Changed

- **Every overlay now wears the soft-panel look.** The restyle that landed for
  Settings and the Account Manager in v0.8.0 now covers the rest of the app:
  compose, help, the theme picker, the command palette, AI summary, the move,
  save-attachment and filter pickers, the contact manager and all five of its
  sub-views, and the save-draft, quit, bulk-delete and update confirms. The old
  square chrome and shouty uppercase headers are gone — overlays are a rounded
  border with the title in the top rule, focus and selection are a left accent
  rail, and key hints are one quiet lowercase line.
- **Compose shows the sender in the From row** instead of a separate header,
  and the vim-mode indicator moved down to the footer.

### Fixed

- **`ctrl+e` toggles full headers in threaded view.** The threaded renderer
  ignored the toggle, so it only worked in the non-threaded reading pane.

## v0.8.0

### Added

- **Instant new mail via IMAP IDLE.** Accounts with `sync_minutes > 0` now hold
  a push connection per account, so new mail syncs — and desktop-notifies — the
  moment the server announces it instead of at the next polling tick. Interval
  polling stays on as the fallback, and servers without IDLE quietly keep
  polling alone. Watchers reconnect with backoff and log diagnostics to
  `fetch.log`.
- **Help is searchable.** Press `/` in the help overlay to filter shortcuts as
  you type; `enter` keeps the filter while you scroll, `esc` clears it.

### Changed

- **Settings and the Account Manager have a new look.** The heavy accent header
  bars are gone: overlay titles now live in a rounded border
  (`╭─ tidemail · settings ─╮`), focus is a left accent rail, toggles read
  `● on / ○ off`, pickers end in `‹›`, and the key hints are one quiet
  lowercase line. Account cards are tighter (3 lines instead of 5). VT52 and
  other ASCII terminals degrade gracefully.
- **The Display settings section is organized into topical groups** —
  Appearance, Terminal colors, Message list, Reading, and Behavior — instead of
  one long list, and keyboard order follows the visual order.

### Removed

- **The Outlook provider preset.** Microsoft disabled password/app-password
  IMAP sign-in for Outlook.com in 2024, so the preset could only ever produce a
  failed login. Existing accounts saved with the Outlook preset now edit as
  Custom with their saved servers intact.

## v0.7.0

### Security

- **Email content can no longer hijack your terminal.** Message subjects,
  sender names, attachment filenames, and bodies were rendered with raw
  control bytes intact, so a crafted message could emit terminal escape
  sequences when viewed — manipulating the clipboard (OSC 52), spoofing the
  UI, or moving the cursor. Control bytes are now stripped from all untrusted
  message text, both when it's stored and when it's drawn (covering escapes
  hidden behind HTML entities such as `&#27;`).
- **In-app updates are now integrity-checked.** Each release publishes a
  `SHA256SUMS` file; the updater pins downloads to GitHub and verifies the
  downloaded archive's checksum before installing, refusing to replace the
  binary if the checksum is missing, unreachable, or doesn't match. Previously
  the self-update trusted whatever it downloaded.
- **Desktop notifications are hardened** against a sender or subject beginning
  with `-` being misread as a `notify-send` option.

### Fixed

- **Deleting a Gmail message no longer reports a false "delete failed".** Gmail
  returns a technically-malformed `COPYUID` response on a successful move to
  Trash that the IMAP library rejected, so the message was moved on the server
  but left visible locally with an error. The move is now recognized as the
  success it is.

## v0.6.3

### Fixed

- **Accounts no longer get stuck on the syncing spinner.** After folder
  auto-refresh was added, a stalled server folder listing could hold an
  account's IMAP connection open indefinitely, blocking that account's inbox
  sync so it spun forever (other accounts kept working). IMAP operations are
  now bounded by a timeout — a hung connection fails and is redialed instead of
  wedging the account.

## v0.6.2

### Fixed

- **Terminal no longer left broken after quitting.** TideMail sets the
  terminal's default colors to match the theme and resets them on exit. That
  reset was skipped when the program ended through an error path or `Ctrl+C`,
  leaving the shell prompt drawn in the theme's colors (an invisible / garbled
  prompt). Cleanup now runs on every exit path.
- **In-app update restart no longer corrupts the terminal.** "Restart after
  update" previously launched the new version while the old one still held the
  terminal, so two processes fought over it. The app now quits first — letting
  the terminal fully restore — then re-execs the freshly installed binary for a
  clean handoff.

## v0.6.1

### Added

- **Toggle hidden files in the file browsers.** The attach-file picker
  (compose) and the save-attachments picker hide dotfiles by default; press
  `.` to show hidden files and folders, and `.` again to hide them. The choice
  persists as you navigate directories. The `.` hint now appears in each
  browser's footer.

### Fixed

- The compose attach-file picker footer no longer clips its second row of key
  hints (it reserved too few lines for the action bar).
- Account form field navigation stops at the first and last field instead of
  wrapping around.
- The inbox now syncs immediately on startup rather than waiting for the first
  timer tick.
- Near-black terminal themes (vt100, vt52) render monochrome phosphor text and
  a more visible selection background, and inline markdown styles set an
  explicit foreground so text no longer falls back to the terminal default.

## v0.6.0

### Added

- **Optional vim (modal) editing in the compose body.** Turn it on in
  Settings → Editor (or `[display] compose_vim` in config). The message body
  gains Normal / Insert / Visual modes with the common vim grammar:
  - Motions: `h j k l`, `w b e`, `0 ^ $`, `gg G`, and numeric counts (e.g. `3j`);
    arrows work too.
  - Edits: `x`, `dd`, `yy`, `p`/`P`, `D`, `C`, `s`, and the `d`/`c`/`y` operators
    with motions (`dw`, `cw`, `d$`, …).
  - Visual `v` / `V`, undo/redo `u` / `ctrl+r`.
  - A `:` command line where `:w` / `:wq` / `:x` send and `:q` (or double-`Esc`)
    cancels.
  - A mode indicator in the compose title and a mode-aware cursor — a block in
    Normal/Visual, a thin bar in Insert.

  Vim mode is **off by default**, so nothing changes unless you enable it. It is
  powered by the [ripple](https://github.com/allisonhere/ripple) editor library.
- A new **Editor** category in Settings, home to the vim toggle.

### Changed

- **`ctrl+p` now opens the command palette everywhere** (it previously pasted
  inside compose). `ctrl+v` is the single paste key. In a vim compose body, `:`
  is the editor's command line — use `ctrl+p` to open the palette there.
- Settings reorganized: the mislabeled "Accounts" section (which only held the
  feed max-body size — not account settings) is replaced by the new **Editor**
  category, and the feed max-body knob moved to **Advanced**. Account details
  are still managed in the Account Manager (`M`).
- Replying now places the cursor at the top of the body, above the quoted text,
  ready to type.

### Internal

- The compose editor library [ripple](https://github.com/allisonhere/ripple) is
  bumped to v0.2.0, which adds the opt-in vim mode.

## v0.5.2

### Internal

- The compose message-body editor now lives in its own published module,
  [`github.com/allisonhere/ripple`](https://github.com/allisonhere/ripple)
  (v0.1.0), instead of the in-tree `internal/editor` package. No user-facing
  changes. The library adds a configurable `KeyMap`; TideMail uses the defaults.

## v0.5.1

### Fixed

- Compose: the message-body caret no longer sticks to the top while typing a
  reply. The stored editor was sized by width only and collapsed to a single
  row, so freshly typed lines scrolled off the top behind the quoted message;
  it is now sized to the same height the form renders.

### Internal

- The compose editor adopts the idiomatic Bubble Tea `Update(msg) (Model,
  tea.Cmd)` signature and owns copy/cut/paste through a pluggable clipboard,
  replacing the host-managed clipboard glue — work toward extracting it as a
  standalone Go TUI editor library.

## v0.5.0

### Highlights

A new, owned keyboard-first compose editor replaces the stock textarea for the
message body, bringing real text editing to compose:

- Text selection (`shift`+arrows), word selection (`ctrl+shift`+arrows), and
  select-all (`ctrl+a`)
- Undo / redo (`ctrl+z` / `ctrl+y`)
- Copy / cut / paste (`ctrl+c` / `ctrl+x` / `ctrl+v`) via the system clipboard
- Word-wise movement (`ctrl`+arrows), logical-line Home/End, and smooth soft-wrap

### Changed

- **Sign in with an App Password — OAuth removed.** Google accounts now
  authenticate with an app password instead of "Sign in with Google", removing
  the forced re-authentication every ~7 days that came with unverified OAuth
  apps.
  - If you used "Sign in with Google": open the Account Manager (`M`), edit your
    Gmail account, and paste a Google **App Password** (enable 2-Step
    Verification → myaccount.google.com/apppasswords). The account form walks
    you through it.
  - If you already use an app password: nothing changes.
- **Attach file moved to `alt+f`** (freeing `ctrl+a` for select-all in the body).

### Fixed

- Compose body no longer spills onto the left edge of the screen when replying
  (carriage returns and grapheme-width mismatches in quoted email).
- Up/down arrow navigation now tracks wrapped lines instead of jumping or sticking.
- Cut (`ctrl+x`) now copies the removed text to the clipboard, not just deletes it.
- BCC edits are now included in compose autosave.

### Internal

- Removed the `golang.org/x/oauth2` dependency.
