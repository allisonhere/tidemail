package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/allisonhere/tidemail/internal/helpsearch"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
)

type helpEntry struct{ key, desc string }

type helpSection struct {
	name    string
	entries []helpEntry
	guide   *guidePage
	// gapBefore puts an empty row above this section in the category list.
	gapBefore bool
	// opensGuides makes the row a doorway to the guides: it previews Guide
	// home, and choosing it opens the guide reader. Its entries stay for search.
	opensGuides bool
}

// helpSections is the whole help text as data: the two-pane overlay shows one
// section at a time, and renderHelp flattens them all.
func helpSections(keys KeyMap) []helpSection {
	bind := func(b key.Binding) helpEntry {
		h := b.Help()
		return helpEntry{h.Key, h.Desc}
	}

	return []helpSection{
		{
			name: "Status bar",
			entries: []helpEntry{
				{"Pane headers on", "shows " + keyText(keys.AccountManager) + " accounts · " + keyText(keys.ContactManager) + " contacts · " + keyText(keys.Settings) + " settings · " + keyText(keys.Search) + " search · " + keyText(keys.Help) + " help"},
				{"Pane headers off", "shows the focused pane title and shortcuts; Accounts also keeps the global shortcuts"},
				{"g in Help", "browse guides or switch back to shortcuts"},
			},
		},
		{
			name: "Global",
			entries: []helpEntry{
				bind(keys.Help),
				bind(keys.Command),
				bind(keys.AccountManager),
				bind(keys.ContactManager),
				bind(keys.Settings),
				{"Change shortcuts", "Settings → Keyboard, which also has the Vim style keymap (gg, G, gi); or \"Change keyboard shortcuts\" in the command palette"},
				bind(keys.Outbox),
				bind(keys.ThemePicker),
				bind(keys.Quit),
				bind(keys.UpdateInstall),
				bind(keys.UpdateIgnore),
			},
		},
		{
			name: "Main Panes",
			entries: []helpEntry{
				{keys.NextPane.Help().Key, "next pane"},
				{keys.PrevPane.Help().Key, "previous pane"},
				{keys.Left.Help().Key, "move left across panes"},
				{keys.Right.Help().Key, "move right across panes"},
				{keys.ResizeAccountsNarrow.Help().Key + "/" + keys.ResizeAccountsWide.Help().Key, "resize accounts pane"},
				{keys.ResizeMessagesShorter.Help().Key + "/" + keys.ResizeMessagesTaller.Help().Key, "resize messages/content split"},
				bind(keys.Up),
				bind(keys.Down),
				{keys.Search.Help().Key, "search cached messages (#github, #reply, #\"To Do\" match tags; from: to: cc: subject: limit a word to a header); find in content when content is focused"},
				{keys.UnreadOnly.Help().Key, "toggle unread-only view outside the accounts pane"},
				{keys.StarredFirst.Help().Key, "toggle starred-first sort outside the accounts pane"},
				{keys.ToggleThreads.Help().Key, "toggle threaded conversations: group replies, or show single messages"},
				{keys.GoTop.Help().Key + "/" + keys.GoBottom.Help().Key, "first or last row; in the reader, the start or end of the message"},
				{"Jumps", jumpHelp(keys)},
			},
		},
		{
			name: "Accounts Pane",
			entries: []helpEntry{
				{keys.Enter.Help().Key + "/" + keys.Space.Help().Key, "expand or collapse selected account/section"},
				{keys.Enter.Help().Key, "on a folder row, fetch that folder now; on a folder with subfolders, collapse or expand it"},
				{"←/→", "on a folder: ← collapses it, or jumps to its parent; → expands it"},
				bind(keys.NewFolder),
				bind(keys.RenameFolder),
				bind(keys.DeleteFolder),
				{"new folder", "n on a folder creates a subfolder, on an account or section header a top-level folder; flat accounts always create at the top level; inline prompt, enter to create, esc to cancel"},
				{"delete folder", "asks first and says how many subfolders go with it; deletes on the server. Inbox and system folders are protected, and a folder with a system folder inside it can't be deleted; while a folder change is still running, another is refused"},
				{"empty Trash or Junk", "right-click Trash or Junk, or the command palette: counts every message on the server, including mail never downloaded, and deletes exactly those for good after you confirm (twice from 1,000 messages). Only Trash and Junk; no key"},
				bind(keys.HideFolder),
				{keys.MoveAccountDown.Help().Key + "/" + keys.MoveAccountUp.Help().Key, "walk the folder down or up the tree one row at a time: past a sibling reorders (local to TideMail); onto an open parent it moves into it, past a parent's last or first subfolder it moves out (both real moves on the server). Collapsed folders are stepped over"},
				{keys.IndentFolder.Help().Key + "/" + keys.OutdentFolder.Help().Key, "nest the folder under the one above it (even an empty one) / move it out of its parent, to just after it; unavailable on flat accounts"},
				{"hidden folders", "hide is local only; \"Show hidden folders\" in the command palette lists them again"},
				{"Unified Inbox folders", "\"Include in Unified Inbox\" (command palette or right-click) adds a folder to Unified Inbox, Needs You and background sync; local to TideMail"},
				{"Background sync", "\"Sync in background\" (command palette or right-click) keeps a folder current without adding it to Unified Inbox or notifying; marked (synced)"},
				{"Outbox row", "sits under Unified Inbox; enter/space opens it, its badge counts sends needing you"},
				{keys.Sync.Help().Key, "sync selected mailbox; on Unified Inbox, sync all inboxes and included folders"},
				bind(keys.SyncAll),
				{"pause", "rest on a stale folder to refresh it silently; scrolling past does not queue work"},
				{"auto", "folder list refreshes on background sync (≈hourly): webmail-added labels appear, deleted ones are pruned"},
				{keys.MarkAllRead.Help().Key, "mark selected folder, or every folder of the selected account, read; asks first with the unread count; retry if message operations are pending"},
				bind(keys.AccountManager),
			},
		},
		{
			name: "Message List",
			entries: []helpEntry{
				{keys.Enter.Help().Key, "expand/collapse a conversation parent; open a child or single message; in Drafts, open the draft in compose"},
				{keys.Right.Help().Key + "/" + keys.NextPane.Help().Key, "focus the reader, including on a conversation parent"},
				{"conversations", "▸ collapsed, ▾ expanded (Settings → Display → Conversations start open); children have muted tree connectors; every row previews one email"},
				{"actions", "delete on a collapsed conversation asks, then deletes all the messages it shows (o: only the first); archive takes them all; expand it, or open an email, to remove just one; move, star and Space affect only the selected email"},
				{"copies", "in Unified Inbox and Needs You, delete and archive also act on copies of the same email in your other accounts; " + keyText(keys.Undo) + " restores them all"},
				{"auto", "moving down past the last message loads older mail from the server"},
				{keys.ReaderScrollDown.Help().Key + "/" + keys.ReaderScrollUp.Help().Key, "scroll the open message one row down or up without leaving the list"},
				{keys.Space.Help().Key, "select message and advance"},
				{keys.SelectAll.Help().Key, "select all messages in current view"},
				{keys.PageUp.Help().Key + "/" + keys.PageDown.Help().Key, "move up or down a screenful (at the last row, pages in older mail like down)"},
				{keys.MarkRead.Help().Key, "collapsed: toggle all members; expanded/single: toggle this email; marking read advances; marking unread stays; explicit selections toggle individually without advancing"},
				{keys.ToggleStar.Help().Key, "toggle star on selected message(s); a collapsed conversation stars all its emails if any is unstarred, else unstars them"},
				{keys.Archive.Help().Key, "archive selected message(s); in the reader, the email on screen"},
				{keys.Move.Help().Key, "move selected message(s) to folder/label, a collapsed conversation whole; in the reader, the email on screen; / in the picker filters every folder by fuzzy match"},
				{keys.GoFolder.Help().Key, "go to folder or view (Unified Inbox, Needs You, Waiting on Them, Snoozed): type part of a name (fuzzy match on the full path), enter jumps there"},
				{keys.Delete.Help().Key, "delete selected message(s): hidden at once, 6s undo window (" + keyText(keys.Undo) + "), then server confirmation; with no Trash folder it asks first; in Drafts it asks too"},
				{keys.DeleteForever.Help().Key, "delete selected message(s) forever without moving them to Trash, a collapsed conversation whole: asks first (only y confirms), then the same 6s undo window; on Gmail the message is also erased from All Mail and every label"},
				{"Drafts", "enter or " + keyText(keys.Compose) + " edits the draft under the cursor; → l tab only preview it; " + keyText(keys.Delete) + " deletes after asking (also from the server); selection, archive, move and read/star actions are unavailable"},
				{"Draft sync", "drafts upload to the account's server Drafts folder once you stop typing, and at once when you close compose; PGP sign/encrypt drafts stay local; Settings → Editor → Sync drafts to the server turns it off"},
				{strings.ReplaceAll(keys.MarkAllRead.Help().Key, "/", " / "), "mark the sidebar folder (or every folder of the sidebar account) read on the server, including uncached mail; asks first, naming the folder and the unread count; works from the message list too"},
				{keys.NeedsYouDismiss.Help().Key, "in Needs You: dismiss; in Waiting on Them: stop waiting (mail and annotations are untouched)"},
				{keys.Snooze.Help().Key, "snooze message(s), a collapsed conversation whole, or a waiting conversation in Waiting on Them; in Snoozed: unsnooze"},
				{keys.RunPlugin.Help().Key, "run a plugin on the current message or selection (when plugins are installed)"},
				{"b (plugin list)", "browse the official plugins: i installs, u updates, x removes; also in the palette as Browse available plugins"},
				{"enter / o (plugin list)", "enter runs the plugin's default: a report, a screen, or a terminal program; o chooses another when it offers more than one"},
				{"tab, /, [ ] (plugin screen)", "tab moves between a plugin screen and its actions; / filters a long list; [ and ] change page; esc closes"},
				{"a (theme preview)", "in a plugin's theme preview, a applies the saved theme after you confirm; esc goes back to the screen"},
				{"c / s / p (report result)", "copy a plugin report as text, save it to tidemail-reports/ in your downloads folder, or print it with lp/lpr"},
				{keys.QuickTag.Help().Key, "tag selected message(s), a collapsed conversation whole: type to narrow, enter adds the tag, or removes it when every message has it; tab does the same and keeps the list open; a new name offers to create the tag; the tag you used last is first, then the ones you use most"},
				{keys.EditTags.Help().Key, "correct classification; compatible categories also save their server tags"},
				{"space (Category)", "toggle the selected server tag; other tags stay saved. Settings → Display → Tag names and colors edits local labels"},
				{keys.PGPDecode.Help().Key, "decrypt and verify the current PGP message through a PGP plugin (shown when one is installed)"},
				{"u (result card)", "unsubscribe when TideMail offers it; uses the normal confirmed unsubscribe flow"},
				{keys.Undo.Help().Key, "cancel queued send, else undo the latest dismiss or stop waiting (in those views), else undo latest archive, move, or delete"},
				bind(keys.Compose),
				bind(keys.Reply),
				bind(keys.ReplyAll),
				bind(keys.Forward),
				{keys.Back.Help().Key, "clear message selection"},
			},
		},
		{
			name: "Content Pane",
			entries: []helpEntry{
				{keys.Up.Help().Key + "/" + keys.Down.Help().Key, "Focus line on: move highlight; off: scroll one row"},
				{keys.PageUp.Help().Key + "/" + keys.PageDown.Help().Key, "page up or down (Focus line on: moves the highlight a screen)"},
				{"LINKS", "Focus off: Down at bottom selects first; arrows step; Up from first exits; no wrap"},
				{keys.Back.Help().Key, "return to message list"},
				{keys.Enter.Help().Key, "open explicitly selected or keyboard-focused visible link; lists them if the line has several"},
				{keys.OpenBrowser.Help().Key, "open explicitly selected or keyboard-focused visible link; lists them if the line has several"},
				{keys.Unsubscribe.Help().Key, "unsubscribe from this sender's list"},
				{keys.NextLink.Help().Key, "next LINKS entry; scroll into view"},
				{keys.PrevLink.Help().Key, "previous LINKS entry; scroll into view"},
				{"[mailto: label]", "compose in TideMail as the source account (default if unavailable); review before sending"},
				{keys.ContentSearch.Help().Key + " or " + keys.Search.Help().Key, "find text in opened message"},
				{keys.VisualSelect.Help().Key + "/" + keys.VisualLine.Help().Key, "visual select line range / whole message"},
				{"y/ctrl+c", "copy selected message text; ctrl+c copies focus line (full URL on a LINKS row) without selection"},
				{keys.ToggleHeaders.Help().Key, "toggle full email headers"},
				{keys.ViewSource.Help().Key, "view the message source; c copies it, s saves it as an .eml file (also from the message list)"},
				{keys.MaximizeReader.Help().Key, "read the open message full screen; " + keyText(keys.MaximizeReader) + " again or esc brings the panes back"},
				{keys.OpenInBrowser.Help().Key, "view the whole message in your browser, remote content blocked; press again to load images (also from the message list)"},
				{keys.QuickTag.Help().Key, "tag this message: type to narrow, enter adds or removes the tag"},
				{keys.EditTags.Help().Key, "correct this message's classification and manage its tags"},
				{keys.SaveAttach.Help().Key, "save all attachments to folder"},
				{keys.OpenAttach.Help().Key, "open one attachment with the default application (palette: Open attachment…); programs, macros, web pages, archives and unfamiliar types ask first and only y confirms; encrypted mail is never opened"},
				{keys.ToggleImages.Help().Key, "load remote images (unsupported in foot/WezTerm)"},
				{keys.TrustImages.Help().Key, "always load remote images from this sender (press again to stop)"},
				{keys.ToggleQuote.Help().Key, "toggle quoted text collapse"},
				{keys.Summary.Help().Key, "open AI summary overlay"},
				bind(keys.Reply),
				bind(keys.ReplyAll),
				bind(keys.Forward),
			},
		},
		{
			name: "Compose Modal",
			entries: []helpEntry{
				{"layout", "expands up to 110 columns × 48 rows; a fixed 3-row footer: state, message actions, field keys; plain themes use bracketed keys"},
				{keys.Tab.Help().Key + "/shift+tab", "next/previous field; From opens the sender picker"},
				{"up/down", "previous/next header row (suggestions first); body moves the cursor"},
				{keys.Enter.Help().Key, "open sender picker or advance header fields"},
				{keys.ComposeSend.Help().Key, "send message (in the Vim body only ctrl+s or :w; ctrl+d belongs to the editor)"},
				{"⁂", "signature position: move the symbol, or delete it to send unsigned"},
				{plainKey(paletteKey(keys)) + " → Schedule send", "choose a future local date and time"},
				{keys.AttachFile.Help().Key, "attach file"},
				{keys.MaximizeCompose.Help().Key, "maximize/restore compose (session only)"},
				{keys.RemoveAttach.Help().Key, "remove last attachment (not in the Vim body, where it is redo; palette: Remove last attachment)"},
				{keys.CycleSender.Help().Key, "cycle account or From address; From opens the full picker"},
				{keys.PasteText.Help().Key, "paste clipboard into focused field"},
				{keys.GrammarCheck.Help().Key, "AI grammar & spell check (preview scrolls with arrows/pgup/pgdn; y accepts, n cancels)"},
				{keys.Templates.Help().Key, "templates: insert a canned reply at the cursor (see the Templates section)"},
				{keys.SpellCheck.Help().Key, "offline spell check: step through misspelled words (Settings → Editor → Spell check; pick English, Español or Français under Spell check language)"},
				{keys.ComposeFormat.Help().Key, "switch this message between plain text and HTML (the account sets the default)"},
				{keys.PGPSign.Help().Key, "sign this message with PGP (needs a PGP plugin; nothing is sent if signing fails)"},
				{keys.PGPEncrypt.Help().Key, "encrypt this message with PGP (needs a PGP plugin; nothing is sent if encryption fails); a reply to an encrypted message starts with it on"},
				{keys.LookupContacts.Help().Key, "in To/Cc/Bcc: look up the text you typed with your contacts provider plugin ([contacts] provider in config.toml); results join the suggestions and are never saved"},
				{"PGP: no key for…", "every recipient (To, Cc and Bcc) needs a public key in your GnuPG keyring: gpg --list-keys ADDRESS to check, gpg --locate-keys ADDRESS to fetch it, or have them send theirs and gpg --import it. For another address of your own, add it to your key with gpg --quick-add-uid KEYID \"Name <address>\". " + keyText(keys.PGPEncrypt) + " sends without encryption"},
				{"PGP passphrase", "asked by GnuPG's pinentry (graphical, from your desktop), not by TideMail; gpg-agent remembers it for a few minutes. If the prompt looks wrong, check pinentry-program in ~/.gnupg/gpg-agent.conf and run gpgconf --reload gpg-agent"},
				{"link safety", "destinations with terminal controls or Unicode line breaks are omitted; labels stay on one row"},
				{"Needs You undo", "dismiss/restore of the selected email is atomic; failed " + keyText(keys.Undo) + " restoration keeps undo available for retry"},
				{"grammar cancel", "Esc cancels a grammar check and keeps editing; ctrl+c/ctrl+q cancels and quits through the usual confirmation"},
				{"Compose focus", "one sending address starts in To; multiple addresses start in From"},
				{"Body wrapping", "soft-wrap at word boundaries (Settings → Editor → Wrap at word boundaries); long words and URLs wrap by character; message and draft text stay unchanged"},
				{"autosave", "save under the chosen sender while typing; close/send waits for saving, and failures keep compose open"},
				{keys.Undo.Help().Key, "cancel a queued send during the delay set in Settings"},
				{keys.Cancel.Help().Key, "close compose; prompts to save/discard draft"},
			},
		},
		{
			name: "Templates",
			entries: []helpEntry{
				{keys.Templates.Help().Key, "in compose: open the template picker; the highlighted template is previewed in the message area, {tags} shown as written"},
				{"←→ / ↑↓ / tab", "choose a template"},
				{"enter", "insert at the cursor (one undo step) with the tags filled in; the subject is set only if it is empty"},
				{"e", "edit the highlighted template right there; ctrl+s saves it, esc discards the edit. Editing a built-in saves your own copy, which replaces it"},
				{"n", "save the message you are writing as a new template: type a name, enter saves. Quoted text in a reply or forward is left out; names can't repeat, start with \".\" or contain / \\ :"},
				{"esc", "close the picker"},
				{"built-ins", "Thanks, Got it, Out of office, Propose a meeting, Polite decline, Follow up"},
				{"folder", "your templates live in the templates folder next to config.toml (~/.config/tidemail/templates); the picker shows the path"},
				{"files", "one .md or .txt file per template; the file name is the template's name. A file named like a built-in replaces it; delete the file to get the built-in back"},
				{"subject", "start a file with a --- block holding subject: Your subject, then --- on its own line, to set the subject too"},
				{"skipped", "hidden files, files over 64 KB, files that aren't UTF-8 text, and symlinks pointing outside the folder"},
				{"{first_name}", "first word of the display name on the first To recipient, e.g. Priya; \"there\" when that address has no name or To is empty"},
				{"{name}", "the full display name on the first To recipient, e.g. Priya Natarajan (empty if the address has none)"},
				{"{my_name}", "the Name set on the account you are sending from; changes if you switch the From account"},
				{"{date}", "today's date, e.g. October 18, 2026"},
				{"tags", "only the first To recipient is used (not CC/BCC); values are read when you insert, so fill in To first. Unknown {tags} stay as written"},
			},
		},
		{
			name: "Message Body Editor",
			entries: []helpEntry{
				{"ctrl+f", "find in body; ctrl+r inside Find shows Replace and focuses replacement"},
				{"f3 / shift+f3", "next / previous match; wraps at document ends"},
				{"Find controls", "Enter in With replaces one; alt+enter replaces all; alt+c match case; alt+r regex — keys shown on each pill, no Tab needed; Esc closes Find, not compose"},
				{"Regex", "enable Advanced regex search in Settings → Editor to reveal the optional .* toggle; literal by default"},
				{"Regex anchors", "^ and $ match each logical line; \\A and \\z match document boundaries; (?-m) disables multiline mode"},
				{"Regex replacement", "$$ inserts a literal dollar; $0 is the whole match; $1 or ${name} inserts a capture; unknown groups block replacement"},
				{"ctrl+a", "select all body text"},
				{"shift+arrows", "extend selection by character/line"},
				{"ctrl+shift+arrows", "extend selection by word"},
				{"ctrl+c / ctrl+x", "copy / cut selection to the system clipboard"},
				{"ctrl+v", "paste from the system clipboard"},
				{"ctrl+z / ctrl+y", "undo / redo"},
				{"ctrl+arrows", "move by word"},
				{"home/end", "jump to start/end of the logical line"},
			},
		},
		{
			name: "Message Body Editor — Vim Mode",
			entries: []helpEntry{
				{"enable", "Settings → Keyboard → \"Vim keys in compose\" (off by default)"},
				{"i a o O I A", "enter Insert mode (the body starts in Insert)"},
				{"esc", "Insert → Normal; a second esc from Normal cancels (save/discard prompt)"},
				{"h j k l / arrows", "move; w/b/e by word; 0/^/$ line; gg/G document; counts e.g. 3j"},
				{"x dd yy p P D C s", "delete / yank / paste / change"},
				{"d c y + motion", "operators, e.g. dw, cw, d$"},
				{"v / V", "visual / visual-line selection"},
				{"u / ctrl+r", "undo / redo (ctrl+r toggles Replace while Find is open)"},
				{"/ ? n N", "find forward/backward; repeat/reverse; Enter accepts, Esc cancels the search preview"},
				{":w :wq :x", "send the message"},
				{":q", "cancel compose (save/discard prompt)"},
			},
		},
		{
			name: "Account Manager Modal",
			entries: []helpEntry{
				{keys.Up.Help().Key + "/" + keys.Down.Help().Key, "move through accounts or form fields"},
				{keys.Add.Help().Key, "add account from the account list"},
				{keys.Edit.Help().Key, "edit selected account from the account list"},
				{keys.Delete.Help().Key, "delete selected account from the account list"},
				{keys.Space.Help().Key, "mark the selected account ★ [default] from the account list"},
				// Down first, so the pair reads the way it is spoken and matches
				// the shift+j/k hint under the account list.
				{keys.MoveAccountDown.Help().Key + "/" + keys.MoveAccountUp.Help().Key, "reorder accounts: move the selected account down or up"},
				{"Default sender", "the ★ [default] account: From for a new message, and focused at startup"},
				{"No default", "compose uses the first account; TideMail opens on the Unified Inbox"},
				{"Replies", "reply, reply all and forward send from the account the message arrived on"},
				{"Account order", "reordering also reorders the sidebar and the " + keyText(keys.CycleSender) + " sender list"},
				{keys.Tab.Help().Key, "next form field"},
				{keys.Left.Help().Key + "/" + keys.Right.Help().Key, "change provider, color, or the Auth method"},
				{keys.Save.Help().Key, "save account form"},
				{keys.TestAccount.Help().Key, "test account form"},
				{keys.PasswordDialog.Help().Key, "on the Password row: enter the password in a native dialog (zenity or kdialog, desktop sessions only; not over SSH); " + keyText(keys.Save) + " saves it to the keychain like a typed one"},
				{keys.DiscoverServers.Help().Key, "look up Custom account servers (DNS SRV, MX, HTTPS autoconfig); replaces filled hosts"},
				{"Email / login", "leave with an address to look up empty Custom hosts; changing it clears settings from that lookup"},
				{"Form status", "stays below the form; a lookup fills settings without connecting or saving"},
				{keys.OAuthSignIn.Help().Key, "sign in (Gmail / Outlook provider with Auth: OAuth)"},
				{"From", "blank sends as the username; a display name needs an address: Name <you@example.com>"},
				{"Email Alias", "comma-separated extra sending addresses; they use the account's signature"},
				{"Identities", "enter opens the list of From addresses with their own signatures; changes are saved with the account"},
				{"Identity list", keys.Add.Help().Key + " add · " + keys.Edit.Help().Key + "/" + keys.Confirm.Help().Key + " edit · " + keys.Delete.Help().Key + " remove (asks first) · " + keys.MoveAccountDown.Help().Key + "/" + keys.MoveAccountUp.Help().Key + " reorder, the From picker's order · " + keys.Cancel.Help().Key + " back"},
				{"Identity editor", "From, Signature and HTML Signature (" + keys.AttachFile.Help().Key + " browses); a blank signature uses the account's; " + keys.Save.Help().Key + " keeps, " + keys.Cancel.Help().Key + " drops the changes"},
				{"SMTP User", "overrides the login for SMTP only (IMAP unaffected); blank falls back to Email / login — for a delegated/shared mailbox"},
				{"SMTP Password", "overrides the password for SMTP only (IMAP unaffected); blank reuses the account password; emptying it removes it; not used with OAuth"},
				{"Signature", "enter starts a new line in the account form; tab moves on"},
				{"HTML Signature", "optional .html file for the HTML part; " + keys.AttachFile.Help().Key + " browses"},
				{"Auth row", "when available, Gmail/Outlook: ‹ / › picks App password or OAuth sign-in"},
				{"Gmail OAuth", "paused pending Google approval; use a Google App Password"},
				{"OAuth TLS", "IMAP TLS required; SMTP uses STARTTLS or implicit TLS on port 465, including localhost"},
				{"Outlook OAuth", "works out of the box; TIDEMAIL_MS_CLIENT_ID for a device code"},
				{"App password", "Gmail: 2-Step Verification → App Passwords; Outlook: M365 only"},
				{"Exchange (on-prem)", "use Custom provider with your server + password (no OAuth)"},
				{"Delete confirm", "y/enter confirms; n/esc cancels"},
			},
		},
		{
			name: "Contact Manager Modal",
			entries: []helpEntry{
				{keys.Space.Help().Key, "select contact and advance"},
				{"c", "compose to selected contact(s)"},
				{"n", "new contact for compose autocomplete"},
				{keys.Edit.Help().Key, "edit selected contact"},
				{keys.Delete.Help().Key, "delete selected contact(s)"},
				{"f", "add addresses already seen in mail"},
				{"i/x", "import/export vCard name, email, phone, org, title, note (import: pick a file, or the first row to read every .vcf in a folder; . shows hidden files; cards without an email are counted, not saved)"},
				{"tab/↓ shift+tab/↑", "next/previous contact form field"},
				{"Seen picker", "type to filter; space selects; enter/a adds"},
				{"File picker", "enter opens/selects; h/left goes parent; letters jump"},
			},
		},
		{
			name: "Filters Modal",
			entries: []helpEntry{
				{"n", "new rule: build it by hand in a form (no AI), or with an AI provider set up, describe it in plain English; in a description type # to pick a tag or ! to pick a folder (↑/↓ choose, tab/enter insert, esc closes the list)"},
				{"Form", "tab/shift+tab next/previous cell, ↑/↓ row, ←/→ or enter change a choice, ctrl+d remove condition, ctrl+s review, esc back; tag and folder cells list matches; the rule's match count shows under the form"},
				{keys.Space.Help().Key, "enable or disable selected rule"},
				{"e", "edit selected rule in the form; saving replaces it in place (same position and on/off state)"},
				{"E", "reword selected rule: its description reopens and the AI rebuilds the rule"},
				{keys.Delete.Help().Key, "delete selected rule (press twice; any other key cancels)"},
				{"t", "test selected rule on its accounts' inboxes without changing mail"},
				{"r", "run selected rule on its accounts' inboxes"},
				{"a a", "run every enabled rule on all cached mail outside Trash (a second a confirms; any other key cancels)"},
				{"move", "new destination folders are created when the rule is saved"},
				{"Add tag", "tags matching mail on the server; type a new name after # (or in the form's Tag row) and choose + create tag; rules after it still run on the same mail"},
				{"J/K", "move selected rule down/up in priority"},
				{"Review: ctrl+s/enter", "save generated rule"},
				{"Review: r/a/e/f", "save+run, save+run all, edit text (or the form for a hand-built rule), edit in form"},
			},
		},
		{
			name: "Retention (Manage filters, Tab)",
			entries: []helpEntry{
				{"tab", "switch between Filters and Retention"},
				{"n / e", "new policy / edit the selected one: folder, age (14d, 4w, 6m), move to Trash, Archive or a folder, keep starred and unread (on by default)"},
				{"p / r", "preview what the selected policy would move, then enter/y moves it now and lets the policy run on its own; a policy never runs by itself until you agree"},
				{keys.Space.Help().Key, "turn the selected policy on or off"},
				{"l", "history of runs: what moved, what was kept, errors"},
				{keys.Delete.Help().Key, "delete the selected policy (press twice); its history stays"},
				{"never deletes", "mail only moves; age counts from the day the server received it; runs while TideMail is open; Settings → Filters → Run retention policies pauses all"},
			},
		},
		{
			name: "Settings Modal",
			entries: []helpEntry{
				{keys.Up.Help().Key + "/" + keys.Down.Help().Key, "move through sections or fields"},
				{keys.Right.Help().Key + "/" + keys.Enter.Help().Key, "enter selected settings section"},
				{keys.Left.Help().Key, "return from detail to sections"},
				{keys.Tab.Help().Key, "next field"},
				{"shift+tab", "previous field"},
				{keys.Space.Help().Key + "/" + keys.Enter.Help().Key, "toggle or activate focused setting"},
				{keys.Left.Help().Key + "/" + keys.Right.Help().Key, "change picker fields"},
				{keys.Save.Help().Key + "/f2", "save settings and close"},
				{"esc/q", "close from the section list; with unsaved changes it asks first: y/enter discard, ctrl+s save, esc/n keep editing"},
				{"Keyboard", "keymap (Standard or Vim style), Vim keys in compose, and your own shortcuts"},
				{"General", "browser command, downloads folder (where saving attachments and logs starts), quit confirmation, notifications, mouse"},
				{"Editor", "set compose keys and the " + keyText(keys.Undo) + " send delay"},
				{"CLI", "tidemail cli: quit after send, skip review, default signature (interactive use only)"},
				{"Personal dictionary", "Editor section: a adds a spell-check word, d removes the selected one, esc goes back"},
				{"Changelog", "read the bundled release notes; j/k or arrows scroll, PgUp/PgDn page, g/G jump to top/bottom"},
				{"Advanced → View Logs", "j/k or arrows scroll; c copies the whole log, s opens a folder browser to save it (chronological, oldest first)"},
				{"Support", "select Open or Copy link with arrows; Enter activates; ctrl+c copies"},
				{"Pane header bars", "show titles and shortcuts above panes; off restores one row and moves focused-pane details to the status bar"},
				{"Needs You / Waiting on Them in sidebar", "off hides that row from the sidebar; nothing is deleted"},
				{keys.Cancel.Help().Key, "back to sections, then cancel from the section list"},
				{"q", "discard and close from the section list"},
			},
		},
		{
			name: "Pickers And Overlays",
			entries: []helpEntry{
				{"Command palette", strings.ReplaceAll(keys.Command.Help().Key, "/", " or ") + " opens it (contextual commands in compose, summary, save attachments); in a vim compose body : is the editor's command line, so use " + plainKey(paletteKey(keys)) + " there"},
				{"Theme picker", "up/down previews; / searches; enter saves; esc cancels"},
				{"Move picker", "enter opens/moves; / filters all folders by fuzzy match (up/down, enter moves, esc back); n creates folder; h/left parent; letters jump"},
				{"Attach file", "enter opens dir/attaches file; h/left parent; . toggles hidden files; letters jump"},
				{"Save attachments", "enter opens/selects folder; h/left parent; . toggles hidden files; letters jump"},
				{"Summary overlay", keyText(keys.CopyText) + " copies; " + keyText(keys.SaveMD) + " saves .md; esc closes"},
				{"Search", keyText(keys.Search) + " opens a dedicated row above message subjects; type to search cached mail across all accounts, #tag matches classification or mail-tag names/keywords (typing # lists them: ↑/↓ choose, tab/enter insert, esc closes the list), from:/to:/cc:/subject: limit a word to a header (to: also covers Cc); quote names with spaces, enter keeps results (and remembers the search), " + keyText(keys.Search) + " edits again, esc exits; " + keyText(keys.ContentSearch) + " finds in content"},
				{keys.ServerSearch.Help().Key, "in message search (/), search mail servers for the current text; checks known folders except Drafts and downloads up to 25 matches per folder; Esc cancels"},
				{"Search history", "empty box lists recent searches; ↑/↓ choose, enter runs one, tab completes from the typed prefix, ctrl+d forgets one; palette: Clear search history"},
				{"Confirm dialogs", "enter/y confirms; esc/n cancels"},
			},
		},
		{
			name: "Mouse",
			entries: []helpEntry{
				{"enable", "Settings → General → Mouse support (off by default; keeps native text selection while off)"},
				{"click", "select a row or LINKS entry, or focus a pane; reader clicks never open links; click a search row to edit"},
				{"reader drag", "select text with Focus Line on/off; ctrl+c or y copies displayed line breaks; drag above/below to autoscroll; next click clears"},
				{"double-click", "expand/collapse a conversation parent; open a child, single message or draft; on a sidebar row, expand/collapse or sync like enter"},
				{"scroll wheel", "move three rows; reader clears link selection; keep pane focus"},
				{"right-click", "select the row and open a menu of its actions (folder, account, or message); enter or click runs one, esc closes"},
				{"modal hints", "click a footer hint (y confirm, esc cancel, " + keyText(keys.MaximizeCompose) + " maximize Compose) to press its key"},
				{"modal lists", "click a row to select it, click again to choose it; the wheel moves three rows"},
				{"settings", "click a section or field; toggles flip at once, pickers cycle and actions run on a second click"},
				{"modals", "clicks outside a modal never close it; esc does"},
				{"status bar", "click a bottom-bar action hint to press its key; search editing shows its own actions"},
			},
		},
		{
			name: "Security And Storage",
			entries: []helpEntry{
				{"keychain", "passwords / API keys / OAuth refresh tokens stored in system keychain"},
				{"password cmd", "account form: a command that prints the password (e.g. pass show mail/work); asked once per session, never saved"},
				{"config", "~/.config/tidemail/config.toml (no plain-text secrets after save)"},
				{"secrets", "passwords, API keys, and OAuth tokens are redacted from errors/status"},
				{"Settings", "display, AI, updates, the changelog, and desktop notifications live in settings"},
				{"Notifications", "Linux: Read or click opens the first unread message; dismiss to ignore; closes once read, deleted, archived, or moved. Hyprland and KDE Plasma 6 raise TideMail when the terminal window is unambiguous and becomes active; dialogs wait"},
			},
		},
		{
			name:        "Guides",
			gapBefore:   true,
			opensGuides: true,
			entries: []helpEntry{
				{"g in Help", "switch between shortcuts and guides"},
				{"/", "search guide titles and text; Enter keeps the results, Esc clears"},
				{"↑↓ · → · ←", "choose a guide, read it, return to the list; ← in the list goes back to the shortcuts"},
				{"PgUp/PgDn", "scroll a page; Home and End jump to the top and bottom"},
				{"n / N", "next or previous match in the selected guide"},
				{"Tab / Shift+Tab", "select the next or previous link while reading"},
				{"Enter", "follow the selected link; Backspace returns to the previous guide"},
				{"o", "open this guide online with screenshots and diagrams"},
			},
		},
	}
}

