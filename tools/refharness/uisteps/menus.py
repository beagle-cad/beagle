"""Capture every menu of Eagle 9.6.1's windows (refharness ui): each menu
bar entry's items and, for each item, its submenu (opened with Right), as
UI Automation reports them, under eagle-ui/menus/<window>/.

    python tools/refharness/uisteps/menus.py [window ...]
    python tools/refharness/uisteps/menus.py report   # menus.md: the trees

Qt reports an open popup menu as a top-level Menu element (the menudump
step). Each item is reached afresh (menu bar entry, Down k times, Right),
since Right on an item without a submenu moves to the next menu bar entry
instead.
"""
import json
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

REPO = objects.REPO
OUT = os.path.join(objects.UI, "menus")
EXE = objects.EXE

# window: (drawing or None, title to wait for, commands typed first)
WINDOWS = {
    "cp": (None, "Control Panel", []),
    "sch": ("{base}.sch", "Schematic", []),
    "brd": ("{base}.brd", "Board", []),
    "lbr": ("beagle-test.lbr", ".lbr", []),
    "lbr-pac": ("beagle-test.lbr", ".lbr", ["EDIT R0805.pac"]),
    "lbr-sym": ("beagle-test.lbr", ".lbr", ["EDIT R.sym"]),
    "lbr-dev": ("beagle-test.lbr", ".lbr", ["EDIT R.dev"]),
}

ITEM = re.compile(r'^(MenuItem|Separator|Menu) "(.*)"( disabled)? at (-?\d+),(-?\d+) (\d+)x(\d+)')


def copy(drawing, d):
    """A copy of a window's drawing in d (None without one)."""
    if not drawing:
        return None
    src = objects.ref(drawing)
    f = os.path.join(d, os.path.basename(src))
    shutil.copy(src, f)
    return f


def run(d, f, steps, timeout="600s"):
    sf = os.path.join(d, "steps.txt")
    with open(sf, "w") as fh:
        fh.write("\n".join(steps) + "\n")
    args = [EXE, "ui", "-steps", sf, "-out", d, "-timeout", timeout, "--"]
    if f:
        args.append(f)
    r = subprocess.run(args, capture_output=True, text=True)
    return r.stdout + r.stderr


def start(title, cmds):
    out = ["wait " + title, "activate"]
    for c in cmds:
        out += ["click Edit:", "type %s;" % c, "key enter", "sleep 1500"]
    return out


def menus_of(dump):
    """The menu bar entries in a window dump ("File Alt+F", ...)."""
    out = []
    for line in open(dump, encoding="utf-8", errors="replace"):
        m = re.match(r'^MenuItem "(\w[\w ]*? Alt\+\w)"', line)
        if m:
            out.append(m.group(1))
    return out


def parse(path):
    """The menus in a menudump: [(rect, [(kind, name, disabled, y)])]."""
    menus = []
    for line in open(path, encoding="utf-8", errors="replace"):
        m = ITEM.match(line.strip())
        if not m:
            continue
        kind, name, dis, x, y, w, h = m.groups()
        if kind == "Menu":
            menus.append(((int(x), int(y), int(w), int(h)), []))
        elif menus:
            menus[-1][1].append((kind, name, bool(dis), int(y)))
    # A menu at the screen's corner is a hidden one Eagle keeps (the
    # library editor's "Change: Group"), not the one open.
    return [m for m in menus if m[0][:2] != (0, 0)]


def top_rects(d):
    """Each menu bar entry's rectangle in the window dump main.txt."""
    out = {}
    p = os.path.join(d, "main.txt")
    if os.path.exists(p):
        for line in open(p, encoding="utf-8", errors="replace"):
            m = re.match(r'^MenuItem "(\w[\w ]*? Alt\+\w)" at (-?\d+),(-?\d+) (\d+)x(\d+)', line)
            if m:
                out[m.group(1)] = tuple(int(v) for v in m.groups()[1:])
    return out


