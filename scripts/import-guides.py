#!/usr/bin/env python3
"""Import a local tidemail.wiki checkout for the terminal and web help readers.

Run: python3 scripts/import-guides.py /path/to/tidemail.wiki
The website supplies images/ from the checkout and renders diagrams/*.mmd.
"""

import argparse
from pathlib import Path
import re


OUTPUT = Path(__file__).resolve().parents[1] / 'internal/ui/guides'
REPO = 'https://github.com/allisonhere/tidemail'
RAW = 'https://raw.githubusercontent.com/wiki/allisonhere/tidemail/'
LINK = re.compile(r'\[([^\]\n]*)\]\(([^\s)]+)\)')

# Home and the GitHub sidebar describe how to navigate the wiki, not the app.
HOME = '''# TideMail help

New to TideMail? [Get started](getting-started.md) takes you from installing the
terminal app to sending your first message. Allow about ten minutes.

In TideMail, press `?` for keyboard shortcuts, then `g` for guides.
Press `/` to search or `o` to open the current guide online with pictures.

## Set up an account

- [Install TideMail](installation.md) or [add your first account](first-run.md).
- [Get an app password](accounts-and-authentication.md#app-passwords-and-sign-in) or [sign in with Outlook](accounts-and-authentication.md#outlook-oauth-sign-in).
- [Sync your mail](first-run.md#sync-your-mail) or [fix a setup problem](troubleshooting.md#setting-up-an-account).

## Read and organize mail

- [Read mail](reading-mail.md), [search it](searching-mail.md) or [find older messages on the server](searching-mail.md#search-the-servers).
- [Follow a conversation](conversations.md), [tag mail](tags.md) or [manage folders](folders.md).
- [Delete mail and undo a mistake](deleting-and-undo.md).
- [Sort mail with filters](filters.md) or [move old mail on a schedule](retention.md).
- [See what needs you, follow up on replies](needs-you-and-waiting-on-them.md) or [snooze a conversation](needs-you-and-waiting-on-them.md#snooze).

## Write mail

- [Write or reply to a message](writing-mail.md), [add or open attachments](attachments.md) or [manage contacts](contacts.md).
- [Undo a send or retry a failed delivery](sending-and-the-outbox.md).
- [Send from another address](sending-identities.md) or [insert a template](writing-mail.md#templates).

![TideMail inbox with account folders, tagged messages and a reading pane](images/inbox.png)

*Folders appear on the left, messages above and the selected message below.
The [screenshot tour](screenshots.md) uses fictional mail.*

## Customize TideMail

- [Look up a keyboard shortcut](keyboard-shortcuts.md) or [learn how to search Help](keyboard-shortcuts.md#search-help-and-read-guides).
- [Change settings](settings.md), [choose a theme](themes.md) or [create one in Theme Studio](catalog-theme-studio.md).
- [Use plugins](plugins.md), [browse the catalog](plugin-catalog.md) or [sign and encrypt mail with PGP](pgp-encryption-and-signing.md).
- [Edit configuration files](configuration-files.md) or [use the command line](cli-reference.md).

## When something goes wrong

- [Find your problem in Troubleshooting](troubleshooting.md), [read the logs](troubleshooting.md#logs) or [report a bug](troubleshooting.md#reporting-a-bug).

## Build and extend TideMail

- [Explore the architecture](architecture.md) or [read the project README](https://github.com/allisonhere/tidemail).
- [Learn how plugins work](plugin-overview.md) or [build your first plugin](plugin-getting-started.md).
- [Look up the plugin API](plugin-api.md) or [build a plugin screen](plugin-ui.md).
- [Use development flags](development-flags.md) or [set up Google OAuth for a release](google-oauth-release.md).
'''

# Titles must make sense outside a sidebar (e.g. in terminal search results).
TITLES = {
    'first-run': 'First run and account setup',
    'plugins': 'Using plugins (experimental)',
    'plugin-overview': 'Plugin development overview',
    'plugin-analytics': 'Plugin analytics queries',
    'plugin-annotations': 'Plugin annotations',
    'plugin-compatibility': 'Plugin API compatibility',
    'plugin-events': 'Automatic plugin events',
    'plugin-manifest': 'Plugin manifest (plugin.toml)',
    'plugin-permissions': 'Plugin permissions',
    'plugin-presentation': 'Presenting plugin results',
    'plugin-protocol': 'Plugin protocol (API v1)',
    'plugin-queries': 'Plugin reports and read-only queries',
    'plugin-security': 'Plugin security and trust',
    'plugin-settings': 'Plugin settings',
    'plugin-views': 'Structured plugin views',
}

