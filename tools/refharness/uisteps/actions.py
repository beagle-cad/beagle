"""What each menu item of Eagle 9.6.1 that is not a dialog ("...") does,
clicked from its menu (refharness ui): the windows it opens (titles, and
their controls), the status bar's text and the window after it. Items in
submenus too; Open recent's files, Exit, Close and the Window list are
left out. Output under eagle-ui/actions/<window>/.

    python tools/refharness/uisteps/actions.py [window ...]
    python tools/refharness/uisteps/actions.py report      (actions.md)
"""
import json
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import menus  # noqa: E402
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "actions")
EXE = menus.EXE
BATCH = 8
SKIP = re.compile(r"^(Exit|Close|Save|Save all|Open recent.*|Control Panel|\d+ (Board|Schematic|Library) - .*|Open\.\.\..*)$")


def label(name):
    return re.sub(r"\s+((Ctrl|Alt|Shift)\+\S+|F\d+)$", "", name)


def leaf_items(win):
    """(top, Down count, Down count in the submenu or 0, label)."""
    d = objects.find("menus", win)
    tops = json.load(open(os.path.join(d, "menus.json")))["tops"]
    out = []
    for i, t in enumerate(tops):
        p = os.path.join(d, "m%d.txt" % i)
        m0 = menus.opened(p, menus.top_rects(d).get(t)) if os.path.exists(p) else None
        if not m0:
            continue
        rect, items = m0
        subs = {}
        for k in range(1, 40):
            q = os.path.join(d, "m%d-%d.txt" % (i, k))
            if os.path.exists(q):
                for r2, sub_items in menus.parse(q):
                    if r2 != rect and r2[0] >= rect[0] + rect[2] - 5:
                        near = [it for it in items if it[0] == "MenuItem" and abs(it[3] - r2[1]) <= 8]
                        if near:
                            subs[near[0][1]] = sub_items
        k = 0
        for kind, name, dis, y in items:
            if kind != "MenuItem":
                continue
            k += 1  # Down visits disabled items too (Qt in Eagle)
            if dis:
                continue
            lb = label(name)
            if SKIP.match(lb):
                continue
            if name in subs:
                j = 0
                for k2, n2, d2, y2 in subs[name]:
                    if k2 != "MenuItem":
                        continue
                    j += 1
                    if d2:
                        continue
                    if not label(n2).endswith("..."):
                        out.append((t, k, j, lb + " > " + label(n2)))
            elif not lb.endswith("..."):
                out.append((t, k, 0, lb))
    return out


def safe(s):
    return re.sub(r"[^A-Za-z0-9]+", "-", s).strip("-").lower()[:40]


def capture(win):
    drawing, title, cmds = menus.WINDOWS[win]
    items = leaf_items(win)
    base = objects.outdir(drawing, "actions", win)
    os.makedirs(base, exist_ok=True)
    for b0 in range(0, len(items), BATCH):
        # A fresh drawing for each batch: actions change it.
        f = menus.copy(drawing, base)
        steps = menus.start(title, cmds)
        for n in range(b0, min(b0 + BATCH, len(items))):
            t, k, j, lb = items[n]
            sub = "%02d-%s" % (n, safe(lb))
            os.makedirs(os.path.join(base, sub), exist_ok=True)
            nav = ["key down"] * k + (["key right", "sleep 500"] + ["key down"] * j if j else [])
            steps += ["wait " + title, "activate", "dump %s/before.txt" % sub, "mark", "click MenuItem:" + t, "sleep 700"] + nav + [
                "key enter", "sleep 2000", "windows", "dump %s/after.txt" % sub, "snap %s/after.png" % sub,
                "menudump %s/menu.txt" % sub, "closenew %s/opened.txt" % sub, "key esc", "key esc", "sleep 500"]
        sf = os.path.join(base, "steps-%d.txt" % b0)
        open(sf, "w").write("\n".join(steps) + "\n")
        args = [EXE, "ui", "-steps", sf, "-out", base, "-timeout", "900s", "--"]
        if f:
            args.append(f)
        r = subprocess.run(args, capture_output=True, text=True)
        open(os.path.join(base, "run.log"), "a").write(r.stdout + r.stderr)
        print(win, "actions %d-%d" % (b0, min(b0 + BATCH, len(items)) - 1), flush=True)
    json.dump(items, open(os.path.join(base, "items.json"), "w"))


def status(dump):
    if not os.path.exists(dump):
        return None
    after = False
    for line in open(dump, encoding="utf-8", errors="replace"):
        if line.startswith("StatusBar"):
            after = True
            continue
        if after and line.startswith("Text "):
            m = re.match(r'^Text "(.*)" ', line)
            return m.group(1) if m else ""
    return ""


def report():
    out = ["# Eagle 9.6.1 menu items that are not dialogs, clicked (tools/refharness/uisteps/actions.py)", ""]
    for win in menus.WINDOWS:
        p = objects.find("actions", win, "items.json")
        if not os.path.exists(p):
            continue
        out += ["## " + win, ""]
        for n, (t, k, j, lb) in enumerate(json.load(open(p))):
            op, mn, after = (objects.find("actions", win, "%02d-%s" % (n, safe(lb)), f)
                             for f in ("opened.txt", "menu.txt", "after.txt"))
            opened = open(op).read().split("\n") if os.path.exists(op) else []
            menu = re.findall(r'^MenuItem "([^"]*)"', open(mn, errors="replace").read(), re.M) if os.path.exists(mn) else []
            out.append("- %s > %s: status %r%s%s" % (t.split(" Alt+")[0], lb, status(after),
                                                    ("; opened " + ", ".join(o for o in opened if o)) if any(opened) else "",
                                                    ("; menu " + ", ".join(menu[:8])) if menu else ""))
        out.append("")
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "actions.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    else:
        for w in sys.argv[1:] or list(menus.WINDOWS):
            capture(w)
