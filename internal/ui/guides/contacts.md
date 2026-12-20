# Contacts

Press `C` to open Contacts. Press `n` to add someone, `f` to browse addresses
found in your mail, `i` to import vCards, or `x` to export `contacts.vcf`.
Select contacts with `Space`, then press `c` to write to them.

In the import picker, choose a `.vcf` file, or choose the first row, **import
every .vcf file in this folder**, to read a whole address book at once (a
vdirsyncer or Nextcloud folder, for example). Subfolders are not searched. Press
`.` to show hidden files and folders such as `~/.contacts`. A card with no email
address cannot be saved, so the import tells you how many it skipped, and a
file that cannot be read is counted without stopping the rest.

Compose suggestions show saved contacts before addresses gathered from your
mail. A name containing a comma, such as "Doe, John", is inserted in quotes so
the recipient stays valid, and a comma inside quotes does not split the
recipient you are typing. To search an address book TideMail does not hold (CardDAV, khard and the
like), install a plugin that declares the `contacts_read` permission, name it
with `provider = "<plugin id>"` under `[contacts]` in `config.toml`, then press
`Ctrl+T` in To, Cc or Bcc. The text you typed goes to the plugin, and its
matches join the suggestions. They are never saved, and nothing runs while you
type. vCard imports and exports include names, email addresses, phone numbers,
organizations, titles, and notes. Adding or importing an address you already
saved fills in missing details but never blanks a saved name; edit the contact
to clear it.