// filterHelpSections is the help to show for query: what was found, best match
// first, then the same entries under their own sections. It also returns how
// many entries matched.
func filterHelpSections(sections []helpSection, query string) ([]helpSection, int) {
	if strings.TrimSpace(query) == "" {
		return sections, 0
	}
	var topics []helpsearch.Topic
	for _, s := range sections {
		for _, e := range s.entries {
			topics = append(topics, helpsearch.Topic{Section: s.name, Key: e.key, Text: e.desc})
		}
	}
	pages := helpsearch.Pages(topics, query)
	if len(pages) == 0 {
		return nil, 0
	}
	count := len(pages[0].Topics)
	if pages[0].Name == sections[0].name { // only filler words: everything
		count = len(topics)
	}
	var out []helpSection
	for _, p := range pages {
		s := helpSection{name: p.Name}
		for _, t := range p.Topics {
			s.entries = append(s.entries, helpEntry{key: t.Key, desc: t.Text})
		}
		out = append(out, s)
	}
	return out, count
}

// helpSectionLines renders one section: its title, then a row per entry. With
// wrap, long descriptions continue on following lines instead of being cut off.
func helpSectionLines(s helpSection, width int, chrome managerChrome, wrap bool) []string {
	keyW := min(20, max(8, width/3))
	descW := max(1, width-keyW)
	lines := []string{renderSoftGroupTitle(s.name, width, chrome)}
	for _, e := range s.entries {
		parts := []string{e.desc}
		if wrap {
			parts = strings.Split(wrapWords(e.desc, max(1, descW-1)), "\n")
		}
		for i, part := range parts {
			k := ""
			if i == 0 {
				k = e.key
			}
			keyCell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.text).Width(keyW).Render(truncate(" "+k, max(1, keyW-1)))
			descCell := lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Render(part)
			if !wrap {
				descCell = truncateStyled(descCell, descW, chrome.baseBg)
			}
			lines = append(lines, keyCell+padStyled(descCell, descW, chrome.baseBg))
		}
	}
	return lines
}

