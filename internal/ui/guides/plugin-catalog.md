# Plugin catalog

The official TideMail plugins, one page each, with screenshots from TideMail running on fictional sample mail.

| Plugin | What it does | Reads | Network |
| --- | --- | --- | --- |
| [Theme Studio](catalog-theme-studio.md) | Create, import, edit, preview and export custom themes. | Theme files only | No |
| [TideMail Analytics](catalog-analytics.md) | A read-only dashboard of your mail: volume, busiest times, busiest conversations. | Counts and conversation lists from TideMail's local cache | No |
| [TideMail Smart](catalog-smart.md) | Tags mail that needs a reply, is urgent or important, and its category. | Message headers | Optional, only in the Jev modes |
| [Spam & Phishing Guard](catalog-spam-guard.md) | Warns about phishing, spoofed senders and scam mail. | Message headers | No |
| [Unsubscribe+](catalog-unsubscribe-plus.md) | Finds newsletters, automated senders and unsubscribe options. | Message headers | No |
| [PGP (GnuPG)](catalog-pgp.md) | Decrypts and verifies received mail, signs and encrypts outgoing mail with your own GnuPG keyring. | The encrypted or signed part of mail you open or send with Sign/Encrypt on | No |

## Installing a plugin

Open the plugin list with `ctrl+p` → **Plugins (experimental)** and press `b` to browse the catalog. Each page above also has an Install section. Theme Studio is built from the TideMail repository and is not in the in-app catalog yet.

Plugins run as you. TideMail limits what it sends them and checks what they send back, but this is not an operating-system sandbox. Install only plugins you trust. See [Plugin security](plugin-security.md) and [Plugin permissions](plugin-permissions.md).

## More

- [Use plugins](plugins.md): turn on automatic processing, read tags, change plugin settings.
- [Build a plugin](plugin-getting-started.md) and the [Plugin API](plugin-api.md).
- [Plugin screens and terminal hand-over](plugin-ui.md).
