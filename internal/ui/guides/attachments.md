# Attachments

Attachments you receive can be saved or opened; attachments you send are added in compose.

Attachment filenames encoded as MIME words are decoded for display, including
names in older cached mail. Saving attachments with `Ctrl+D` keeps Chinese and
other Unicode letters, digits, and combining marks. Only the last part of a name
that contains a path is used, and leading dots are removed so an attachment
cannot create a hidden file. Long filenames are shortened at a valid UTF-8
boundary, retaining short extensions.

Outlook and Exchange sometimes pack all of a message's attachments into one
`winmail.dat` file (Microsoft's TNEF format). TideMail lists the files inside it
instead, and shows the message text from it when the mail has no other. If
something in it can't be read, such as an attached Outlook message, or if the
mail's only text is in Outlook's rich text format, `winmail.dat` stays in the list.
Mail synced before TideMail could do this still shows `winmail.dat`.

`Ctrl+D` opens a folder browser for the open message's attachments, starting in your
downloads folder: the one set in **Settings → General → Downloads folder**,
otherwise `XDG_DOWNLOAD_DIR` (the environment variable, or the line in
`~/.config/user-dirs.dirs` that desktops keep it in), otherwise `~/Downloads`. Browse to
any folder and choose **✓ select this folder**. In the setting, a leading `~` and
`$VARIABLES` are expanded and a relative path is taken from your home directory; leave it
blank to follow the system folder. If the browser can't open the folder, for example
because it doesn't exist yet, attachments save to `tidemail-attachments/` inside it,
creating it. Saved logs and plugin reports use the same downloads folder.

**Opening one attachment.** `Alt+O` (or **Open attachment…** in the command palette)
opens one attachment of the open message with your system's default application,
without choosing a folder: with several attachments you pick one, with one it goes
straight on. TideMail saves a temporary copy in a private folder under your cache
directory (only you can read it) and deletes it when TideMail closes; copies left
by a crash are removed at the next start. The default application is the system's
(`xdg-open`, `open`, or Windows' own), not the browser command from Settings.

Opening a file that arrived by mail is how many attacks start, so TideMail is strict:

- Ordinary documents, images and media (PDF, common image formats, plain text and
  CSV, `.docx`, `.xlsx`, `.pptx`, OpenDocument files, audio and video) open at once.
- Everything else **asks first, with a warning**: programs, scripts, installers and
  shortcuts; Office files that can hold macros (including the older `.doc`, `.xls`
  and `.ppt`); web pages and SVG; archives; types TideMail does not recognize; and
  files that look disguised. That covers a program with a document's name (it is
  recognized by its contents), a name with hidden characters such as a right-to-left
  override, which the confirmation shows as `\u202E`, and a declared type that says
  program. Only `y` confirms; `Enter`, `Space`, `Esc` and every other key cancel.
- **Encrypted mail is never opened this way.** An attachment of a PGP or S/MIME
  encrypted message, or of a message you decrypted, would be written to disk
  unprotected, which TideMail does not do. Nothing is staged and the status line
  says why.

Over SSH or with no graphical session the opener has nowhere to show the file, and
TideMail says so; save the attachment with `Ctrl+D` instead.
