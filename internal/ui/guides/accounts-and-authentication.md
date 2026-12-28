# Accounts and authentication

TideMail stores IMAP and SMTP passwords, AI API keys, OAuth refresh tokens, and
the secret of your own Google client, if you set one up, in the system keychain. It uses `secret-tool` on Linux and the `security`
command (Keychain) on macOS. When TideMail starts, it loads any blank
password, API key, or refresh token from the keychain. If the keychain asks you
to unlock it or to allow the read, TideMail waits up to a minute for your answer
before its screen appears, and says so in the terminal. Cancel the prompt to
start without saved passwords. Saving Settings moves
loaded secrets into the keychain and clears them from the config file.
With GNOME Keyring, TideMail asks you to unlock it only if it has a secret saved
there or is about to save one. When you save a password or API key, TideMail waits
up to a minute for you to unlock the keyring, or to choose a password for a new one.
If it stays locked, the password is saved in the config file as plain text and
TideMail says so; save the account again with the keyring unlocked to move it.
To never use the keychain, start TideMail with
`TIDEMAIL_DISABLE_KEYRING=1`; secrets are then kept in the config file.
The key for an **OpenAI-compatible** server is kept per address: a key saved for
`https://openrouter.ai/api/v1` is only ever sent there, and pointing the provider
at another server looks up that server's own key instead.

Headless commands, including `tidemail send` and `tidemail outbox process`,
also save rotated OAuth refresh tokens to the keychain. If a replacement token
cannot be saved, authentication reports an error instead of continuing silently.
Keep credential storage available when running these commands unattended.

If `secret-tool` is unavailable on Linux, or `security` can't reach an
unlocked keychain on macOS, TideMail writes these secrets to
`~/.config/tidemail/config.toml`. Keep that file private. On macOS, a password
or API key longer than about 3,000 bytes can't be handed to `security` and
stays in that file too. Windows has no keychain support yet, so it always stores these
secrets in `%USERPROFILE%\.config\tidemail\config.toml`.

## App passwords and sign-in

- Gmail: Google Account → Security → App passwords (requires 2-Step Verification)
- Outlook.com / Microsoft 365 / Exchange Online: OAuth only — pick the **Outlook**
  provider and sign in (below); Microsoft no longer accepts passwords here
- Yahoo: Account Security → Generate app password
- iCloud: Apple ID → Sign-In and Security → App-Specific Passwords
- On-premises Exchange or any other server: **Custom** provider with your normal
  username and password (basic auth over TLS)

If you expose an app password, revoke it and create a new one.

**Reading passwords from a password manager.** Instead of storing a password,
an account can name a command that prints it, like msmtp's `passwordeval`. In
the account form, type the command in the **Password cmd** row under
**Password**, for example `pass show mail/work`, and leave **Password** empty.
If SMTP uses a separate password, use the **SMTP Pass cmd** row under
Advanced. In `config.toml` these are `password_command` and
`smtp_password_command`:

```toml
[[account]]
name = "Work"
user = "me@example.com"
password_command = "pass show mail/work"
smtp_password_command = "pass show mail/work-smtp"   # optional
```

TideMail runs the command with `sh -c` (`cmd /C` on Windows) and uses the
first line it prints, so `pass show` works as it is, notes included. Any tool
with a command line works the same way: `rbw get`, `bw get password`,
`op read op://Private/Mail/password`, `secret-tool lookup …`, or a script of
your own.

TideMail asks for each password once per session:

- **When TideMail starts**, it runs the commands before the screen opens, so a
  terminal pinentry or password prompt works normally. TideMail first says
  which account the password is for, so you know whose prompt follows.
- **`tidemail` commands** run a password command only when they connect to
  the server, for example to send. Commands that read the local cache, such as
  `tidemail messages` or `tidemail accounts list`, never run it, so an AI agent
  that reads your mail does not wake your password manager.
- **The password is kept in memory** for the rest of the session. Connections
  that start together share one run, so you see one unlock prompt, not one for
  each connection.
- **If the server rejects the password**, TideMail forgets it and runs the
  command again at the next connection. A password you change in your password
  manager is picked up without a restart.
- **If the command fails**, for example because you cancelled the unlock
  prompt, background sync waits 30 seconds before it asks again. Saving or
  testing the account in the form always runs the command again.
