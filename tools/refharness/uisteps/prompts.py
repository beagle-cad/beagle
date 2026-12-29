"""Eagle 9.6.1's status-bar prompts with each command used on a real object
(refharness ui): for (command, object) pairs of the pair's board (the
routed one) and schematic, WINDOW (x y) centres the view on the object, the
command is started with no arguments, then a click on the object, a move
away, a second click and a right click, dumping the window after each step
(the status bar's prompt and the parameter toolbar). Each pair ends with
Esc and UNDO. Output under eagle-ui/prompts/<window>/.

    python tools/refharness/uisteps/prompts.py [brd|sch]
    python tools/refharness/uisteps/prompts.py report        (prompts.md)
    python tools/refharness/uisteps/prompts.py first [brd|sch]   (first.md)
"""
import json
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import tools  # noqa: E402

OUT = os.path.join(objects.UI, "prompts")
EXE = objects.EXE
BATCH = 10
TRIES = 3
CANVAS = "largest:Custom"
WINDOWS = {
    "brd": (objects.SOURCES["brd"], "Board"),
    "sch": (objects.ref("{base}.sch"), "Schematic"),
}
# Commands to try on each kind of object; "empty" is a spot with nothing.
PAIRS = {
    "brd": {
        "element": ["MOVE", "COPY", "ROTATE", "MIRROR", "DELETE", "NAME", "VALUE", "SMASH", "LOCK", "SHOW",
                    "INFO", "REPLACE", "ATTRIBUTE", "REPOSITION", "RIPUP", "CHANGE LAYER 16"],
        "wire": ["MOVE", "SPLIT", "MITER", "DELETE", "RIPUP", "ROUTE", "OPTIMIZE", "SLICE", "NAME", "MEANDER",
                 "CHANGE WIDTH 0.5", "SHOW", "INFO", "COPY"],
        "via": ["MOVE", "DELETE", "RIPUP", "CHANGE DRILL 0.4", "ROUTE", "NAME"],
        "text": ["MOVE", "ROTATE", "MIRROR", "DELETE", "CHANGE SIZE 2", "COPY"],
        "polygon": ["MOVE", "SPLIT", "DELETE", "RIPUP", "NAME", "CHANGE ISOLATE 0.5"],
        "empty": ["WIRE", "VIA", "POLYGON", "RECT", "CIRCLE", "ARC", "HOLE", "DIMENSION", "GROUP", "ROUTE",
                  "SIGNAL", "TEXT ABC", "MARK", "PAD"],
    },
    "sch": {
        "instance": ["MOVE", "COPY", "ROTATE", "MIRROR", "DELETE", "NAME", "VALUE", "SMASH", "INVOKE", "GATESWAP",
                     "REPLACE", "SHOW", "INFO", "ATTRIBUTE", "PINSWAP", "NET", "CHANGE PACKAGE"],
        "net": ["MOVE", "SPLIT", "NET", "LABEL", "DELETE", "NAME", "MITER", "SHOW", "COPY", "JUNCTION", "BUS",
                "CHANGE WIDTH 0.5", "SLICE"],
        "label": ["MOVE", "ROTATE", "MIRROR", "DELETE", "CHANGE XREF ON"],
        "junction": ["MOVE", "DELETE", "NET"],
        "text": ["MOVE", "ROTATE", "DELETE", "CHANGE SIZE 2"],
        "frame": ["MOVE", "DELETE"],
        "empty": ["NET", "BUS", "WIRE", "TEXT ABC", "FRAME", "JUNCTION", "LABEL", "RECT", "CIRCLE", "ARC",
                  "POLYGON", "GROUP", "DIMENSION"],
    },
}
# A click target's steps: name, refharness steps (the object is at the
# canvas centre).
ACTIONS = [
    ("sel", []),
    ("click1", ["mouse click %s 0.5 0.5" % CANVAS]),
    ("move", ["mouse move %s 0.62 0.4" % CANVAS]),
    ("click2", ["mouse click %s 0.62 0.4" % CANVAS]),
    ("move2", ["mouse move %s 0.7 0.55" % CANVAS]),
    ("click3", ["mouse click %s 0.7 0.55" % CANVAS]),
    ("rclick", ["mouse rclick %s 0.7 0.55" % CANVAS, "sleep 500", "menudump {p}-rclick-menu.txt"]),
]


def batches(n, done):
    """Batches of the items not done yet, up to TRIES rounds: a batch the
    harness gave up on (a UI Automation error) is started again at its
    first missing item."""
    for _ in range(TRIES):
        todo = [i for i in range(n) if not done(i)]
        if not todo:
            return
        for k in range(0, len(todo), BATCH):
            yield todo[k:k + BATCH]


