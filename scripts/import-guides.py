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
- [Sync your mail](first-run.md#sync-your-mail) or [fix common setup problems](getting-started.md#common-problems).

## Work with mail

- [Read and organize mail](reading-and-organizing-mail.md) or [find older messages on the server](reading-and-organizing-mail.md#search-mail).
- [Write a message](writing-mail.md#composing), [open attachments](writing-mail.md#saving-and-opening-attachments) or [manage contacts](contacts.md).
- [Undo a send or retry a failed delivery](writing-mail.md#sending-and-the-outbox).
- [Sort mail with filters](reading-and-organizing-mail.md#filters) or [move old mail on a schedule](reading-and-organizing-mail.md#retention).
- [Follow up on replies](reading-and-organizing-mail.md#waiting-on-them) or [snooze a conversation](reading-and-organizing-mail.md#snooze).

![TideMail inbox with account folders, tagged messages and a reading pane](images/inbox.png)

*Folders appear on the left, messages above and the selected message below.
The [screenshot tour](screenshots.md) uses fictional mail.*

## Customize TideMail

- [Look up a keyboard shortcut](keyboard-shortcuts.md) or [learn how to search Help](keyboard-shortcuts.md#search-help-and-read-guides).
- [Change settings](settings.md), [choose a theme](themes.md) or [create one in Theme Studio](catalog-theme-studio.md).
- [Use plugins](plugins.md), [browse the catalog](plugin-catalog.md) or [sign and encrypt mail with PGP](catalog-pgp.md).
- [Edit configuration files](configuration-files.md) or [use the command line](cli-reference.md).

## Build and extend TideMail

- [Explore the architecture](architecture.md) or [read the project README](https://github.com/allisonhere/tidemail).
- [Learn how plugins work](plugin-overview.md) or [build your first plugin](plugin-getting-started.md).
- [Look up the plugin API](plugin-api.md) or [build a plugin screen](plugin-ui.md).
- [Use development flags](development-flags.md) or [set up Google OAuth for a release](google-oauth-release.md).
'''

HELP_KEYS = '''## Search Help and read guides

Press `?` to open Help. Press `g` to switch between keyboard shortcuts and
the guides, or choose **Guides** at the bottom of the shortcuts list. In
either view, press `/` to search, `Enter` to apply the search or `Esc` to
clear it.

| In the guides | Key |
| --- | --- |
| Choose a guide | `↑` or `↓` |
| Read the selected guide | `Enter` or `→` |
| Scroll one page | `PgUp` or `PgDn` |
| Jump to the start or end of the guide | `Home` or `End` |
| Jump to the next or previous match | `n` or `N` |
| Select the next or previous link | `Tab` or `Shift+Tab` |
| Follow the selected link | `Enter` |
| Return to the previous guide | `Backspace` |
| Return to the list | `←` |
| Go back to the shortcuts from the list | `←` or `g` |
| Open the current guide online with pictures | `o` |
| Close Help | `q` |'''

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

# Give long, previously unheaded stretches of the user guide link targets.
SECTIONS = {
    '- Gmail: Google Account': 'App passwords and sign-in',
    'After you add an account, press': 'Sync your mail',
    'Press `/` to search, `u`': 'Search mail',
    'With **Focus line** on,': 'Reading links and opening mail in a browser',
    '`d` moves a message to Trash': 'Deleting mail and undoing changes',
    'Each delete, archive or move also writes': 'Checking logs',
    'Receipt tables keep item descriptions': 'HTML mail and images',
    'By default, search only reaches': 'Cached mail and sync limits',
    'After delivery, TideMail saves': 'Sending and the Outbox',
    'When replying, the quoted original': 'Editing a message',
    'Mouse-driven text selection': 'Mouse support',
    '- Display: theme, icons': 'Settings by section',
}

DIAGRAMS = {
    'getting-started-1': 'Install and open TideMail, add an account, fetch mail, then read and reply.',
    'getting-started-2': 'Choose an app password for Gmail, Yahoo or iCloud, browser sign-in for Outlook, or Custom for other providers.',
    'first-run-1': 'TideMail checks SRV records, then the MX provider, then domain autoconfiguration before asking for manual settings.',
    'reading-and-organizing-mail-1': 'Search cached mail with /, search servers with Ctrl+G, or edit the query to return to cached results.',
    'writing-mail-1': 'Undo a send during the delay, retry a failed send in the Outbox or check Sent after an interruption.',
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
    text = re.sub(r'\n---\n\n\[Source in TideMail at .*\n?\Z', '', text)
    text = re.sub(r'^<!-- drift:.* -->\n', '', text, flags=re.M)
    text = text.replace(' Click an image to view it at full size.', '')
    text = text.replace('Verification),\n  or sign in with OAuth (below)', 'Verification)')
    text = text.replace('Search only reaches mail TideMail has cached.',
                        'By default, search only reaches mail TideMail has cached.')
    text = text.replace('the Plugin API v1 docs in', 'the')
    if name == 'keyboard-shortcuts':
        text = text.replace('## PGP encryption and signing', HELP_KEYS + '\n\n## PGP encryption and signing')
    if name == 'getting-started':
        text = text.replace('**Press `:` to see a menu of actions.**',
                            'Press `g` in Help to switch to the [guides](Keyboard-shortcuts#search-help-and-read-guides).\n\n'
                            '**Press `:` to see a menu of actions.**')
    if name == 'cli-reference':
        text = text.replace('## How agent checks apply\n', '''## How agent checks apply

Without `--agent` or `TIDEMAIL_AGENT=1`, normal CLI rules apply. In agent mode,
TideMail refuses commands that lack the required capability. A send also needs
approval with `--yes` or the preview. Once these checks pass, the normal CLI
rules still apply.
''')
    for start, heading in SECTIONS.items():
        marker = '\n\n' + start
        text = text.replace(marker, '\n\n## ' + heading + marker, 1)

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