def opened(path, rect=None):
    """The menu a click on a menu bar entry (rect) opened: of the menus in a
    menudump (Eagle keeps hidden ones, some placed anywhere on the screen),
    the one just below the entry; the first without rect."""
    ms = parse(path)
    if not ms or rect is None:
        return ms[0] if ms else None
    x, y, w, h = rect
    below = [m for m in ms if m[0][1] >= y + h - 8]
    if not below:
        return None
    return min(below, key=lambda m: abs(m[0][0] - x) + abs(m[0][1] - (y + h)))


def capture(win):
    drawing, title, cmds = WINDOWS[win]
    d = objects.outdir(drawing, "menus", win)
    os.makedirs(d, exist_ok=True)
    f = copy(drawing, d)
    # The window, its menu bar.
    run(d, f, start(title, cmds) + ["dump main.txt", "snap main.png"], "120s")
    tops = menus_of(os.path.join(d, "main.txt"))
    # Each menu as it opens.
    steps = start(title, cmds)
    for i, t in enumerate(tops):
        steps += ["click MenuItem:" + t, "sleep 900", "menudump m%d.txt" % i, "key esc", "key esc", "sleep 300"]
    run(d, f, steps)
    # Each enabled item: Right, to see a submenu.
    steps = start(title, cmds)
    for i, t in enumerate(tops):
        p = os.path.join(d, "m%d.txt" % i)
        if not os.path.exists(p):
            continue
        m0 = opened(p, top_rects(d).get(t))
        if not m0:
            continue
        items = [it for it in m0[1] if it[0] == "MenuItem"]
        for k in range(1, len(items) + 1):
            # Only items that can hold a submenu: not those ending in "..."
            # (they open dialogs). Items with a submenu may still show a
            # shortcut (the schematic's Import Alt+I). Down counts every
            # item; a disabled one is skipped, which the parent matching by
            # position allows for.
            if re.search(r"\.\.\.(\s\S+)?$", items[k - 1][1]) or items[k - 1][2]:
                continue
            steps += ["click MenuItem:" + t, "sleep 700"] + ["key down"] * k + ["key right", "sleep 700",
                      "menudump m%d-%d.txt" % (i, k), "key esc", "key esc", "key esc", "sleep 300"]
    run(d, f, steps, "1800s")
    json.dump({"tops": tops}, open(os.path.join(d, "menus.json"), "w"))
    print(win, len(tops), "menus")


def tree(win):
    """The menu tree of a captured window, as text lines."""
    d = objects.find("menus", win)
    tops = json.load(open(os.path.join(d, "menus.json")))["tops"]
    lines = []
    for i, t in enumerate(tops):
        p = os.path.join(d, "m%d.txt" % i)
        m0 = opened(p, top_rects(d).get(t)) if os.path.exists(p) else None
        if not m0:
            lines.append("%s: (not captured)" % t)
            continue
        rect, items = m0
        subs = {}
        for k in range(1, len(items) + 1):
            q = os.path.join(d, "m%d-%d.txt" % (i, k))
            if not os.path.exists(q):
                continue
            # A submenu: another menu level with an item of this one (the
            # item it opened from).
            for r2, sub_items in parse(q):
                if r2 == rect or r2[0] < rect[0] + rect[2] - 5:
                    continue
                near = [it for it in items if it[0] == "MenuItem" and abs(it[3] - r2[1]) <= 8]
                if near:
                    subs[near[0][1]] = sub_items
        lines.append(t.split(" Alt+")[0])
        for kind, name, dis, y in items:
            if kind == "Separator":
                lines.append("    ---")
                continue
            lines.append("    " + name + (" (disabled)" if dis else ""))
            for k2, n2, d2, y2 in subs.get(name, []):
                lines.append("        " + ("---" if k2 == "Separator" else n2 + (" (disabled)" if d2 else "")))
    return lines


def report():
    out = ["# Eagle 9.6.1 menus (refharness ui, tools/refharness/uisteps/menus.py)", ""]
    for win in WINDOWS:
        if os.path.exists(objects.find("menus", win, "menus.json")):
            out += ["## " + win, "", "```"] + tree(win) + ["```", ""]
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "menus.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    else:
        for w in sys.argv[1:] or list(WINDOWS):
            capture(w)
