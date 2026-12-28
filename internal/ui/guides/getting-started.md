# Getting started

This page takes you from nothing to reading and sending email in TideMail, one
step at a time. You do not need to know anything about terminals or mail servers.
Allow about ten minutes.

All pictures on this page show made-up people and made-up mail.

![Install and open TideMail, add an account, fetch mail, then read and reply.](images/getting-started-1.svg)

## Before you start

**What TideMail is.** TideMail is an email program, like Outlook, Apple Mail or
Thunderbird. It shows the mail you already have at Gmail, Outlook, Yahoo, iCloud
or another provider. Your email address stays the same, and your mail stays with
your provider, so you can keep using your phone and the provider's website too.

**How it is different.** TideMail runs inside a *terminal*: a plain window where
you type instead of clicking. You control TideMail with the keyboard. Most
actions are one key: `c` to write a message, `r` to reply. You do not have to
memorize them, because TideMail shows the keys you can use on the screen.

**What you need.**

- A computer with Linux or macOS. (Windows works too, but is still experimental;
  see [Installation](installation.md#windows-experimental).)
- Your email address.
- For most providers, a special password called an *app password*.
  [Step 3](getting-started.md#step-3-add-your-email-account) shows how to get one.

## Step 1: Install TideMail

1. Open a terminal.
   - **macOS:** press `Cmd+Space`, type `Terminal`, and press `Return`.
   - **Linux:** open the program called Terminal, Console or Konsole from your
     applications menu.
2. Copy the line below, paste it into the terminal, and press `Enter`.

   ```bash
   curl -fsSL https://github.com/allisonhere/tidemail/releases/download/v1.16.0/install.sh | sh
   ```

   Once release v1.16.0 is published, the `v1.16.0` URL is an immutable release
   asset; it pins the installer version, not the TideMail version, and installs
   the latest signed release. If you copied an older command that fetched
   `install.sh` from the `main` branch on `raw.githubusercontent.com`, replace it
   with the pinned command above.

3. Wait until it finishes. It normally does not ask for your computer's
   password.

If you already use Homebrew, Nix or openSUSE, [Installation](installation.md) has
the command for each.

> **If the terminal answers `tidemail: command not found` in the next step,**
> type `~/.local/bin/tidemail` instead. That is where the installer puts
> TideMail, and some computers do not look there on their own.

## Step 2: Open TideMail

In the terminal, type this and press `Enter`:

```bash
tidemail
```

The first time, TideMail opens its accounts window and tells you what to do
next:

![The accounts window on first start, showing "No accounts. Press a to add one."](images/start-first-launch.png)

*The bottom line of every window lists the keys that work there. Here, `a` adds
an account and `Esc` closes the window.*

**Tip: make the window big.** TideMail shows three areas side by side, so a
larger terminal window is easier to read. Maximize it now.

## Step 3: Add your email account

Press `a`. A form opens:

![The empty add-account form with Email, Provider, Name, Password and other rows](images/start-add-account.png)

How to use the form:

| To do this | Press |
| --- | --- |
| Go to the next or previous row | `↓` or `↑` |
| Change a choice marked with `‹›`, such as **Provider** | `←` or `→` |
| Fill in a row | Just type |
| Leave without saving | `Esc` |

Now fill it in. Which rows you need depends on where your email comes from:

![Choose an app password for Gmail, Yahoo or iCloud, browser sign-in for Outlook, or Custom for other providers.](images/getting-started-2.svg)

### Gmail, Yahoo and iCloud

These providers do not let mail programs use your normal password. They give
you a separate one, made only for this program, called an **app password**. You
create it once on the provider's website.

| Provider | Where to create the app password |
| --- | --- |
| Gmail | [myaccount.google.com/apppasswords](https://myaccount.google.com/apppasswords). You must turn on 2-Step Verification first. |
| Yahoo | Your Yahoo account → **Account Security** → **Generate app password** |
| iCloud | Your Apple ID → **Sign-In and Security** → **App-Specific Passwords** |

Then, in the TideMail form:

1. **Email**: type your full email address.
2. **Provider**: press `↓` to reach this row, then `→` until it shows your
   provider. The server rows disappear, because TideMail already knows them.
3. **Name**: a short label for this account, such as `Personal`. Only you see it.
4. **Password**: paste or type the app password, not your normal password.

![The add-account form filled in for a Gmail address, with the password shown as stars](images/start-gmail-form.png)

*A Gmail account ready to save. The password is shown as stars.*

### Outlook, Hotmail and Microsoft 365

Microsoft does not accept passwords in mail programs. You sign in on Microsoft's
own web page instead.

1. Fill in **Email**, set **Provider** to **Outlook**, and give it a **Name**.
2. Press `Ctrl+O`. TideMail copies a web address to your clipboard.
3. Paste that address into your web browser and sign in as usual.
4. The browser ends on a page that fails to load. That is expected. Copy the
   address of that page from the browser's address bar.
5. Back in TideMail, paste it into the **Code** row and press `Enter`.

[Outlook sign-in](accounts-and-authentication.md#outlook-oauth-sign-in) has more
detail if a step does not match what you see.

### Work, school, or another provider

1. Leave **Provider** on **Custom**.
2. Type your email address in **Email / login** and press `↓`. TideMail tries to
   find your provider's server settings and fills them in for you.
3. If the **IMAP Host** and **SMTP Host** rows stay empty, ask your email
   provider or IT department for the "IMAP and SMTP settings" and type them in.
4. Type your email password in **Password**.

### Check it, then save

1. Press `Ctrl+T` to test. TideMail tries to sign in and tells you on the line
   below the form whether it worked.
2. If a row turns red, that row has a mistake. The line below the form says
   what is wrong. Fix it and press `Ctrl+T` again.
3. When the test passes, press `Ctrl+S` to save.
4. Press `Esc` to close the accounts window.

Your password is kept in your computer's own password store (the system
keychain), not in a plain file.

**Have more than one email address?** Press `M` at any time to open the accounts
window again, and `a` to add another.

## Step 4: Get your mail

Press `s`. TideMail fetches your newest mail. From now on, new mail arrives on
its own while TideMail is open.

The screen has three areas, called *panes*:

![The main TideMail screen with the three panes numbered 1, 2 and 3](images/start-panes.png)

| | Pane | What it shows |
| --- | --- | --- |
| **1** | Accounts and folders | Your accounts, and folders such as Inbox, Sent and Drafts. **Unified Inbox** at the top shows the inboxes of all your accounts together. |
| **2** | Message list | The messages in the folder you chose. A filled dot at the left means unread. The colored labels are tags that sort mail by kind. |
| **3** | Reading pane | The message you selected. |

One pane is active at a time: the one with the bright border. The keys you
press go to that pane.

| To do this | Press |
| --- | --- |
| Move to the next pane | `Tab` |
| Move up or down inside a pane | `↑` or `↓` |
| Open what is selected | `Enter` |
| Go back, or close a window | `Esc` |

## Step 5: Read, reply and write

### Read a message

1. Press `Tab` until the message list (pane 2) is active.
2. Press `↓` and `↑` to move through your mail. The reading pane shows each
   message as you go.
3. Press `Enter` to move into the message. `↓` scrolls down, and `Esc` goes
   back to the list.

### Write a new message

Press `c`. A window opens with the usual rows:

![The compose window with From, To, Subject and a short message typed in](images/start-compose.png)

1. Type the recipient's address in **To**. (With more than one account, the
   cursor starts on **From**; press `Tab` once to reach **To**.)
2. Press `Tab` until the cursor is on **Subject**, and type a subject.
3. Press `Tab` once more to reach the large message area, and type your message.
4. Press `Ctrl+S` to send.

Changed your mind? You have five seconds after sending to press `Ctrl+Z`, which
cancels the send and brings your message back. To close the window without
sending, press `Esc`; TideMail asks whether to keep it as a draft.

### Reply

Select a message and press `r`. To answer everyone who received it, press
`Ctrl+R`. Write your answer and press `Ctrl+S` to send.

### Delete or keep for later

| To do this | Press |
| --- | --- |
| Delete the selected message (it goes to Trash) | `d` |
| Archive it: out of the inbox, but kept | `a` |
| Mark it with a star | `*` |
| Undo the last delete or archive | `Ctrl+Z` within six seconds |

### Find a message

Press `/` and start typing a name or a word. The list narrows as you type.
Press `Esc` to return to all your mail.

![Search for the word "hike" showing the one matching message](images/start-search.png)

### Close TideMail

Press `q`. Your mail is safe with your provider. Type `tidemail` to open it
again.

## When you are stuck

**Look at the bottom of the screen.** It always names the most useful keys for
where you are.

**Press `?` for help.** The help window lists every key. Press `/` inside it and
type what you want to do in your own words, such as `send an email`:

![The help window searching for "send an email" and listing the matching keys](images/start-help.png)

Press `g` in Help to switch to the [guides](keyboard-shortcuts.md#search-help-and-read-guides).

**Press `:` to see a menu of actions.** Type a word, such as `sync`, pick an
action with `↓`, and press `Enter`. This is called the command palette.

![The command menu filtered to the word "sync", offering two sync actions](images/start-commands.png)

**Press `Esc` to back out.** It closes the window you are in and never deletes
anything.

### Common problems

| What you see | What to do |
| --- | --- |
| `tidemail: command not found` | Type `~/.local/bin/tidemail` instead. |
| The test fails for Gmail, Yahoo or iCloud | You probably typed your normal password. These providers need an app password; see [Step 3](getting-started.md#gmail-yahoo-and-icloud). |
| The test fails for Outlook or Hotmail | Set **Provider** to **Outlook** and sign in with `Ctrl+O`. A password does not work for Microsoft accounts. |
| A row in the form is red | That row has a mistake. Read the line below the form, fix the row, and test again. |
| No mail appears | Press `s` to fetch it. Check that the test in Step 3 passed. |
| A key does something unexpected | Press `Esc`. If you deleted or archived a message, press `Ctrl+Z` right away. |
| The screen looks cramped or cut off | Make the terminal window larger. |
| You would rather click | Press `S` for Settings, go to **General**, turn on **Mouse support**, and press `Ctrl+S` to save. |

## Keys to remember

You only need these to use TideMail every day:

| Key | What it does |
| --- | --- |
| `Tab` | Move to the next pane |
| `↑` `↓` | Move up and down |
| `Enter` | Open |
| `Esc` | Go back |
| `c` | Write a new message |
| `r` | Reply |
| `Ctrl+S` | Send |
| `d` | Delete |
| `Ctrl+Z` | Undo |
| `/` | Search |
| `s` | Fetch new mail |
| `?` | Help |
| `q` | Quit |

Keys are case-sensitive: `s` and `S` are different. A capital letter means hold
`Shift`. `Ctrl+S` means hold `Ctrl` and press `s`.

## Where to go next

- **Change the colors:** press `T` to try the built-in [themes](themes.md).
- **Tidy your inbox automatically:** see [Filters](filters.md).
- **Learn more about reading and sorting mail:** [Read and organize mail](reading-mail.md).
- **Signatures, attachments and templates:** [Write mail](writing-mail.md).
- **Every key in one list:** [Keyboard shortcuts](keyboard-shortcuts.md).
- **A picture tour:** [Screenshots](screenshots.md).