// renderHelp renders every section (filtered by query) as one scrolling text.
func renderHelp(width int, styles Styles, keys KeyMap, query string) string {
	sections, matchCount := filterHelpSections(helpSections(keys), query)
	query = strings.TrimSpace(strings.ToLower(query))

	chrome := newManagerChrome(width, styles.Theme, styles.PlainUI)
	contentW := max(1, width)
	blank := lipgloss.NewStyle().Background(chrome.baseBg).Width(contentW).Render("")

	var lines []string
	if query != "" {
		summary := fmt.Sprintf("%d shortcuts match %q.", matchCount, query)
		if matchCount == 0 {
			summary = fmt.Sprintf("No shortcuts match %q.", query)
		}
		lines = append(lines, padStyled(lipgloss.NewStyle().Background(chrome.baseBg).Foreground(chrome.muted).Render("  "+summary), contentW, chrome.baseBg), blank)
	}
	for _, s := range sections {
		// The status-bar intro is prose; wrap it rather than clip the sentence.
		lines = append(lines, helpSectionLines(s, contentW, chrome, s.name == "Status bar")...)
		lines = append(lines, blank)
	}
	content := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	return lipgloss.NewStyle().Background(chrome.baseBg).Width(width).Render(content)
}

// helpLayout is the two-pane overlay's geometry: a category list on the left,
// the selected category on the right.
func helpLayout(termW, termH int) (winW, leftW, rightW, paneH int) {
	winW = max(30, min(termW-6, 104))
	leftW = 24
	if winW < 70 {
		leftW = 18
	}
	rightW = max(10, winW-leftW-1)
	winH := min(termH-4, 38)
	paneH = max(1, winH-4) // title line + bottom border + blank + footer
	return
}

