# PGP (GnuPG)

PGP decrypts and verifies mail you receive, and signs and encrypts mail you send, using your own GnuPG keyring.

## At a glance

| | |
|---|---|
| **Plugin id** | `pgp` |
| **Version** | 0.1.0 |
| **What it reads** | The encrypted or signed part of a message, when you press `D` on it. The content of a message you send, when Sign or Encrypt is on. Permissions: `message_raw` and `message_compose`. |
| **Network** | No network permission. The plugin runs `gpg` on your computer and turns off key-server lookups. |
| **What it writes** | No tags or annotations. It returns the decrypted text, a signature verdict, or the signed/encrypted form of an outgoing message. It never changes stored mail. |
| **Needs** | GnuPG 2.x (`gpg` on your `PATH`), your secret key, and the public keys of the people you write to. A graphical pinentry for passphrases. |

## What it does

TideMail does the mail parsing. It hands the plugin only the bytes to check or protect. The plugin runs `gpg` against your keyring and returns the result. No key leaves GnuPG.

**Reading.** Press `D` on an encrypted or signed message. TideMail fetches that one message from the server, passes the protected part to the plugin, and shows the result under the date line:

![A PGP-encrypted message after pressing D, showing the decrypted text and a good-signature line](images/plugin-pgp-decrypted.png)

*An encrypted, signed message after `D`: "PGP: decrypted · good signature from Sam Okafor".*

If the message was changed after it was signed, the line turns red:

![A signed message whose text was altered, showing a BAD SIGNATURE line](images/plugin-pgp-bad-signature.png)

*A signed message that was altered after signing: "PGP: BAD SIGNATURE: the message may have been altered".*

**Sending.** In compose, `Alt+S` turns signing on and `Alt+E` turns encryption on. When you send, the plugin signs or encrypts first, and only then is the message queued:

![The compose window with the Sign and Encrypt toggles both on](images/plugin-pgp-compose.png)

*Compose with both toggles on. The footer shows "PGP encrypt: on — subject not encrypted" and `Sign ●` / `Encrypt ●`.*

## Install

