# TideMail Analytics

A read-only dashboard of your mail, drawn by TideMail in your theme from counts and statistics.

## At a glance

| | |
| --- | --- |
| Plugin id | `analytics` |
| Version | 0.1.0 |
| What it reads | Computed counts and statistics (`analytics_read`). Conversation summaries: message counts, latest subject and number of participants (`threads_query`). No message bodies. |
| Network | No. |
| What it writes | Nothing. It saves no tags and does not change your mail. It keeps no data between runs. |
| Needs | Nothing beyond TideMail. |

## What it does

You run it from the plugin list and it shows one report: how much mail you received and sent, when, from whom, what kind, and how fast you reply. The plugin returns a structured view and TideMail draws it with your theme and tag colors. The plugin never picks a color itself.

![TideMail Analytics dashboard: totals, volume per day, weekly rhythm, categories and response times](images/plugin-analytics-dashboard.png)

*The top of the report for the last 30 days: Received, Sent, Needs You and Waiting tiles, volume per day, weekly rhythm, categories and response times.*

Sections, from the plugin's README:

- Tiles for received, sent, Needs You and Waiting.
- Volume per day, for mail in and out.
- Weekly rhythm.
- Categories, with your own corrections applied.
- Response times.
- Top correspondents and top domains.
- Your busiest conversations.

The Needs You and Waiting tiles show the current state, not the chosen period.

![Analytics report scrolled down: top correspondents, top domains and busiest conversations](images/plugin-analytics-contacts.png)

*Further down: top correspondents (mail in and out), top domains and the five busiest conversations.*

The sample mailbox in these screenshots is fictional.

## Install

In TideMail, open **Settings → Plugins** (or the command palette's **Browse available plugins…**) and press `b` to browse the catalog. Select **TideMail Analytics** and press `i`. TideMail shows what the plugin can do and asks first. It checks the download's checksum and never runs the plugin while installing. Automatic processing stays off, and this plugin has no automatic events anyway.

To install by hand, copy `plugin.toml` and the `tidemail-plugin-analytics` executable to `~/.config/tidemail/plugins/analytics/` and restart TideMail. The plugin's README shows the `go build` command.

Permissions are not an operating-system sandbox. A plugin is a program that runs as you. Only install plugins you trust. See [Plugin security](plugin-security.md).

## Using it

1. Press `ctrl+p` and choose **Plugins (experimental)**.
2. Select **TideMail Analytics** and press `Enter` (the footer reads `enter run report`).
3. Scroll the result with `↑`/`↓`. The footer lists `c` copy, `s` save, `p` print, `Enter` done and `Esc` close.

The report covers the period ending when you run it. Open the plugin's settings (`s` in the plugin list) to change the range, then run it again.

![The same report for the last 7 days](images/plugin-analytics-7d.png)

*The same report after changing the time range to 7 days.*

Only mail already in TideMail's cache is counted. Trash, Junk and Drafts are left out, and each message counts once. See [Plugin queries](plugin-queries.md) and the [Aggregate analytics](plugin-analytics.md) page for the rules.

## Settings

Open them with `s` on the plugin in the plugin list.

![Analytics plugin settings: time range and busiest conversations](images/plugin-analytics-settings.png)

*The two settings: time range and busiest conversations.*

| Key | Label | Options / default | Meaning |
| --- | --- | --- | --- |
| `range` | Time range | `7d`, `30d`, `90d`, `365d`; default `30d` | The period the report covers, ending when you run it. |
| `conversations` | Busiest conversations | on / off; default on | Lists your busiest conversations by subject and participant count. Off: the report uses only counts. |

## Privacy and permissions

`plugin.toml` declares:

```toml
capabilities = ["report.run"]

[permissions]
analytics_read = true
threads_query = true
```

- `analytics_read`: counts and statistics such as volume, categories, attention, response times and contacts. TideMail runs every query itself. The plugin never touches the database.
- `threads_query`: used only for the **Busiest conversations** section. Turn that setting off and no thread query is made, although the permission is still declared.
- It does not declare `message_body`, `message_metadata`, `annotations` or `network`.

The plugin list shows these as "Read statistics" and "Read conversations". See [Plugin permissions](plugin-permissions.md).

## Limits

- It is a `report.run` plugin. It runs only when you start it.
- The plugin's README says it needs a TideMail build with report support. On a build without structured views it falls back to a plain-text dashboard.
- A report is at most 7 of TideMail's 8 query rounds. With conversations on, it reads at most 5 pages of 500 conversations in the range and keeps the five busiest.
- It uses only cached mail. Folders that have not synced are not counted.
- Response times appear only when the range holds at least one reply. The 7-day report above has no such section.

## Source

[github.com/allisonhere/tidemail-plugins/tree/main/plugins/analytics](https://github.com/allisonhere/tidemail-plugins/tree/main/plugins/analytics)
