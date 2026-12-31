# Reading mail

Use the three panes to choose an account or folder, select a message, and read
its contents. Press `Tab` or `Shift+Tab` to move between panes.
The selected row flashes briefly in the pane you move to; a pane with no selected
row flashes its title instead.

![An HTML newsletter in TideMail with its LINKS list visible](images/reading-links.png)

*The reader displays the message alongside a LINKS list showing each link’s destination domain. This example uses fictional newsletter content.*

## Message list markers

A message with a file attachment shows `@` next to its star in the message
list (a paperclip when you use a Nerd Font tag style, **Tag icons** or round
tag ends). Images embedded in the message body and signature files don't
count. A collapsed conversation shows the mark when any of its messages has an
attachment.

A read message you have replied to shows `↪` where read mail shows its dot
(`r` when icons are off).
When a reply is sent, TideMail marks the original as answered on the server,
in every folder it is in, so other mail clients see it too, and messages you
answered from another client show it here after the next sync. An unread
message keeps its unread marker even if it has been answered.
The highlighted row keeps its own marker: unread, read, answered, or `✓` when
selected. On a terminal without color, `→` after the marker shows the cursor.

## Working with several messages

In the message list, press `Space` to select several messages. You can then
archive them with `a`, delete them with `d`, move them with `m`, or mark them as
read. Press `A` to select every message in the current view.
`R` or `Ctrl+X` marks all messages in the folder selected in the sidebar, or in
every folder of the selected account, read on the server, including messages not
yet cached. It asks first, naming the folder and how many messages are unread:
`y` or `Enter` marks them read, `Esc` cancels. It works the same from the message
list. In Unified Inbox and the other views it asks you to pick a folder first.
Local state and unread badges update after confirmation, and the status line
says when it is done. Failed mailboxes retain their local state.

## Message details, source and unsubscribing

