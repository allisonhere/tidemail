# Sending identities

An identity is another From address on an account that has signatures of its
own, like Thunderbird's identities. Use one when a single mailbox sends for
several businesses or roles and each needs its own signature. It stays one
account: the mailbox syncs once, and there is one entry in the sidebar.

In **Accounts → Edit → Sending identity**, move to **Identities** (under
**Email Alias**) and press `Enter`. The list shows each identity's address and
which signatures it sets:

- `a` adds an identity, and `e` or `Enter` edits the selected one.
- `d` removes it after asking; `y` confirms.
- `Shift+J` and `Shift+K` move it down and up. The order is the order of the
  compose From picker.
- `Esc` goes back to the account form.

The editor has three rows. **From** is the address the identity sends as.
**Signature** is a multi-line box like the account's: `Enter` makes a new line.
**HTML Signature** takes an `.html` file; press `Alt+F` to browse. Leave either
signature blank to use the account's for that part. `Ctrl+S`, or `Enter` on the
last row, keeps the identity, and `Esc` drops the changes you made to it.

The editor refuses a From that is not one email address, that is the account's
own From (or its login, when From is blank), that is already an **Email Alias**,
or that another identity uses. Addresses are compared without display names or
case. An HTML file goes through the same checks as the account's
[HTML signature](configuration-files.md).

Identity changes are kept with the account form and saved with `Ctrl+S` like
every other field; `Esc` on the form discards them. Saving checks the identities
again, since the From or the aliases may have changed in the meantime.

In compose, identities appear in the From picker after the account's aliases.
Sending as one places its signature at the `⁂` marker. A reply to mail
addressed to an identity selects it, and reply all leaves your identities off
Cc. **Email Alias** addresses keep the account's signature. Your mail provider
must permit sending from each identity's address.

In `config.toml` an identity is an `[[account.identity]]` table under its
account. See [Configuration files](configuration-files.md).

If a send as an identity fails with an error such as `550 Verification failed
for <name@example.com> … Sender verify failed`, the mail server does not accept
that address as a sender: it checks that the address exists on its own domain.
Create the address at your provider first (a mailbox, a forwarder, an alias or
a verified "send mail as" address, depending on the provider), or give the
identity an address that already exists. The message stays in the **Outbox**
as a failed send; press `O` to open it and `r` to retry once
the address works. TideMail cannot tell ahead of time whether the provider will
accept an address, so the editor checks only that it is a valid, unused address.
