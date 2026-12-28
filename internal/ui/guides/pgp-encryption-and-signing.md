# PGP encryption and signing

TideMail can read and send PGP mail (the PGP/MIME and inline formats) through a
**PGP plugin**. TideMail does not contain any cryptography itself: the plugin
runs your own GnuPG against your own keyring, so your private key never goes
near TideMail. A plugin that is allowed to do this declares the `message_raw`
(read) and `message_compose` (send) permissions, shown in the plugin list as
✓ Decrypt/verify received mail and ✓ Sign/encrypt outgoing mail. Only install
one you trust: while it is doing its job it sees the part of the message it is
working on.

TideMail's plugin repository has a ready-made one, `pgp`: install it
from **Settings → Plugins → `b`**. It needs `gpg` (GnuPG 2.x) installed, with
your key and the keys of the people you write to in your keyring.

**Reading.** A message that contains PGP data shows
`PGP-protected message. Press D to decrypt or verify.` under its date line, and
`D decrypt` appears in the key hints at the bottom while it is selected. An
encrypted message has no readable text of its own, so where "No message body."
would be, the pane says `This message is PGP-encrypted. Press D to decrypt it.`
(or, without a PGP plugin, where to get one: Settings → Plugins → `b`).
Press `D` (or choose **Decrypt / verify (PGP)** in the command palette). TideMail
fetches that one message, hands the encrypted or signed part to the plugin,
and shows the result in the reading pane with a line such as
`PGP: decrypted · good signature from Ann <ann@example.com>`. The line says
`BAD SIGNATURE` if the message was changed after it was signed, tells you when
it is signed with a key you don't have, warns `SIGNATURE NOT CHECKED` if the
plugin gives no result for a signed message, and shows the plugin's reason if it
can't decrypt (for example, you don't have the secret key). Decrypted text is
kept in memory only: it is not saved to TideMail's database or search index and
is gone when you quit, so encrypted mail is not searchable and you press `D`
again after restarting. Attachments inside an encrypted message are not
available yet.

**Sending.** In compose, press `Alt+S` to sign and `Alt+E` to encrypt (also in
the command palette; `F8` and `F9` work too if your terminal or desktop doesn't
claim them). Each press shows `PGP encrypt: on` (or `sign`, or `off`) on the
footer's state line; turning encryption on adds a reminder that the subject is
not encrypted. The `⌥S Sign` and `⌥E Encrypt` toggles at the right of that line
show `●` when on and `○` when off, and stay visible beside long messages. If you see no message, the
key never reached TideMail; use the palette instead. They start off for new
messages and are restored when you reopen a saved draft. A reply or reply all to an
encrypted message starts with Encrypt on, and the footer says
`PGP encrypt: on, the original was encrypted`; `Alt+E` turns it off for that reply. When you press send, the plugin signs or encrypts first (your
passphrase prompt may appear then), and only then is the message queued, so
the Outbox, retries and the copy in your Sent folder all hold the protected
form. **If anything goes wrong, nothing is sent**: a recipient you have no key
for, a cancelled passphrase prompt or a plugin error stops the send with the
reason, and compose stays open. TideMail never falls back to sending the
message unprotected. Encrypted messages are also encrypted to you, so you can
read your own Sent copy. Editing a queued message brings its toggles back.

**Before you send encrypted mail.** Encryption needs three things on your
computer; if one is missing, nothing is sent and the status line says which:

1. **A public key for every recipient** (To, Cc and Bcc) in your GnuPG keyring.
   Check with `gpg --list-keys ADDRESS`. Fetch a missing one with
   `gpg --locate-keys ADDRESS` (it tries the recipient's domain and key
   servers), or import a key they sent you with `gpg --import FILE.asc`. If
   there is no key, `Alt+E` turns encryption off for that message. TideMail
   shows `Not sent: no PGP key for ADDRESS`.
2. **Your own key, under the address you send from.** A key only matches the
   addresses on it. To use another address of yours, add it:
   `gpg --quick-add-uid KEYID "Your Name <address>"` (this asks for your
   passphrase), then re-publish your public key if you shared it.
3. **A graphical pinentry** to ask for your passphrase (GNOME, KDE and
   Omarchy ship one; GnuPG picks it, TideMail does not). If a prompt looks
   broken, check `pinentry-program` in `~/.gnupg/gpg-agent.conf`, then run
   `gpgconf --reload gpg-agent`. `gpg-agent` remembers your passphrase for a
   few minutes, so you are not asked on every message.

Things to know:

- The **subject and the From/To/Date headers are not encrypted**; only the
  body and attachments are (this is how PGP/MIME works). Keep secrets out of
  the subject line.
- Encrypted mail is addressed to **every recipient including Bcc**, and PGP
  messages name the keys they were encrypted to, so a Bcc recipient's key can
  be recognized by the other recipients. Avoid Bcc on encrypted mail you want
  to keep private.
- While you compose, and while a message waits in the Outbox, TideMail's local
  database keeps the plain text of your draft (it is deleted once the message
  is sent). A draft you set to sign or encrypt stays only on your own computer:
  it is never uploaded to the server's Drafts folder, whatever the draft sync
  setting says.
- `tidemail send` on the command line does not sign or encrypt.
- Your passphrase prompt comes from GnuPG's pinentry, which must be graphical
  or served by an agent that has your passphrase cached; a terminal pinentry
  cannot draw over TideMail and fails with a clear error.
- Key trust follows GnuPG's rules by default, so a recipient's key must be
  signed or trusted. In the plugin's settings, **Key trust → always** encrypts
  to any key in your keyring.