// renderHelpCategories draws the left pane: one row per section (plus an empty
// row above any section marked gapBefore), the selected one marked, scrolled
// so it stays visible.
func renderHelpCategories(sections []helpSection, cat int, focused bool, width, height int, chrome managerChrome) string {
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	blank := padStyled(base.Render(""), width, chrome.baseBg)
	rows := make([]string, 0, len(sections)+1)
	selRow := 0
	for i, s := range sections {
		if s.gapBefore && i > 0 {
			rows = append(rows, blank)
		}
		label := truncate(s.name, max(1, width-4))
		var row string
		switch {
		case i == cat && focused:
			row = padStyled(base.Foreground(chrome.accent).Bold(true).Render(" ▸ "+label), width, chrome.baseBg)
		case i == cat:
			row = padStyled(base.Foreground(chrome.text).Bold(true).Render(" ▸ "+label), width, chrome.baseBg)
		default:
			row = padStyled(base.Foreground(chrome.muted).Render("   "+label), width, chrome.baseBg)
		}
		if i == cat {
			selRow = len(rows)
		}
		rows = append(rows, markHit("helpcat:"+strconv.Itoa(i), row))
	}
	start := 0
	if selRow >= height {
		start = selRow - height + 1
	}
	rows = rows[start:min(len(rows), start+height)]
	for len(rows) < height {
		rows = append(rows, blank)
	}
	return strings.Join(rows, "\n")
}

// helpPaneContent is the right pane's text for the selected section.
func helpPaneContent(sections []helpSection, cat int, query string, width int, chrome managerChrome) string {
	base := lipgloss.NewStyle().Background(chrome.baseBg)
	if len(sections) == 0 {
		lines := []string{fmt.Sprintf("  No shortcuts match %q.", strings.TrimSpace(query)), "", "  Try one plain word, like attach or delete."}
		for i, l := range lines {
			lines[i] = padStyled(base.Foreground(chrome.muted).Render(truncate(l, width)), width, chrome.baseBg)
		}
		return strings.Join(lines, "\n")
	}
	return strings.Join(helpSectionLines(sections[min(max(cat, 0), len(sections)-1)], width, chrome, true), "\n")
}
