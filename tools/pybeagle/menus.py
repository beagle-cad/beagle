"""Beagle's menus, walked through the automation API the way
tools/refharness/uisteps/menus.py walks Eagle's: each menu bar entry, its
items and each submenu, for the same windows, as text trees under
out/gui/menus/beagle/<window>.txt; then a comparison with Eagle's
(eagle-ui/menus, see captures.py) in out/gui/menus/compare.md.

    python tools/pybeagle/menus.py [window ...]   (bin/beagle.exe)
    python tools/pybeagle/menus.py compare    (only the comparison)
"""
import os
import re
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402
import captures  # noqa: E402
import testfix  # noqa: E402

BASE = os.path.join(REPO, "testdata", "parity", "base")
OUT = os.path.join(REPO, "out", "gui", "menus")
EAGLE_PY = os.path.join(REPO, "tools", "refharness", "uisteps")

# window: (drawing or None, title part, commands run first)
WINDOWS = {
    "cp": (None, "Control Panel", []),
    "sch": ("{base}.sch", "Schematic", []),
    "brd": ("{base}.brd", "Board", []),
    "lbr": ("beagle-test.lbr", ".lbr", []),
    "lbr-pac": ("beagle-test.lbr", ".lbr", ["EDIT R0805.pac;"]),
    "lbr-sym": ("beagle-test.lbr", ".lbr", ["EDIT R.sym;"]),
    "lbr-dev": ("beagle-test.lbr", ".lbr", ["EDIT R.dev;"]),
}


def files(drawing):
    """The files Beagle is started with for a window's drawing."""
    return [testfix.path(os.path.join(BASE, drawing))] if drawing else []


def popups(b):
    return [w for w in b.windows() if w.get("popup")]


def items_of(b, popup):
    xs = [x for x in b.buttons() if x["window"] == popup and x["name"].split(":")[0] in ("item", "menu", "check")]
    xs.sort(key=lambda x: (x["y"], x["x"]))
    return xs


def walk(b, title):
    lines = []
    bar = title if title != "Control Panel" else "##MainMenuBar"
    tops = [x for x in b.buttons() if x["name"].startswith("menu:") and x["window"] == bar]
    tops.sort(key=lambda x: x["x"])
    for t in tops:
        name = t["name"][5:]
        before = set(p["name"] for p in popups(b))
        b.native_click(t["name"] + "@" + bar)
        b.wait(5)
        new = [p for p in popups(b) if p["name"] not in before]
        lines.append(name)
        if not new:
            lines.append("    (did not open)")
            continue
        pop = new[0]["name"]
        own = items_of(b, pop)
        for x in own:
            label = x["name"].split(":", 1)[1]
            lines.append("    " + label + (" (disabled)" if x.get("disabled") else ""))
            if x["name"].startswith("menu:") and not x.get("disabled"):
                # A submenu's items are reported under the menu it opens
                # from: the ones that weren't there before.
                seen = set((y["name"], y["x"], y["y"]) for y in own)
                b.native_click(x["name"] + "@" + pop)
                b.wait(8)
                subs = [y for p2 in [pop] + [p["name"] for p in popups(b) if p["name"] != pop]
                        for y in items_of(b, p2) if (y["name"], y["x"], y["y"]) not in seen and y["x"] > x["x"] + 20]
                for y in sorted(subs, key=lambda y: y["y"]):
                    lines.append("        " + y["name"].split(":", 1)[1] + (" (disabled)" if y.get("disabled") else ""))
                b.native_move(x["name"] + "@" + pop)
                b.wait(3)
        b.key("esc")
        b.key("esc")
        b.wait(3)
    return lines


def capture(names):
    os.makedirs(os.path.join(OUT, "beagle"), exist_ok=True)
    for win in names or list(WINDOWS):
        drawing, title, cmds = WINDOWS[win]
        with Beagle.launch(files(drawing), single=False, invisible=False) as b:
            b.wait(10)
            for c in cmds:
                b.exec_(c)
                b.wait(5)
            wins = [w for w in b.windows() if not w.get("popup") and title in w.get("title", w.get("name", ""))]
            if not wins:
                print(win, "no window", [w.get("name") for w in b.windows()])
                continue
            t = wins[0].get("title", wins[0].get("name"))
            lines = walk(b, t)
        open(os.path.join(OUT, "beagle", win + ".txt"), "w", encoding="utf-8").write("\n".join(lines) + "\n")
        print(win, sum(1 for l in lines if not l.startswith(" ")), "menus")


SHORTCUT = re.compile(r"\s+((Ctrl|Alt|Shift|Meta)\+\S+|F\d+|Del|Esc)(\s.*)?$")


def norm(line):
    """A menu line without its shortcut and disabled mark, for comparing."""
    s = line.strip().replace(" (disabled)", "")
    s = SHORTCUT.sub("", s)
    return s.replace("&", "").strip()


def tree_lines(lines):
    """(path, label) for each item: path is "Menu" or "Menu/Submenu"."""
    out, top, item = [], None, None
    for l in lines:
        if not l.strip() or l.strip() == "---":
            continue
        depth = (len(l) - len(l.lstrip(" "))) // 4
        if depth == 0:
            top = norm(l)
        elif depth == 1:
            item = norm(l)
            out.append((top, item))
        else:
            out.append((top + "/" + item, norm(l)))
    return out


def compare():
    sys.path.insert(0, EAGLE_PY)
    import menus as emenus  # tools/refharness/uisteps/menus.py
    out = ["# Menus: Eagle 9.6.1 against Beagle", "",
           "Eagle: eagle-ui/menus (refharness ui); Beagle: out/gui/menus/beagle. Items compared by",
           "label without shortcuts. Open recent's file names are left out.", ""]
    for win in WINDOWS:
        ep = captures.find("menus", win, "menus.json")
        bp = os.path.join(OUT, "beagle", win + ".txt")
        if not (os.path.exists(ep) and os.path.exists(bp)):
            out += ["## %s" % win, "", "(not captured: %s)" % ("Eagle" if not os.path.exists(ep) else "Beagle"), ""]
            continue
        e = [x for x in tree_lines(emenus.tree(win)) if "Open recent" not in x[0]]
        bl = [x for x in tree_lines(open(bp, encoding="utf-8").read().splitlines()) if "Open recent" not in x[0]]
        es, bs = set(e), set(bl)
        missing = [x for x in e if x not in bs]
        extra = [x for x in bl if x not in es]
        out += ["## %s: Eagle %d items, Beagle %d; missing in Beagle %d, extra %d" % (win, len(e), len(bl), len(missing), len(extra)), ""]
        if missing:
            out += ["Missing in Beagle:", ""] + ["- %s > %s" % m for m in missing] + [""]
        if extra:
            out += ["Only in Beagle:", ""] + ["- %s > %s" % m for m in extra] + [""]
    p = os.path.join(OUT, "compare.md")
    open(p, "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] != ["compare"]:
        capture(sys.argv[1:])
    compare()