def typed(dump, cmd):
    """Whether the command reached Eagle: the newest line of the command
    history in the dump is cmd. After PATTERN's dialog in a schematic the
    command line takes no more typing until Eagle is restarted, and every
    later command of the batch would show the idle prompt."""
    if not os.path.exists(dump):
        return False
    for line in open(dump, encoding="utf-8", errors="replace"):
        if line.startswith("ListItem ") and line.rstrip().endswith(" 640x14") and " at 0," in line:
            name = line[len("ListItem "):].rsplit(" at ", 1)[0].strip('"')
            if name in ("new", "1/1"):
                continue
            return name == cmd
    return False


def targets(win, path):
    """kind: (label, x, y) for each kind of object PAIRS names."""
    objs = (objects.board_objects if win == "brd" else objects.schematic_objects)(path)
    out = {k: (lab, x, y) for k, lab, x, y in objs}
    # Empty: beyond the drawing's lower left object, away from everything.
    xs = [x for _, _, x, _ in objs]
    ys = [y for _, _, _, y in objs]
    out["empty"] = ("", min(xs) - 25, min(ys) - 25)
    return out


def pairs(win, path):
    t = targets(win, path)
    return [(kind, cmd, t[kind]) for kind, cmds in PAIRS[win].items() if kind in t for cmd in cmds]


def capture(win):
    path, title = WINDOWS[win]
    drawing = os.path.basename(path)
    d = os.path.join(OUT, win)
    os.makedirs(d, exist_ok=True)
    ps = pairs(win, path)
    json.dump(ps, open(os.path.join(d, "pairs.json"), "w"))
    def done(i):
        return (os.path.exists(os.path.join(d, "p%02d-rclick.txt" % i))
                and typed(os.path.join(d, "p%02d-sel.txt" % i), ps[i][1]))
    for batch in batches(len(ps), done):
        shutil.copy(path, os.path.join(d, drawing))
        steps = ["wait " + title, "activate", objects.CMDLINE, "type GRID MM;", "key enter", "sleep 800",
                 objects.CMDLINE, "type WINDOW FIT;", "key enter", "sleep 800",
                 objects.CMDLINE, "type WINDOW 8;", "key enter", "sleep 1000"]
        for i in batch:
            kind, cmd, (lab, x, y) = ps[i]
            p = "p%02d" % i
            steps += ["mark", objects.CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1200",
                      objects.CMDLINE, "type %s" % cmd, "key enter", "sleep 800"]
            for act, acts in ACTIONS:
                steps += [a.format(p=p) for a in acts] + ["sleep 500", "dump %s-%s.txt" % (p, act),
                                                          "closenew %s-%s-closed.txt" % (p, act)]
            steps += ["key esc", "key esc", "sleep 300", objects.CMDLINE, "type UNDO;", "key enter", "sleep 600"]
        sf = os.path.join(d, "steps.txt")
        open(sf, "w").write("\n".join(steps) + "\n")
        r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "1200s", "--", os.path.join(d, drawing)],
                           capture_output=True, text=True)
        open(os.path.join(d, "run.log"), "a").write(r.stdout + r.stderr)
        print(win, "pairs %d-%d" % (batch[0], batch[-1]), flush=True)


# Every command typed alone, tried at an empty spot ("first" capture): the
# prompt it starts with and after one and two clicks.
FIRST = {
    "brd": ["INFO", "SHOW", "GROUP", "MOVE", "MIRROR", "ROTATE", "ALIGN", "COPY", "PASTE", "DELETE", "ROUTE",
            "RIPUP", "FANOUT", "VIA", "HOLE", "POLYGON", "SIGNAL", "SPLIT", "MITER", "SLICE", "MEANDER", "NAME",
            "VALUE", "SMASH", "REPOSITION", "ATTRIBUTE", "PAINTROLLER", "PATTERN", "LOCK", "PINSWAP", "OPTIMIZE",
            "LINE", "ARC", "CIRCLE", "RECT", "SPLINE", "MARK", "DIMENSION", "TEXT", "CHANGE WIDTH 1", "REPLACE",
            "FRAME"],
    "sch": ["INFO", "SHOW", "GROUP", "MOVE", "MIRROR", "ROTATE", "COPY", "PASTE", "DELETE", "NET", "BUS",
            "JUNCTION", "LABEL", "NAME", "VALUE", "SMASH", "REPOSITION", "ATTRIBUTE", "SPLIT", "MITER", "SLICE",
            "PAINTROLLER", "PATTERN", "PINSWAP", "GATESWAP", "INVOKE", "OPTIMIZE", "LINE", "ARC", "CIRCLE", "RECT",
            "POLYGON", "MARK", "DIMENSION", "TEXT", "FRAME", "MODULE", "PORT", "CHANGE WIDTH 1", "SPLINE"],
}
FIRST_ACTIONS = ACTIONS[:5]


