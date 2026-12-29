"""What each palette tool of Eagle 9.6.1 does with the mouse (refharness ui):
for each command button of a window, select it, then move, click, click
again, right click (and its context menu), middle click, double click,
left drag, right drag, and Shift / Ctrl / Alt clicks on the canvas. After
each step the window is dumped: the status bar's prompt, the parameter
toolbar and any window or menu that opened show what the step did.
Output under eagle-ui/tools/<window>/.

    python tools/refharness/uisteps/tools.py [window ...]     (brd, sch)
    python tools/refharness/uisteps/tools.py report            (tools.md)
"""
import json
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "tools")
EXE = objects.EXE
WINDOWS = objects.WINDOWS
# Cloud features (Fusion 360), which Beagle leaves out.
SKIP = {"Edit3d"}
BATCH = 8

# (step name, refharness steps): mouse on the canvas (the largest Custom
# control) at fractions of its size.
CANVAS = "largest:Custom"
ACTIONS = [
    ("move", ["mouse move %s 0.35 0.35" % CANVAS]),
    ("click1", ["mouse click %s 0.35 0.35" % CANVAS]),
    ("move2", ["mouse move %s 0.5 0.45" % CANVAS]),
    ("click2", ["mouse click %s 0.5 0.45" % CANVAS]),
    ("rclick", ["mouse rclick %s 0.5 0.45" % CANVAS, "sleep 500", "menudump {p}-rclick-menu.txt", "key esc"]),
    ("mclick", ["mouse mclick %s 0.55 0.5" % CANVAS]),
    ("click3", ["mouse click %s 0.6 0.5" % CANVAS]),
    ("dclick", ["mouse dclick %s 0.65 0.55" % CANVAS]),
    ("drag", ["mouse down %s 0.3 0.7" % CANVAS, "mouse drag %s 0.35 0.72" % CANVAS,
              "mouse drag %s 0.42 0.78" % CANVAS, "mouse up %s 0.42 0.78" % CANVAS]),
    ("rdrag", ["mouse rdown %s 0.3 0.7" % CANVAS, "mouse rdrag %s 0.35 0.72" % CANVAS,
               "mouse rdrag %s 0.42 0.78" % CANVAS, "mouse rup %s 0.42 0.78" % CANVAS, "sleep 400",
               "menudump {p}-rdrag-menu.txt", "key esc"]),
    ("shift", ["mouse shift+click %s 0.45 0.6" % CANVAS]),
    ("ctrl", ["mouse ctrl+click %s 0.5 0.6" % CANVAS]),
    ("alt", ["mouse alt+click %s 0.55 0.6" % CANVAS]),
]


def tools_of(dump):
    """The command buttons of a window dump: (type, name)."""
    out, on = [], False
    for line in open(dump, encoding="utf-8", errors="replace"):
        if line.startswith('ToolBar "Command buttons"'):
            on = True
            continue
        if line.startswith("ToolBar ") and on:
            break
        m = re.match(r'^(CheckBox|MenuItem|Button) "([^"]+)"', line)
        if on and m and m.group(2) not in SKIP:
            out.append((m.group(1), m.group(2)))
    return out


def batches(n, done, tries=3):
    """Batches of the items not done yet, up to tries rounds: a batch the
    harness gave up on (a UI Automation error) is started again at its
    first missing item."""
    for _ in range(tries):
        todo = [i for i in range(n) if not done(i)]
        if not todo:
            return
        for k in range(0, len(todo), BATCH):
            yield todo[k:k + BATCH]


def run(d, drawing, steps, timeout):
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    args = [EXE, "ui", "-steps", sf, "-out", d, "-timeout", timeout, "--", os.path.join(d, drawing)]
    r = subprocess.run(args, capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "a").write(r.stdout + r.stderr)