Open **Settings → Plugins** (or the command palette's **Browse available plugins…**), press `b`, select "PGP (GnuPG)" and press `i`. TideMail asks first and shows the permissions. It checks the download's checksum and never runs the plugin while installing. See [Plugins](plugins.md) for the full catalog flow.

To install by hand, build it and copy the files to `~/.config/tidemail/plugins/pgp/`:

```sh
cd plugins/pgp
go build -o tidemail-plugin-pgp .
mkdir -p ~/.config/tidemail/plugins/pgp
cp tidemail-plugin-pgp plugin.toml ~/.config/tidemail/plugins/pgp/
```

Restart TideMail after a manual install.

Plugin permissions are not an OS sandbox. Install only plugins you trust. See [Plugin security](plugin-security.md).

![The plugin list entry for PGP with its permissions](images/plugin-pgp-plugin-list.png)

*Command palette → Plugins (experimental). PGP shows ✓ Decrypt/verify received mail and ✓ Sign/encrypt outgoing mail. Everything else, including Network, is ✗.*

## Using it

This is a quick tour. [PGP encryption and signing](pgp-encryption-and-signing.md) covers every detail, including what to check before you send encrypted mail.

**Read protected mail**

1. Select an encrypted or signed message in the list.
2. Press `D`. You can also use **Decrypt / verify (PGP)** in the command palette. The hint `D decrypt / verify (PGP)` appears in the status bar while a PGP plugin is installed.
3. GnuPG may ask for your passphrase through pinentry.
4. The reading pane shows the text and one of these lines, taken from TideMail's source:
   - `PGP: decrypted · good signature from <signer>`
   - `PGP: BAD SIGNATURE: the message may have been altered`
   - `PGP: signed with a key you don't have`
   - `PGP: signature from an expired key`
   - `PGP: not signed`
   - the plugin's own reason if it cannot decrypt, for example you do not have the secret key

Decrypted text is kept in memory only. It is not saved to the database or the search index, and it is gone when you quit. Press `D` again after a restart.

An encrypted PGP/MIME message has no text of its own. Until you press `D`, the pane says `This message is PGP-encrypted. Press D to decrypt it.`

**Send protected mail**

1. In compose, press `Alt+S` to sign and `Alt+E` to encrypt. `F8` and `F9` also work. Both are in the command palette too. The toggles start off for each new message.
2. Press `Ctrl+S` to send.
3. If anything fails, nothing is sent and compose stays open. A missing recipient key, a cancelled passphrase prompt and a plugin error all stop the send with the reason. TideMail never falls back to sending the message unprotected.

For encryption you need a public key for every recipient (To, Cc and Bcc) and your own key under the address you send from. Encrypted mail is also encrypted to you, so your Sent copy stays readable. See [Writing mail](writing-mail.md) for the compose basics.

The queued message holds the protected form. In the test below, the SMTP server was missing on purpose, so the send stayed in the Outbox. The ciphertext in the queue decrypted with the sender's test key and carried a good signature:

![The Outbox showing the queued encrypted message with a connection error](images/plugin-pgp-outbox.png)

*The Outbox after sending with Sign and Encrypt on. The sandbox has no SMTP server, so the error is expected; the point is that the plugin ran and the message was queued.*

## Settings

Open **Settings → Plugins**, select PGP and press `s`.

![PGP plugin settings showing Key trust set to gpg](images/plugin-pgp-settings.png)

*The plugin's only setting.*

| Key | Label | Options (default) | Meaning |
|---|---|---|---|
| `trust` | Key trust | `gpg`, `always` (`gpg`) | `gpg` follows GnuPG's own trust rules, so recipients' keys must be signed or trusted. `always` encrypts to any key in your keyring. |

With `always`, the plugin runs gpg with `--trust-model always`. Use it only if you check keys some other way.

## Privacy and permissions

`plugin.toml` declares exactly two permissions:

- `message_raw`: when you press `D`, TideMail sends the plugin the encrypted or signed part of that message.
- `message_compose`: when you send with Sign or Encrypt on, TideMail sends the plugin the content of the outgoing message.

Both are checked before the plugin process starts. They are the two permissions that let a plugin see message content, so grant them only to a plugin you trust. The plugin sees the protected part of messages you open with `D`, and the content of messages you send with Sign or Encrypt on. It does not see other mail. It declares no network, tag, contact or query permission.

Other facts from the plugin and the guide:

- The plugin has no network permission. It starts `gpg` with `--no-auto-key-retrieve` and `--no-auto-key-locate`, so GnuPG does not look keys up on its own.
- Your private key stays in GnuPG. The plugin never gets it.
- The subject and the From, To and Date headers are not encrypted. Only the body and attachments are.
- Encrypted mail is addressed to every recipient including Bcc, and PGP messages name the keys they were encrypted to. Avoid Bcc on mail you want to keep private.
- While you compose and while a message waits in the Outbox, TideMail's local database keeps the plain text of the draft. It is deleted once the message is sent.
- Passphrases come from GnuPG's pinentry, not from TideMail. The plugin has up to 120 seconds (`timeout` in `plugin.toml`) for you to answer.

See [Plugin permissions](plugin-permissions.md) and [Plugin security](plugin-security.md).

## Limits

- No key management. Use `gpg` to create, import and trust keys.
- No key-server lookups. A recipient's key must already be in your keyring.
- Attachments inside an encrypted message are not available yet. TideMail lists their names only.
- Encrypted mail is not searchable, because decrypted text is never stored.
- The passphrase prompt needs a graphical pinentry, or a gpg-agent that has the passphrase cached. A terminal pinentry cannot draw over TideMail and fails with an error.
- `tidemail send` on the command line does not sign or encrypt.
- A message can only be decrypted when TideMail can fetch it from the server. Messages with no server fail with "this message can't be fetched from a server".
- Only one PGP plugin is used: the first installed plugin, by id, that declares the permission.

## About the screenshots

The screenshots come from a throwaway sandbox profile with fictional mail and throwaway GnuPG keys for Alex (alex@example.com) and Sam (sam@example.net). The protected messages were made with `gpg` and served by a local test IMAP server, because `D` fetches the message from the server. The "BAD SIGNATURE" message is a signed message whose text was changed after signing. No real mail or keys were used.

## Source

[github.com/allisonhere/tidemail-plugins/tree/main/plugins/pgp](https://github.com/allisonhere/tidemail-plugins/tree/main/plugins/pgp)
