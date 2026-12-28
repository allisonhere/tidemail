# Searching mail

Press `/` to search, `u` to show unread mail, and `t` to place starred messages
first. As you type, TideMail searches the subjects, senders, recipients, and
bodies of cached mail across all accounts and folders. Saving Settings refreshes
the results for an open search.

## Search the servers

To find older mail that has yet to download, search the mail servers: press `/`,
type your query, then press `Ctrl+G`. With mouse support on, you can click
**search servers** in the status bar instead. You can also run **Search mail
servers for the current query** from the command palette after pressing Enter.
`Ctrl+G` searches servers only while message search is open (in Compose it runs
the grammar check).

![Search cached mail with /, search servers with Ctrl+G, or edit the query to return to cached results.](images/searching-mail-1.svg)

TideMail sends the query as text to each configured account's known mail folders,
skipping Drafts. Server matching depends on the provider and treats local
operators like `#tags` and `from:` as text, so plain words work best. It
downloads up to 25 of the newest matches per folder without marking them read.

The status bar shows **Searching servers…** and then **Server search**, noting how
many folders were unavailable or limited to 25. The list then shows the server's
matches. If they were all downloaded already, it can look much like the cached
results. Each folder has 20 seconds to answer and the whole search has two
minutes. If no folder can be searched, the cached results come back with an error.
Editing the query resumes cached search. Esc exits and cancels an in-progress
search.

## Search one header

Limit a word to one header with an operator: `from:`, `to:`, `cc:`, or
`subject:`. `to:work@example.com` finds mail addressed to that address in either
To or Cc, which separates a shared inbox such as iCloud+ custom domains; `cc:`
matches Cc alone. Put a value with spaces in quotes, as in `from:"Jo Smith"`.
A complete address matches exactly, while a name matches as you type
(`from:pat` finds `pat@...` and `Patricia`). Operators combine with each other,
with words, and with `#tags`: `to:work@example.com invoice #billing`. They match
the headers stored with cached mail, so an address that appears only in Bcc is
not found.

## Search history

**Search history.** Pressing `Enter` to keep a search remembers it (the last 30,
newest first, stored locally in TideMail's database, never sent anywhere). With
an empty search box the message list shows your recent searches: `↓` / `↑` move
through them (or click one to highlight it) and `Enter` runs the highlighted one; `↑` from the first entry goes
back to typing. After you have typed something, `↑` or `↓` opens the list
filtered to entries that start with your text, and `Tab` completes the box from
the newest matching entry (or the highlighted one) so you can edit it before
pressing `Enter`. `Ctrl+D` forgets the highlighted entry. Typing closes the list
and shows live results again. Run **Clear search history** from the command
palette to forget everything. Escaping out of a search does not remember it.

## Search by tag

Type `#` and a tag name to search by the tags shown on message rows:
`#github`, `#billing`, or any other category, and `#reply`, `#urgent`, or
`#important`. Tags match as you type (`#git` already finds `#github`), several
tags must all match, and they combine with words: `invoice #billing` finds
billing mail mentioning an invoice. Mail tags also match their IMAP keyword or
local name: `#$label4` or `#"To Do"`. Quote names containing spaces or punctuation.
Typing `#` opens a list of the tags you can use, each in its own color: keep typing
to narrow it, `↑`/`↓` choose, `Tab` or `Enter` insert the tag, and `Esc` closes the
list. Your corrections count, so a recategorized message is found under its new tag.

## Cached mail and sync limits

By default, search only reaches mail TideMail has cached. The first sync fetches the 100
most recent inbox messages and 25 messages from other folders, whose attachments
can make each batch much larger. Moving down past the last message in a folder
pulls the next 100 from the server, so you can page back as far as it goes.
Incremental sync also fetches at most 100 messages per page and continues through
the backlog automatically, keeping its previous sync watermark until complete.
