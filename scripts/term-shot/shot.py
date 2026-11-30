#!/usr/bin/env python3
"""Render a tmux pane to a PNG: tmux capture-pane -e -> HTML -> headless chromium.

Needs tmux, chromium and the JetBrainsMono Nerd Font (other monospace fonts work; Noto Sans Symbols 2 fills in
symbols). Colors use the Catppuccin Mocha defaults; pass --bg/--fg for another theme.

usage: shot.py SESSION OUT.png [--bg #rrggbb] [--fg #rrggbb] [--font-size 16]
"""
import html, os, re, subprocess, sys, tempfile

BG, FG, FS = "#1e1e2e", "#cdd6f4", 16
args = sys.argv[1:]
sess, out = args[0], args[1]
i = 2
while i < len(args):
    if args[i] == "--drop-banner": i += 1; continue
    if args[i] == "--bg": BG = args[i + 1]
    elif args[i] == "--fg": FG = args[i + 1]
    elif args[i] == "--font-size": FS = int(args[i + 1])
    i += 2

ANSI16 = ["#45475a", "#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#bac2de",
          "#585b70", "#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#a6adc8"]

def c256(n):
    if n < 16: return ANSI16[n]
    if n < 232:
        n -= 16
        lv = [0, 95, 135, 175, 215, 255]
        return "#%02x%02x%02x" % (lv[n // 36], lv[(n // 6) % 6], lv[n % 6])
    v = 8 + (n - 232) * 10
    return "#%02x%02x%02x" % (v, v, v)

CW, LH = FS * 0.6, int(FS * 1.35)
w = int(subprocess.check_output(["tmux", "display-message", "-p", "-t", sess, "#{pane_width}"]))
h = int(subprocess.check_output(["tmux", "display-message", "-p", "-t", sess, "#{pane_height}"]))
raw = subprocess.check_output(["tmux", "capture-pane", "-p", "-e", "-t", sess]).decode("utf-8", "replace")
lines = raw.split("\n")[:h]
if "--drop-banner" in sys.argv[2:] and "keychain unavailable" in (lines[-1] if lines else ""):
    lines[-1] = ""

sgr = re.compile(r"\x1b\[([0-9;:]*)m")
other = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Z0-9]")

def parse_line(line):
    st = dict(fg=None, bg=None, b=False, d=False, i=False, u=False, r=False)
    cells, pos = [], 0
    line = other.sub(lambda m: m.group(0) if m.group(0).endswith("m") and m.group(0).startswith("\x1b[") else "", line)
    for m in sgr.finditer(line):
        for ch in line[pos:m.start()]:
            cells.append((ch, dict(st)))
        pos = m.end()
        p = [x for x in re.split(r"[;:]", m.group(1))] or ["0"]
        p = [int(x) if x else 0 for x in p] or [0]
        k = 0
        while k < len(p):
            c = p[k]
            if c == 0: st = dict(fg=None, bg=None, b=False, d=False, i=False, u=False, r=False)
            elif c == 1: st["b"] = True
            elif c == 2: st["d"] = True
            elif c == 3: st["i"] = True
            elif c == 4: st["u"] = True
            elif c == 7: st["r"] = True
            elif c == 22: st["b"] = st["d"] = False
            elif c == 23: st["i"] = False
            elif c == 24: st["u"] = False
            elif c == 27: st["r"] = False
            elif 30 <= c <= 37: st["fg"] = ANSI16[c - 30]
            elif c == 39: st["fg"] = None
            elif 40 <= c <= 47: st["bg"] = ANSI16[c - 40]
            elif c == 49: st["bg"] = None
            elif 90 <= c <= 97: st["fg"] = ANSI16[c - 90 + 8]
            elif 100 <= c <= 107: st["bg"] = ANSI16[c - 100 + 8]
            elif c in (38, 48):
                if k + 1 < len(p) and p[k + 1] == 5 and k + 2 < len(p):
                    col = c256(p[k + 2]); k += 2
                elif k + 1 < len(p) and p[k + 1] == 2 and k + 4 < len(p):
                    col = "#%02x%02x%02x" % tuple(p[k + 2:k + 5]); k += 4
                else:
                    col = None
                st["fg" if c == 38 else "bg"] = col
            k += 1
    for ch in line[pos:]:
        cells.append((ch, dict(st)))
    return cells

def wide(ch):
    import unicodedata
    return unicodedata.east_asian_width(ch) in ("W", "F")

rows_html = []
for line in lines:
    cells = parse_line(line)
    out_cells, col = [], 0
    for ch, st in cells:
        if ch == "\x1b" or ord(ch) < 32: continue
        fg, bg = st["fg"] or FG, st["bg"] or BG
        if st["r"]: fg, bg = bg, fg
        cw = 2 if wide(ch) else 1
        out_cells.append((ch, fg, bg, st, cw))
        col += cw
    # group runs
    spans, cur, buf = [], None, ""
    for ch, fg, bg, st, cw in out_cells:
        key = (fg, bg, st["b"], st["d"], st["i"], st["u"])
        if key != cur:
            if cur is not None: spans.append((cur, buf))
            cur, buf = key, ""
        ch = {0x2b24: "\u25cf"}.get(ord(ch), ch)
        if ord(ch) > 0x7f and not (0x2500 <= ord(ch) <= 0x259f):
            e = html.escape(ch)
            buf += f'<i style="display:inline-block;vertical-align:top;height:{LH}px;line-height:{LH}px;width:{cw}ch;overflow:hidden;font-style:normal;text-align:center">{e}</i>'
        else:
            buf += html.escape(ch)
    if cur is not None: spans.append((cur, buf))
    s = ""
    for (fg, bg, b, d, it, u), text in spans:
        style = f"color:{fg};background:{bg};"
        if b: style += "font-weight:700;"
        if d: style += "opacity:.6;"
        if it: style += "font-style:italic;"
        if u: style += "text-decoration:underline;"
        s += f'<span style="{style}">{text}</span>'
    rows_html.append(f'<div class="r">{s or "&nbsp;"}</div>')

PAD = 14
W = int(CW * w) + PAD * 2
H = LH * h + PAD * 2
doc = f"""<!doctype html><meta charset=utf-8><style>
html,body{{margin:0;background:{BG}}}
body{{padding:{PAD}px;width:{int(CW*w)}px;height:{LH*h}px;overflow:hidden}}
.r{{font-family:'JetBrainsMono Nerd Font','JetBrains Mono','Noto Sans Symbols 2','Adwaita Mono','Noto Sans Symbols',monospace;font-size:{FS}px;line-height:{LH}px;height:{LH}px;white-space:pre;color:{FG}}}
</style>{''.join(rows_html)}"""
tmp = tempfile.NamedTemporaryFile("w", suffix=".html", delete=False)
tmp.write(doc); tmp.close()
prof = tempfile.mkdtemp(prefix="shotprof-")
subprocess.run(["chromium", "--headless=new", "--no-sandbox", "--disable-gpu", "--hide-scrollbars",
                f"--window-size={W},{H}", "--force-device-scale-factor=2", f"--screenshot={out}",
                f"--user-data-dir=" + prof, "file://" + tmp.name],
               check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
os.unlink(tmp.name)
import shutil; shutil.rmtree(prof, ignore_errors=True)
print(out, w, "x", h)
