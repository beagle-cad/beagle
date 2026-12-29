"""Each dialog Eagle opens from a menu (tools/refharness/uisteps/dialogs.py,
eagle-ui/dialogs, see captures.py), opened the same way in Beagle, and their
controls compared by label: Eagle's buttons, check boxes, radio buttons,
tabs and texts (shortcut suffixes such as "OK Enter" removed) against
Beagle's (dlg:, check:, radio:, tab:, field: and the texts it draws). The
result goes to out/gui/dialogs/compare.md.

    python tools/pybeagle/dialogs_compare.py [window ...]
"""
import json
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from beagle import Beagle, REPO  # noqa: E402
import captures  # noqa: E402
import menus as bmenus  # noqa: E402

OUT = os.path.join(REPO, "out", "gui", "dialogs")
SUFFIX = re.compile(r"\s+((Ctrl|Alt|Shift)\+\S+|Enter|Esc|F\d+)$")
# Windows that are not dialogs to compare: native file dialogs (the
# operating system's), ULP dialogs, cloud ones.
SKIP_TITLES = ("Open", "Save as", "Write", "Eagle: ", "Proxy Settings", "Data Collection and Use", "Error")


def eagle_controls(path):
    labels = set()
    for line in open(path, encoding="utf-8", errors="replace"):
        m = re.match(r'^(Button|CheckBox|RadioButton|TabItem|Text|Group) "([^"]+)"', line)
        if not m or m.group(1) == "Button" and m.group(2) in ("Close", "Minimize", "Maximize"):
            continue
        lab = SUFFIX.sub("", m.group(2)).rstrip(":").strip()
        if lab and len(lab) < 60:
            labels.add(lab)
    return labels


def beagle_controls(b, title):
    labels = set()
    for x in b.buttons():
        if x["window"] != title:
            continue
        kind, _, lab = x["name"].partition(":")
        if kind in ("dlg", "check", "radio", "tab", "field", "item", "combo") and lab:
            labels.add(lab.strip().rstrip(":"))
    return labels


def compare(wins):
    os.makedirs(OUT, exist_ok=True)
    out = ["# Dialogs: Eagle 9.6.1 against Beagle (opened from the same menu item)", ""]
    for win in wins:
        items_p = captures.find("dialogs", win, "items.json")
        if not os.path.exists(items_p):
            continue
        drawing, title_part, cmds = bmenus.WINDOWS[win]
        items = json.load(open(items_p))
        out += ["## " + win, ""]
        for n, (i, top, k, label) in enumerate(items):
            sub = "%02d-%s" % (n, re.sub(r"[^A-Za-z0-9]+", "-", label).strip("-").lower()[:40])
            dp = captures.find("dialogs", win, sub, "dialog.txt")
            if not os.path.exists(dp):
                out.append("- %s > %s: Eagle opened no dialog" % (top.split(" Alt+")[0], label))
                continue
            etitle = open(dp, encoding="utf-8", errors="replace").readline().strip()[len("window "):].strip('"')
            if any(etitle.startswith(s) for s in SKIP_TITLES):
                out.append("- %s > %s: %s (not compared)" % (top.split(" Alt+")[0], label, etitle))
                continue
            files = bmenus.files(drawing)
            with Beagle.launch(files, single=False, libpath=[bmenus.BASE]) as b:
                b.wait(10)
                for c in cmds:
                    b.exec_(c)
                    b.wait(5)
                ws = [w for w in (b.state()["windows"] or []) if title_part in w.get("title", "")]
                if drawing and not ws:
                    out.append("- %s > %s: no Beagle window" % (top, label))
                    continue
                bar = ws[0]["title"] if ws else "##MainMenuBar"
                if ws:
                    b.front(window=ws[0]["number"])
                    b.wait(5)
                before = set(q["name"] for q in b.windows())
                try:
                    b.native_click("menu:%s@%s" % (top.split(" Alt+")[0], bar))
                except Exception as e:
                    out.append("- %s > %s: Beagle's menu could not be clicked (%s)" % (top, label, e))
                    continue
                b.wait(5)
                pops = [q for q in b.windows() if q["name"] not in before]
                if not pops:
                    out.append("- %s > %s: Beagle's menu did not open" % (top, label))
                    continue
                before = set(q["name"] for q in b.windows())
                blabel = SUFFIX.sub("", label)
                try:
                    b.native_click("item:%s@%s" % (blabel, pops[0]["name"]))
                except Exception as e:
                    out.append("- %s > %s: Beagle has no such item (%s)" % (top.split(" Alt+")[0], label, e))
                    continue
                b.wait(10)
                new = [q for q in b.windows() if q["name"] not in before and not q.get("tooltip")]
                if not new:
                    out.append("- %s > %s: Eagle \"%s\"; Beagle opened nothing" % (top.split(" Alt+")[0], label, etitle))
                    continue
                btitle = new[0]["name"]
                shot = os.path.join(OUT, win, sub)
                os.makedirs(os.path.dirname(shot), exist_ok=True)
                try:
                    b.screenshot(shot + ".png")
                except Exception:
                    pass
                e, bl = eagle_controls(dp), beagle_controls(b, btitle)
                miss = sorted(e - bl)
                extra = sorted(bl - e)
                ok = "same title" if btitle.split("###")[0] == etitle else "title \"%s\" vs Beagle \"%s\"" % (etitle, btitle)
                out.append("- %s > %s: %s; missing in Beagle: %s; only in Beagle: %s" % (
                    top.split(" Alt+")[0], label, ok, ", ".join(miss) or "none", ", ".join(extra) or "none"))
        out.append("")
        open(os.path.join(OUT, "compare.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print("\n".join(out))


if __name__ == "__main__":
    compare(sys.argv[1:] or list(bmenus.WINDOWS))