DIAGRAMS = {
    'getting-started-1': 'Install and open TideMail, add an account, fetch mail, then read and reply.',
    'getting-started-2': 'Choose an app password for Gmail, Yahoo or iCloud, browser sign-in for Outlook, or Custom for other providers.',
    'first-run-1': 'TideMail checks SRV records, then the MX provider, then domain autoconfiguration before asking for manual settings.',
    'searching-mail-1': 'Search cached mail with /, search servers with Ctrl+G, or edit the query to return to cached results.',
    'sending-and-the-outbox-1': 'Undo a send during the delay, retry a failed send in the Outbox or check Sent after an interruption.',
    'cli-reference-1': 'Agent mode checks the command capability and requires approval for sends.',
}


def slug(name):
    return 'index' if name == 'Home' else name.lower()


def article(path, diagrams):
    name = slug(path.stem)
    if name == 'index':
        return HOME
    text = path.read_text(encoding='utf-8')
    if name in TITLES:
        text = '# ' + TITLES[name] + '\n' + text.partition('\n')[2]
    text = re.sub(r'^<!-- drift:.* -->\n', '', text, flags=re.M)
    text = text.replace(' Click an image to view it at full size.', '')
    text = text.replace('the Plugin API v1 docs in', 'the')
    if name == 'cli-reference':
        text = text.replace('## How agent checks apply\n', '''## How agent checks apply

Without `--agent` or `TIDEMAIL_AGENT=1`, normal CLI rules apply. In agent mode,
TideMail refuses commands that lack the required capability. A send also needs
approval with `--yes` or the preview. Once these checks pass, the normal CLI
rules still apply.
''')

    number = 0

    def diagram(match):
        nonlocal number
        number += 1
        key = f'{name}-{number}'
        diagrams[key] = match[1]
        return f'![{DIAGRAMS[key]}](images/{key}.svg)'

    text = re.sub(r'^```mermaid\n(.*?)^```$', diagram, text, flags=re.M | re.S)
    return text.rstrip() + '\n'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('wiki', type=Path, help='local tidemail.wiki checkout')
    wiki = parser.parse_args().wiki
    if not (wiki / 'Home.md').is_file():
        parser.error(f'no Home.md in {wiki}')

    diagrams = {}
    pages = {slug(p.stem): article(p, diagrams) for p in sorted(wiki.glob('*.md'))
             if p.name != '_Sidebar.md'}
    titles = {name: body.partition('\n')[0].removeprefix('# ') for name, body in pages.items()}
    headings = {name: {re.sub(r'[^\w -]', '', h.lower()).replace(' ', '-')
                       for h in re.findall(r'^#{2,6} (.+)$', body, re.M)}
                for name, body in pages.items()}

    def link(match):
        label, url = match.groups()
        url = url.removeprefix(REPO + '/wiki/').removeprefix(RAW)
        if url.startswith(('https://', 'http://', 'mailto:')):
            url = re.sub(r'/blob/main/(?=(?:docs/plugins/)?examples/)', '/tree/main/', url)
        elif url.startswith('images/'):
            if url not in images and not (wiki / url).is_file():
                parser.error(f'{name}: missing image {url}')
        else:
            target, sep, anchor = url.partition('#')
            target = slug(target.removesuffix('.md')) or name
            if target not in pages or (sep and anchor not in headings[target]):
                parser.error(f'{name}: broken guide link {url}')
            url = target + '.md' + sep + anchor
            if ' › ' in label:
                label = label.split(' › ')[-1]
            elif '.md' in label or label in ('`plugins/`', '`docs/plugins/`', 'README', 'ui', 'developer-tools', 'getting-started'):
                label = titles[target]
        return f'[{label}]({url})'

    images = {f'images/{key}.svg' for key in diagrams}
    for name, body in pages.items():
        pages[name] = LINK.sub(link, body)

    (OUTPUT / 'diagrams').mkdir(parents=True, exist_ok=True)
    for name, body in pages.items():
        (OUTPUT / f'{name}.md').write_text(body, encoding='utf-8')
    for key, source in diagrams.items():
        (OUTPUT / 'diagrams' / f'{key}.mmd').write_text(source, encoding='utf-8')
    print(f'Imported {len(pages)} guides and {len(diagrams)} diagrams into {OUTPUT}')


if __name__ == '__main__':
    main()