In the content pane, `Ctrl+E` shows the full headers and authentication results. `Ctrl+O` shows the message's
complete source exactly as the server stores it, fetched fresh and without
marking the message read; press `c` there to copy all of it to the clipboard.
It also works from the message list and the command palette ("View message
source"). Press `s` there to save the message as an `.eml` file, which other
mail apps open and which keeps everything, attachments included. Choose a
folder in the same browser attachments use; the file is named after the date
and subject (`2026-12-20-your-order.eml`), is readable only by you, and never
replaces an existing file. **Save message as .eml file…** in the command
palette does the same without opening the source. Saving needs a connection,
because TideMail fetches the original from the server. `Ctrl+U` opens the mailing list's
unsubscribe option when the message provides one.

## Reading full screen

Press `Alt+M` to read the open message full screen, the way `Alt+M` maximizes
compose. The folder and message panes step aside and the text rewraps to the
full width. Every reading key still works, including reply, forward,
attachments, links and find. Press `Alt+M` again, or `Esc`, to bring the panes
back as they were, with the same message selected. It lasts until you restore
it or quit.

## Reading links and opening mail in a browser

With **Focus line** on, Up/Down moves the reading highlight. With it off,
Up/Down scrolls one row. At the bottom, another Down selects the first LINKS
entry. Arrows then move between entries without wrapping; Up from the first
clears selection, and the next Up resumes scrolling. Selected LINKS entries
keep their highlight and chevron in both modes.

`o` or `Enter` opens a selected LINKS entry or a visible link deliberately focused
with the keyboard. New messages start with no link selected. Clicking a LINKS
entry selects it without opening it; ordinary body clicks and scrolling never
open links. `Ctrl+B` views the whole message in your browser. These actions use
**Browser command** from Settings → General when one is set.

View in Browser (`Ctrl+B`) works from the message list or reading pane. It fetches
the original message without marking it read and opens its HTML as a private local
`.html` file in your browser: the **Browser command** from Settings → General when
one is set, otherwise the system default (`xdg-open` on Linux). Messages without
HTML show a status message. Web and email links are preserved. Remote content is blocked so
opening a message does not load tracking pixels: remote images, scripts, frames,
stylesheets, and web fonts are left out, and the status line reports how many
remote images were dropped. Press `Ctrl+B` again right away to reopen the message
with remote images loaded; this tells the sender the message was opened, so it only
happens when you ask. Embedded CID images are not exported. Exports are
written to a private folder in your own cache directory and deleted
automatically after an hour (older ones are also pruned when TideMail starts).

A message over 100 MB is not downloaded. It is listed as usual, but only the
start of its text is shown, with a note saying so, and its attachments are left
out. Open it in your mail provider's own app or website to see the rest.

When **Actionable links** is enabled in Display settings, the **LINKS** section
near the end of the message uses links from the displayed representation: HTML
links for HTML messages, or plain-text URLs when the reader displays plain text.
It does not combine links from both MIME alternatives. Entries show anchor text
or `[image: ALT TEXT]`, falling back to the URL when no description is available.
HTML entries come from anchor destinations and visible body URLs, not metadata,
image resources, scripts, or comments. A link that only wraps a hidden or 1x1
tracking pixel is left out. Available Outlook fallback anchor text
and button-input captions are also used when no ordinary anchor label is
available. Email actions appear as `[mailto: Approve]` or, without a description,
`[mailto: email action]`. Deliberately opening one starts TideMail's composer
using the account that received the source message, including in Unified Inbox.
If that account is unavailable, TideMail uses your default sender; if no usable
sender is available, it reports an error. The link can prefill To, CC, BCC,
subject, and body. All fields remain editable, and the account's normal signature
is inserted at the `⁂` marker when you send, just as for a new message. Nothing is
sent until you explicitly send it. `Ctrl+N` / `Alt+N` and `Alt+P`
select the next or previous entry and scroll it into view; the chevron, highlight,
and status counter follow together. New messages start unselected: the first Next
selects the first entry, and the first Previous selects the last. Press `o` or
`Enter` to open the selected entry. Switching messages or threads clears selection.
`Ctrl+C` on a LINKS row without a visual selection copies its full destination, even when
the label is shortened or the URL is too long for a terminal hyperlink. Explicit
text selections still copy the displayed text. Because the label is chosen by the
sender, each entry also shows its real destination host in parentheses, and a label
that names a different site than the link goes to (for example "paypal.com" over a
link to another domain) is marked with `!`.

Button-style links in HTML bodies, such as `[Confirm your email]`, are terminal
hyperlinks (OSC 8), like URLs written out in plain-text and HTML bodies, so a
terminal that supports them can open the destination with its own Ctrl+click. A
URL too long for the reading pane wraps onto several lines, and every piece of
it links to the whole address; with the focus line on any piece, `o` opens the
whole address too. Newsletter calls to action
count as buttons too: a text link that ends in an arrow, such as `[Read the story →]`,
and a link that fills a coloured table cell, such as `[Read the full story →]`.
Headline links and ordinary links inside sentences stay plain text. A button points at the same
destination as its LINKS entry; a label that wraps onto a second line is linked on both. Text that merely looks like a button, such as `[Open]` typed in a sentence, is never linked. TideMail itself still never opens a link from a body click, and
the plain UI and `filter_links` emit no body hyperlinks.

Remote moves refresh the destination using its server
message identifiers. Actionable links with terminal controls or Unicode line/paragraph separators are
rejected. Labels stay on one row so the displayed entry matches its activation
target. Mail text drops bare carriage returns while retaining CRLF line breaks.

## HTML mail and images

Receipt tables keep item descriptions, quantities, and prices together, even
when the sender uses ordinary cells for headings or merges cells for totals.
Amounts align on the right. When columns would be too cramped, each row becomes
a labelled record; tables without headings use label/value pairs for two-column
rows. This adapts automatically as you resize the reading pane. Complex tables
with row-spanning cells retain the simpler text fallback.

Newsletters keep each card together: an image stays next to its heading,
description, and button, and a thin rule separates one card from the next.
Cards that sit side by side in a browser stack in reading order, left to right
and then top to bottom. Quoted and forwarded messages are not grouped.

### The new email layout (preview)

Turn on **Settings → Display → New email layout (preview)** (`html_layout = true`
under `[display]`) to see HTML mail laid out the way the sender designed it. This is
the rendering planned for TideMail 2.0, open for testing: it is the first option
in Display, and off by default.

- **Columns** sit side by side when there is room to read them, and stack in
  reading order when the pane is narrow. Images can share a row.
- **Centered and right-aligned** text stays that way, and line spacing follows
  the sender's.
- **Buttons** are drawn as solid blocks in the sender's color, and a colored
  banner keeps its background.
- **Text colors** are kept, made lighter or darker where your theme needs it.
  Page whites, blacks and grays follow the theme.
- **Every link** in the text is a terminal hyperlink. One whose text names a
  different site than it opens is followed by the real host in parentheses.
- **Tables** line amounts up on the right under a ruled heading. One that is too
  wide for the pane becomes a labelled record per row.

Text is at most 100 columns wide; **Reading width** can make it narrower.
Replies, the LINKS list, remote image blocking and the plain UI work as before.

Columns change two habits. When the focus line holds more than one link, `o` or
`Enter` lists them so you can choose. Selecting text copies straight across the
columns; to copy from one column only, open the message in your browser with
`Ctrl+B`.

To compare with the classic layout, open the command palette and choose **Switch to
the classic email layout**; the same entry switches back. If a message looks
wrong, please [report it](https://github.com/allisonhere/tidemail/issues/new/choose).

### Images

On a terminal with Kitty graphics support — Ghostty, Kitty, Rio —
images embedded in the message (CID parts, inline data URIs, and
content-location references) are drawn as real raster images inside the reading
pane. They are scaled to the pane width and to the sender's width and height,
never stretched or enlarged, and scroll, clip, and reflow with the surrounding
text. Changing the terminal font size re-lays them out for the new cell size. Remote images are blocked for
privacy: press `i` in the content pane to load them for the message you are
reading. On terminals without graphics support, every image becomes a labelled
text placeholder such as `[image: Fall sale]`, and the message stays readable.
A message or thread with a very large number of images, or very large ones, shows
the rest as placeholders too.
Set `[display] images = "off"` to use placeholders everywhere, including on a
graphics-capable terminal.

To always load remote images from a sender you trust (a newsletter, say),
press `I` (Shift+I) in the content pane. TideMail loads this message's images
and adds the sender's address to `[display] trusted_image_senders` in
`config.toml`, so later messages from that address load remote images when
opened, and `Ctrl+B` opens them in the browser with images on the first press.
Press `I` again on a message from that sender to remove it; the status line says
which happened. Matching is on the exact address, ignoring case. You can also
add a whole domain by hand with an entry that starts with `@`:

```toml
[display]
trusted_image_senders = ["news@example.com", "@shop.example"]
```

When a whole domain is trusted, pressing `I` on one of its senders excludes just
that address: TideMail adds an entry starting with `!` and the status line says
the rest of the domain stays trusted. Press `I` again on that sender to lift the
exclusion. An exclusion always wins over a domain entry:

```toml
[display]
trusted_image_senders = ["@shop.example", "!marketing@shop.example"]
```

Trust is checked for each message on its own sender, so in a conversation with
several senders only the trusted ones load automatically. Senders not on the
list are unaffected: their remote images stay blocked until you press `i`.

Images supplied as MIME parts stay local even when their Content-Location is
an HTTPS URL. If a previously loaded remote image has left the image cache,
press `i` again when prompted to reload it. One message loads at most 100 remote
images, or 32 MB of them; the status line says how many could not be loaded.

Choose **Settings → Display → Reading → Images** (`Auto` or `Off`) and press
`Ctrl+S` to save. The change takes effect immediately; remote images still require
`i` to load. The setting also shows whether inline images are supported.

Inside tmux, TideMail wraps its graphics escapes in tmux's passthrough, which needs
`set -g allow-passthrough on` in `tmux.conf` (tmux 3.3+). Without it the images stay blank.
TideMail's startup probe is not sent through passthrough, so inside tmux the terminal is
recognised from the variables tmux inherited (for example `KITTY_WINDOW_ID`). If images stay
blank even with passthrough on, set `TIDEMAIL_IMAGE_PROTOCOL=kitty` as described below.

TideMail picks the graphics mode from your terminal's environment, and
recognises Herdr automatically. If that finds nothing (for example inside another
terminal multiplexer), it asks the terminal at startup whether it supports Kitty
graphics and uses them if it does, so no setup is needed. If images still show as
text placeholders in a terminal that supports them, force the choice by launching
with `TIDEMAIL_IMAGE_PROTOCOL=kitty` (or `none` to turn graphics off), for example
`TIDEMAIL_IMAGE_PROTOCOL=kitty tidemail`.

**foot and WezTerm: inline images are currently unsupported.** TideMail uses
text placeholders there because the renderer requires Kitty Unicode placeholders
and virtual placements. foot supports Sixel images, which this renderer does not
use. Email text and attachment saving still work; pressing `i` does not enable
image display in these terminals.