def capture(win):
    drawing, title = WINDOWS[win]
    d = os.path.join(OUT, win)
    if os.path.exists(os.path.join(d, "tools.json")) and not os.environ.get("TOOLS_AGAIN"):
        print(win, "already captured (TOOLS_AGAIN=1 to redo)")
        return
    os.makedirs(d, exist_ok=True)
    main = objects.find("menus", win, "main.txt")
    if not os.path.exists(main):
        shutil.copy(objects.ref(drawing), os.path.join(d, drawing))
        run(d, drawing, ["wait " + title, "dump main.txt"], "120s")
        main = os.path.join(d, "main.txt")
    tools = tools_of(main)
    json.dump(tools, open(os.path.join(d, "tools.json"), "w"))
    def done(i):
        # A dropdown button's menu, else the last mouse step.
        last = "sel" if tools[i][0] == "MenuItem" else ACTIONS[-1][0]
        return os.path.exists(os.path.join(d, "t%02d-%s.txt" % (i, last)))

    for batch in batches(len(tools), done):
        shutil.copy(objects.ref(drawing), os.path.join(d, drawing))
        steps = ["wait " + title, "activate"]
        for i in batch:
            typ, name = tools[i]
            p = "t%02d" % i
            steps += ["mark", "click %s:%s" % (typ, name), "sleep 800", "dump %s-sel.txt" % p,
                      "menudump %s-sel-menu.txt" % p, "closenew %s-sel-closed.txt" % p]
            if typ == "MenuItem":
                # A button with a dropdown: only its menu is captured here
                # (Esc closes it; the mouse is tried with its commands
                # elsewhere). No Esc otherwise: it would end the command.
                steps += ["key esc", "key esc", "sleep 300"]
                continue
            for act, acts in ACTIONS:
                steps += [a.format(p=p) for a in acts] + ["sleep 400", "dump %s-%s.txt" % (p, act),
                                                          "closenew %s-%s-closed.txt" % (p, act)]
            steps += ["key esc", "key esc", "sleep 300"]
        run(d, drawing, steps, "1500s")
        print(win, "tools %d-%d" % (batch[0], batch[-1]), flush=True)


def status(dump):
    """The status bar's text and the parameter toolbar's controls."""
    if not os.path.exists(dump):
        return None, []
    st, params, on, after = "", [], False, False
    for line in open(dump, encoding="utf-8", errors="replace"):
        if line.startswith("error: "):
            return "(dump failed: %s)" % line[len("error: "):].strip(), []
        if line.startswith("StatusBar"):
            after = True
            continue
        if after and line.startswith("Text "):
            m = re.match(r'^Text "(.*)" ', line)
            if m and m.group(1):
                st = m.group(1)
            after = False
        if line.startswith('ToolBar "Parameters"'):
            on = True
            continue
        if line.startswith("ToolBar ") and on:
            on = False
        if on:
            m = re.match(r'^(\w+) "([^"]*)"(.*?) at ', line)
            if m and m.group(1) not in ("Custom", "Separator", "Thumb"):
                params.append("%s %s%s" % (m.group(1), m.group(2), m.group(3)))
    return st, params


def report():
    out = ["# Eagle 9.6.1 palette tools with the mouse (tools/refharness/uisteps/tools.py)", ""]
    for win in WINDOWS:
        d = os.path.join(OUT, win)
        if not os.path.exists(os.path.join(d, "tools.json")):
            continue
        out += ["## " + win, ""]
        for i, (typ, name) in enumerate(json.load(open(os.path.join(d, "tools.json")))):
            p = os.path.join(d, "t%02d" % i)
            st, params = status(p + "-sel.txt")
            out += ["### " + name, "", "- Parameters: " + ("; ".join(params) or "(none)")]
            # A dropdown button: only its menu is captured (capture()).
            acts = ["sel"] if typ == "MenuItem" else ["sel"] + [a for a, _ in ACTIONS]
            if typ == "MenuItem":
                out.append("- (a dropdown button: the mouse is captured with its commands)")
            for act in acts:
                s2, _ = status("%s-%s.txt" % (p, act))
                extra = []
                for suffix, what in (("-closed.txt", "opened"), ("-menu.txt", "menu")):
                    f = "%s-%s%s" % (p, act, suffix)
                    if os.path.exists(f) and os.path.getsize(f):
                        txt = open(f, encoding="utf-8", errors="replace").read()
                        if what == "menu":
                            items = re.findall(r'^MenuItem "([^"]*)"', txt, re.M)
                            if items:
                                extra.append("menu: " + ", ".join(items))
                        else:
                            extra.append("opened: " + ", ".join(t for t in txt.split("\n") if t))
                out.append("- %s: %s%s" % (act, s2 if s2 is not None else "(no dump)", (" [" + "; ".join(extra) + "]") if extra else ""))
            out.append("")
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "tools.md"), "w", encoding="utf-8").write("\n".join(out))
    print("\n".join(out[:80]))


if __name__ == "__main__":
    if sys.argv[1:] == ["report"]:
        report()
    else:
        for w in sys.argv[1:] or list(WINDOWS):
            capture(w)
