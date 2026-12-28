# Filters

Filters move, archive, tag, mark read, or delete mail as it arrives. They run on your
computer; an AI provider is only ever used to help write them. Find them under
**Settings → Filters** (the section after AI) or **Manage filters** in the
command palette.

Filters run on new mail in the Inbox and in folders of your own. They leave Sent,
Drafts, Trash, Spam and Archive alone, with the folders inside them, so mail you
have filed or deleted stays where you put it. Running every filter by hand
(`a` `a` in **Manage filters**) covers all folders except Trash.

A filter that deletes moves mail to Trash; it never erases it. If the account has
no Trash folder, TideMail creates one. If the server won't allow that, the mail
stays where it is and TideMail shows the error.

**Settings → Filters** shows your rules at a glance, starts a new one, and has the
**Run filters on new mail** switch. Off pauses every filter on arriving mail
(`filters_enabled = false` in `config.toml`); testing and running a filter by
hand in **Manage filters** still work, and the manager says filters are paused.

Press `n` in **Manage filters** to make a rule. With an AI provider set up you
choose **Build by hand** (`b`) or **Describe in English** (`d`); without one you
go straight to the form.

**Build by hand** is a form, so no AI is needed:

- **Applies to** picks an account or **All accounts**, and **Match** says whether
  all or any of the conditions must hold.
- Each condition is a field, an operator, and a value: **From**, **To**, **Cc**,
  **Subject** and **Body** (contains, does not contain, is, starts with, ends
  with), **Attachment** (is present, is absent), or **Tag** (is, is not). Add up
  to eight; `Ctrl+D` removes the focused one.
- **Then** is the action: move to a folder, mark as read, add a tag, archive, mark
  as spam, or delete. A move also asks for the **Folder** and **Add tag** for the
  **Tag**; either may be an existing one or a new name. **Name** is an optional
  label.
- A tag value and a folder list the matching tags and folders as you type.
- Under the form the rule is shown in words with how many cached messages in the
  inbox it would match, so you see what it does before it exists. A rule that is
  not ready says what is missing.

Keys: `↑`/`↓` move between rows, `Tab`/`Shift+Tab` between cells, `←`/`→` (or
`Enter`/`Space`) change a choice, `Ctrl+S` goes to review, and `Esc` goes back.
Review is the same screen the AI flow uses, where `r` and `a` also run the rule.

**Describe in English** has an AI provider turn a sentence into the rule, which you
review before saving. On that review screen `e` edits the sentence and `f` opens
the rule in the form to adjust it by hand.

In the list, `e` opens the selected rule in the form, and saving replaces it in
place, keeping its position, account, and on/off state. `E` rewords it instead:
its description reopens and the AI rebuilds the rule. `d` deletes the selected
rule, but only on a second press; any other key cancels. Rules run on new mail as
it arrives and on demand (`t` tests, `r` runs). To run every rule on all mail,
press `a` twice: the first press says how many enabled rules will run on all
cached mail, and any other key cancels. The list footer shows the real keys for
reordering and rewording (`Shift+J`/`Shift+K`, `Shift+E`).

A rule can test a message's tags, the same ones message rows and `#tag` search
use: `reply`, `urgent`, `important`, a category, or an IMAP tag such as Work or
To Do. Write them the way you search: `move #billing mail to Receipts`, or
`archive anything tagged #"To Do" from newsletters`. The review screen shows each
one as `tagged "billing"` or `not tagged "billing"`, and a tag that does not
exist is an error: only **Add tag** creates tags.

**Add tag** puts a tag on the mail a rule matches: `tag mail from nixihost with
#servers`. To make a new tag, type its name after `#` in the description, or in the
form's **Tag** row, and choose **+ create tag** in the list. The tag is created when
you save the rule, in every account the rule covers. From then on it is in the tag
lists, search finds it (`#servers`), and you can change its name and color under
**Tag names and colors**. The tag is stored on the mail server as an IMAP keyword, so
the server must allow new keywords; another mail app may show the keyword, where
spaces are underscores, instead of the name. A rule can add IMAP tags only, not the
`reply`, `urgent`, `important` and category tags that plugins set.

The first rule that matches a message is normally the only one that runs on it. A
rule that adds a tag is the exception: the rules after it still run, and can test for
the tag it just added. Mail that was only tagged still counts as new mail.

Type `#` in the description box to pick a tag from a list. Each tag shows in its
own color, as on message rows; keep typing to narrow it, `↑`/`↓` choose,
`Tab` or `Enter` insert it (names with spaces are written `#"To Do"`), and `Esc`
closes the list. The search box offers the same list when you type `#`.

Type `!` to pick a folder the same way: `move #billing mail to !Receipts`. The
list shows the account's folders (every account's for an **All accounts** rule)
and also matches a folder's display name. A name with spaces is written
`!"My Folder"`. A `!name` that matches no folder is read as a new folder to
create when the rule is saved, as before; a shortened `!rec` that exactly one
folder starts with means that folder. A reminder at the bottom of the description
box says that `#tag` and `!folder` bring up lists and that a new `#name` can be
created.

A saved rule matches a tag by its whole name, so a rule for `#git` does not catch
`#github` mail. When you write a shortened `#git` in the description and exactly
one tag starts with it, TideMail uses that tag, and the review screen shows its
full name. An IMAP tag is matched by its keyword, so renaming it under **Tag names
and colors** does not break the rule. Corrections you made count, as in search.

Plugin tags can arrive after the mail does. A rule that asks for a tag runs
again when a plugin stores its result for a message in the inbox. A rule that asks
for a missing plugin tag (`not tagged #reply`) would otherwise be true of every
new message, so while a plugin runs automatically it waits for that result
instead of acting on arrival. If the plugin stores nothing for a message, such a
rule only applies when you run it yourself.

Filter deletes remove the cached message only after the server succeeds; failures
are reported in TideMail.
