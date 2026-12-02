# Recording the README demo

`docs/demo/demo.gif` is made from made-up mail, never from a real inbox.

```bash
# one-time setup (Arch shown; use your package manager)
yay -S vhs ttyd ffmpeg     # or: go install github.com/charmbracelet/vhs@latest, plus ttyd and ffmpeg

docs/demo/record.sh
```

The script builds TideMail, runs `cmd/demoseed` to fill a throwaway sandbox in
`/tmp/tidemail-demo` (two accounts, ten messages, no server), and records
`demo.tape` against it. Edit `demo.tape` to change what the GIF shows. Keep the
result under about 5 MB; if it is larger, lower `Width`/`Height` or `FontSize`
in the tape, or trim sleeps.

The README already embeds the GIF, so after re-recording just commit the new file.

## Trying a one-account setup

`demoseed -single` seeds only the first account, which is the quickest way to
check behavior that differs for someone with exactly one (for example, compose
opens on To rather than From). It never touches your real profile. The seeder
needs an empty sandbox, so clear it first when re-running:

```bash
rm -rf /tmp/tm-single && mkdir -p /tmp/tm-single/bin
go build -o /tmp/tm-single/bin/tidemail .
go run ./cmd/demoseed -single /tmp/tm-single
XDG_CONFIG_HOME=/tmp/tm-single/config XDG_DATA_HOME=/tmp/tm-single/data /tmp/tm-single/bin/tidemail
```

## Fictional mailbox for theme screenshots

`demoseed -showcase` seeds a fuller, triaged mailbox (reply, urgent, important and
category tags on realistic fictional mail) in the theme named by `-theme`. `-now`
fixes the clock the message ages count back from, so dates are the same on every run:

```bash
go run ./cmd/demoseed -showcase -theme omarchy-noir -now 2026-12-01T03:00:00Z /tmp/pn
```

`scripts/term-shot/mono-shots.sh` uses it to retake the six Omarchy Mono screenshots
in `screenshots/omarchy-mono/` (Noir, Graphite and Paper inboxes, a reply, the Needs You
triage view and the theme picker) from the real application. It builds TideMail into a
temporary directory, so an installed binary is never touched.

## Screenshots of a running TideMail

`scripts/term-shot/` renders what TideMail draws to a PNG without opening a
window on your desktop, so wiki and documentation screenshots can be retaken
the same way. It needs `tmux` and `chromium`.

```bash
go build -o /tmp/tm-dev .
rm -rf /tmp/pd && go run ./cmd/demoseed /tmp/pd          # fictional mail only

scripts/term-shot/run.sh shot /tmp/pd 150x48             # TideMail in a tmux session
scripts/term-shot/k.sh shot C-p                          # send keys (palette)
scripts/term-shot/k.sh shot "Plugins (exp"
scripts/term-shot/k.sh shot Enter
scripts/term-shot/s.sh shot plugins.png                  # screen to PNG
scripts/term-shot/crop.sh plugins.png list.png 36 7 78 17  # crop to cells: col row cols rows
tmux kill-session -t shot
```

`run.sh` clears the environment on purpose: `NO_COLOR` or `TERM=dumb` in your
shell would make TideMail draw without colors. Crop a screenshot to the part that
matters (a dialog, the reading pane) with `crop.sh`; the cell box is easiest to pick
with a labelled grid over the image. Check each PNG before publishing:
screenshots must come from the demo sandbox, never from a real profile.