- **When you save or test the account in the form**, the command runs behind
  the TideMail screen first. If it fails there, for example because it asks
  for a passphrase on the terminal, the screen steps aside, the command runs
  again with the terminal, and the screen comes back. So
  `openssl enc -d -aes-256-cbc -pbkdf2 -in pass.txt.enc` or
  `gpg --decrypt pass.txt.gpg` with a terminal pinentry works there too.

The command has two minutes to finish. A command that runs later in the
session, after a rejected password, has no terminal, because the TideMail
screen is using it. A command that needs to ask on the terminal fails at once
then, and the account shows its error: press `M`, open the account and press
**Test** or save it to enter the passphrase, or restart TideMail. A graphical
pinentry still works at any time.

The command takes precedence over a saved password. The password it prints is
never written to the keychain or `config.toml`. If the command fails or prints
nothing, TideMail does not fall back to an old saved password: the account's
connection error gives the command's error, and the account cannot connect
until you fix the command (press `M` and edit the account). A failed SMTP
password command also does not fall back to the account password. While a
command is set, the form never shows the password it printed, and the
**Password** row is not used. Password commands have no effect with OAuth
sign-in.

**Typing a password in a window of its own (optional).** On the account form,
press `Alt+P` on the Password row to enter the password in your desktop's
native dialog (`zenity` or `kdialog`, whichever is installed) instead of the
terminal field. The password never appears in a command line or log, and
Cancel leaves the stored password unchanged. The dialog is not offered over
SSH, without a display, or when neither program is installed; the terminal
field always works.

Gmail currently requires an app password while Google approval is pending. Turn
on 2-Step Verification, generate one at
[myaccount.google.com/apppasswords](https://myaccount.google.com/apppasswords),
then paste it into the password field in the account manager (`M`) and save with
`Ctrl+S`.

## Gmail OAuth sign-in

Google OAuth is temporarily unavailable while TideMail's Google app awaits
approval. The account form and a first install both call this out. Use a Google
App Password instead.

An account that already signs in with Google keeps working until Google ends that
sign-in, which can happen after 7 days. TideMail then says **Google sign-in
ended**, and the account needs an App Password: press `M`, choose the account,
press `e`, enter the App Password in **Password** and save with `Ctrl+S`.

Developers can preview the Gmail App Password-only account form without changing
saved credentials:

```sh
go run . --disable-google-oauth
```

See [Development flags](development-flags.md) for the behavior and other UI preview options.

## Outlook OAuth sign-in

The **Outlook** provider covers Outlook.com, Hotmail/Live, and Microsoft 365 /
Exchange Online mailboxes. Microsoft retired basic auth for all of these, so the
account signs in with OAuth. TideMail
uses Mozilla Thunderbird's shared public client ID, which is already consented
for IMAP/SMTP and needs no verification.

1. In the account manager, add an account with provider **Outlook**, leave the
   **Auth** row on *OAuth*, and press `Ctrl+O`.
2. Thunderbird's client can't use the device-code flow, so TideMail copies a
   sign-in URL to your clipboard. Open it, sign in, and you'll land on an
   unreachable `https://localhost` page. Paste that page's URL (or the `code=`
   value from it) into the **Code** field and press Enter.
3. Save with `Ctrl+S`. IMAP and SMTP authenticate with XOAUTH2.

To use your own Azure app registration instead (which enables the device-code
flow — a short code you approve at `microsoft.com/devicelogin`), register a
"Mobile and desktop" app with the `offline_access`,
`https://outlook.office.com/IMAP.AccessAsUser.All`, and
`https://outlook.office.com/SMTP.Send` delegated permissions, then set
`TIDEMAIL_MS_CLIENT_ID` (or `ms_client_id` under `[oauth]`).

Microsoft 365 work/school tenants often disable IMAP entirely; an admin must run
`Set-CASMailbox -ImapEnabled $true` for the mailbox.

## On-premises Exchange Server

A self-hosted Exchange server (2016/2019/Subscription Edition) is **not** the
Outlook provider — it does not authenticate against Microsoft's cloud. Use the
**Custom** provider:

- IMAP host: your Exchange server's hostname, port 993, TLS
- SMTP host: the same server, port 587 (STARTTLS) or 465
- Username: your login (often `DOMAIN\user` or your UPN)
- Password: your normal mailbox password

On-premises Exchange still accepts basic auth over TLS — Microsoft only removed it
from Exchange Online. TideMail speaks XOAUTH2, PLAIN and (for SMTP) LOGIN only, so it
cannot connect to an on-prem server whose admin has disabled basic auth and requires NTLM or
Kerberos (GSSAPI).
