"""Open every menu item of Eagle 9.6.1 that leads to a dialog ("...") from
its menu, the way a user does, and capture the dialog: its controls, every
tab, a picture (refharness ui). Uses the menus captured by menus.py; output
under eagle-ui/dialogs/<window>/<n>-<label>/.

    python tools/refharness/uisteps/dialogs.py [window ...]
    python tools/refharness/uisteps/dialogs.py report     (dialogs.md)
"""
import json
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import menus  # noqa: E402
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "dialogs")
EXE = menus.EXE
BATCH = 10


def dialog_items(win):
    """(top index, top name, Down count, label) for each "..." item."""
    d = objects.find("menus", win)
    tops = json.load(open(os.path.join(d, "menus.json")))["tops"]
    out = []
    for i, t in enumerate(tops):
        p = os.path.join(d, "m%d.txt" % i)
        m0 = menus.opened(p, menus.top_rects(d).get(t)) if os.path.exists(p) else None
        if not m0:
            continue
        items = [it for it in m0[1] if it[0] == "MenuItem"]
        k = 0
        for kind, name, dis, y in items:
            k += 1  # Down visits disabled items too (Qt in Eagle)
            if dis:
                continue
            label = re.sub(r"\s+((Ctrl|Alt|Shift)\+\S+|F\d+)$", "", name)
            if label.endswith("..."):
                out.append((i, t, k, label))
    return out


def safe(s):
    return re.sub(r"[^A-Za-z0-9]+", "-", s).strip("-").lower()[:40]


def capture(win):
    drawing, title, cmds = menus.WINDOWS[win]
    items = dialog_items(win)
    base = objects.outdir(drawing, "dialogs", win)
    os.makedirs(base, exist_ok=True)
    for b0 in range(0, len(items), BATCH):
        f = menus.copy(drawing, base)
        steps = menus.start(title, cmds)
        for n in range(b0, min(b0 + BATCH, len(items))):
            i, t, k, label = items[n]
            sub = "%02d-%s" % (n, safe(label))
            os.makedirs(os.path.join(base, sub), exist_ok=True)
            steps += ["wait " + title, "activate", "mark", "click MenuItem:" + t, "sleep 700"] + ["key down"] * k + [
                "key enter", "sleep 1500", "trynew", "dump %s/dialog.txt" % sub, "snap %s/dialog.png" % sub,
                "tabs %s/tab" % sub, "closenew", "sleep 500"]
        sf = os.path.join(base, "steps-%d.txt" % b0)
        open(sf, "w").write("\n".join(steps) + "\n")
        args = [EXE, "ui", "-steps", sf, "-out", base, "-timeout", "900s", "--"]
        if f:
            args.append(f)
        r = subprocess.run(args, capture_output=True, text=True)
        open(os.path.join(base, "run.log"), "a").write(r.stdout + r.stderr)
        print(win, "dialogs %d-%d" % (b0, min(b0 + BATCH, len(items)) - 1), flush=True)
    json.dump(items, open(os.path.join(base, "items.json"), "w"))


def report():
    out = ["# Eagle 9.6.1 dialogs opened from the menus (tools/refharness/uisteps/dialogs.py)", ""]
    for win in menus.WINDOWS:
        p = objects.find("dialogs", win, "items.json")
        if not os.path.exists(p):
            continue
        out += ["## " + win, ""]
        for n, (i, t, k, label) in enumerate(json.load(open(p))):
            d = objects.find("dialogs", win, "%02d-%s" % (n, safe(label)), "dialog.txt")
            title = open(d, encoding="utf-8", errors="replace").readline().strip() if os.path.exists(d) else "(no dialog captured)"
            out.append("- %s > %s: %s" % (t.split(" Alt+")[0], label, title))
        out.append("")
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "dialogs.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    else:
        for w in sys.argv[1:] or list(menus.WINDOWS):
            capture(w)
