# Contacts

TideMail keeps its own address book. Compose suggests its contacts as you type
a recipient, before addresses it has only seen in your mail.

Press `C` to open Contacts.

## Add, edit and delete contacts

| To | Press |
| --- | --- |
| Add a contact | `n` |
| Edit the selected contact | `e` |
| Delete the selected contacts | `d`, then confirm |
| Select several contacts | `Space` on each |
| Write to the selected contacts | `c` |
| Close Contacts | `Esc` |

A contact has a name, an email address, a phone number, an organization, a
title and a note. Only the email address is required. In the form, `Tab` or `↓`
moves to the next field, `↑` to the previous one, `Enter` saves and `Esc`
cancels.

Adding an address you already saved fills in missing details, but never
blanks a saved name. Edit the contact to clear a detail.

## Add people from your mail

Press `f` to see the addresses found in your mail that are not contacts yet.
Type to narrow the list by name or address, select people with `Space`, and
press `Enter` to add them.

## Import and export vCards

TideMail reads and writes vCard (`.vcf`) files, the format most address books
and phones use. Names, email addresses, phone numbers, organizations, titles
and notes are kept.

**Import.** Press `i` and choose a `.vcf` file. To read a whole address book at
once, such as a vdirsyncer or Nextcloud folder, choose the first row, **import
every .vcf file in this folder**. Subfolders are not searched. Press `.` to show
hidden files and folders such as `~/.contacts`, and `←` to go to the parent
folder. A card with no email address can't be saved, so the import tells you
how many it skipped. A file that can't be read is counted without stopping the
rest.

**Export.** Press `x`, open the folder you want, and choose **select this
folder**. TideMail writes every contact to `contacts.vcf` there, readable only by
you. If that file already exists it is kept, and the new one is named
`contacts (1).vcf`.

## Contacts in compose

Start typing in To, Cc or Bcc and TideMail suggests matching contacts first,
then addresses gathered from your mail. A name containing a comma, such as
"Doe, John", is inserted in quotes so the recipient stays valid, and a comma
inside quotes does not split the recipient you are typing.

## Other address books

To search an address book TideMail does not hold (CardDAV, khard and the like),
install a plugin that declares the `contacts_read` permission. Name it with
`provider = "<plugin id>"` under `[contacts]` in `config.toml`, then press
`Ctrl+T` in To, Cc or Bcc. The text you typed goes to the plugin, and its
matches join the suggestions. They are never saved, and nothing runs while you
type. See [Plugins](plugins.md).