def capture_first(win):
    path, title = WINDOWS[win]
    drawing = os.path.basename(path)
    d = os.path.join(OUT, "first-" + win)
    os.makedirs(d, exist_ok=True)
    cmds = FIRST[win]
    json.dump(cmds, open(os.path.join(d, "cmds.json"), "w"))
    _, x, y = targets(win, path)["empty"]
    last = FIRST_ACTIONS[-1][0]

    def done(i):
        return (os.path.exists(os.path.join(d, "c%02d-%s.txt" % (i, last)))
                and typed(os.path.join(d, "c%02d-sel.txt" % i), cmds[i]))
    for batch in batches(len(cmds), done):
        shutil.copy(path, os.path.join(d, drawing))
        steps = ["wait " + title, "activate", objects.CMDLINE, "type GRID MM;", "key enter", "sleep 800",
                 objects.CMDLINE, "type WINDOW (%gmm %gmm);" % (x, y), "key enter", "sleep 1000"]
        for i in batch:
            p = "c%02d" % i
            steps += ["mark", objects.CMDLINE, "type %s" % cmds[i], "key enter", "sleep 900"]
            for act, acts in FIRST_ACTIONS:
                steps += [a.format(p=p) for a in acts] + ["sleep 500", "dump %s-%s.txt" % (p, act),
                                                          "closenew %s-%s-closed.txt" % (p, act)]
            steps += ["key esc", "key esc", "key esc", "sleep 300", "closenew", objects.CMDLINE, "type UNDO;",
                      "key enter", "sleep 500"]
        sf = os.path.join(d, "steps.txt")
        open(sf, "w").write("\n".join(steps) + "\n")
        r = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "1200s", "--", os.path.join(d, drawing)],
                           capture_output=True, text=True)
        open(os.path.join(d, "run.log"), "a").write(r.stdout + r.stderr)
        print(win, "first %d-%d" % (batch[0], batch[-1]), flush=True)


def report_first():
    out = ["# Eagle 9.6.1: each command's prompts at an empty spot (prompts.py first)", ""]
    for win in WINDOWS:
        d = os.path.join(OUT, "first-" + win)
        if not os.path.exists(os.path.join(d, "cmds.json")):
            continue
        out += ["## " + win, ""]
        for i, cmd in enumerate(json.load(open(os.path.join(d, "cmds.json")))):
            parts, last = [], None
            for act, _ in FIRST_ACTIONS:
                st, params = tools.status(os.path.join(d, "c%02d-%s.txt" % (i, act)))
                c = closed(os.path.join(d, "c%02d-%s-closed.txt" % (i, act)))
                t = (st or "").strip() + (" [opened: %s]" % c if c else "")
                if st is not None and t != last:
                    parts.append("%s: %s" % (act, t))
                    last = t
            out.append("- %s: %s" % (cmd, " | ".join(parts)))
        out.append("")
    open(os.path.join(OUT, "first.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


def closed(p):
    if not os.path.exists(p):
        return ""
    # closenew writes the titles of the windows it closed, one a line.
    return ", ".join(l.strip() for l in open(p, encoding="utf-8", errors="replace") if l.strip())


def report():
    out = ["# Eagle 9.6.1 prompts with each command on an object (tools/refharness/uisteps/prompts.py)", ""]
    for win in WINDOWS:
        pp = os.path.join(OUT, win, "pairs.json")
        if not os.path.exists(pp):
            continue
        out += ["## " + win, ""]
        for i, (kind, cmd, (lab, x, y)) in enumerate(json.load(open(pp))):
            base = os.path.join(OUT, win, "p%02d" % i)
            out.append("### %s on %s %s" % (cmd, kind, lab))
            out.append("")
            last_params = None
            for act, _ in ACTIONS:
                st, params = tools.status("%s-%s.txt" % (base, act))
                if st is None:
                    continue
                line = "- %s: %s" % (act, st.strip())
                if params != last_params:
                    line += " {params: %s}" % "; ".join(x for x in params if not x.startswith("ListItem"))
                    last_params = params
                c = closed("%s-%s-closed.txt" % (base, act))
                if c:
                    line += " [opened: %s]" % c
                out.append(line)
            out.append("")
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "prompts.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    elif sys.argv[1:2] == ["first"]:
        for w in sys.argv[2:] or list(WINDOWS):
            capture_first(w)
        report_first()
    else:
        for w in sys.argv[1:] or list(WINDOWS):
            capture(w)
