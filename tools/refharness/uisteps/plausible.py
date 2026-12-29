"""Eagle 9.6.1's plausibility check of the design rules (refharness ui):
which Clearance values it compares, and when it asks. Each case is the
fanout board with some clearances changed, its DRC dialog opened, and
Check (or Apply, OK) clicked; the question, if one comes, is dumped. Output
under eagle-ui/plausible/<case>/.

    python tools/refharness/uisteps/plausible.py [case ...]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

REPO = objects.REPO
OUT = os.path.join(objects.COMMON, "plausible")
EXE = objects.EXE
SRC = os.path.join(REPO, "testdata", "parity", "base", "fanout.brd")
CMDLINE = objects.CMDLINE
NL = chr(10)

DIFF = ["mdWireWire", "mdWirePad", "mdWireVia", "mdPadPad", "mdPadVia", "mdViaVia"]
SAME = ["mdSmdPad", "mdSmdVia", "mdSmdSmd"]


def rules(diff="10mil", same="0mil", **over):
    r = {n: diff for n in DIFF}
    r.update({n: same for n in SAME})
    r.update(over)
    return r


CASES = {}
# Controls: Eagle's new-board rules (all 6 mil) and a manufacturer's.
CASES["base"] = {}
CASES["fab"] = rules("0.15mm", "6mil", mdPadPad="0.2mm", mdViaVia="0.2mm")
# Each same-signal value above one different-signal value.
for s in SAME:
    for d in DIFF:
        CASES["s-%s-%s" % (s[2:], d[2:])] = rules(**{s: "6mil", d: "5mil"})
    # Equal is not larger.
    CASES["eq-%s" % s[2:]] = rules(**{s: "6mil", "mdWireWire": "6mil"})
    # Above every different value.
    CASES["all-%s" % s[2:]] = rules(**{s: "11mil"})
# Same signals 0 (their check off) with a small different value.
CASES["samezero"] = rules(mdWireWire="1mil")
# The other clearances: which belong to the groups.
CASES["vvsame-low"] = rules(same="6mil", mdViaViaSameLayer="5mil")
CASES["vvsame-high"] = rules(same="6mil", mdViaViaSameLayer="20mil")
CASES["copper-low"] = rules(same="6mil", mdCopperDimension="5mil")
CASES["drill-low"] = rules(same="6mil", mdDrill="5mil")
# Zeros among the different-signal values, and the others.
for d in DIFF + ["mdViaViaSameLayer", "mdCopperDimension", "mdDrill"]:
    CASES["zero-%s" % d[2:]] = rules(**{d: "0mil"})
# Both warnings at once.
CASES["both"] = rules(same="6mil", mdWireWire="0mil")
# A net class clearance below the same-signal values.
CASES["class"] = ("class", rules(same="6mil"))
# Both warnings: a zero, and mdSmdPad above mdPadPad.
CASES["both2"] = rules(same="0mil", mdWireWire="0mil", mdPadPad="5mil", mdSmdPad="6mil")
# When it asks: Apply, and the answers to Check's question.
WHEN = {"when-apply": "Apply", "when-no": "No", "when-yes": "Yes"}
for k in WHEN:
    CASES[k] = CASES["fab"]
# Are the values kept? A value changed in the dialog (Sizes, the first
# field, to 12 mil), then the button, the answer, Cancel, and WRITE.
FLOW = {"keep-apply-no": ("Apply", "No"), "keep-apply-yes": ("Apply", "Yes"), "keep-check-no": ("Check", "No"),
        "keep-select": ("Select", ""), "keep-star-ok": ("OK", "")}
for k in FLOW:
    CASES[k] = CASES["fab"]


def board(dst, r, cls=False):
    t = open(SRC, encoding="utf-8").read()
    for n, v in r.items():
        t, k = re.subn(r'(<param name="%s" value=")[^"]*(")' % n, r"\g<1>%s\g<2>" % v, t)
        assert k == 1, n
    if cls:
        t, k = re.subn(r'<class number="0"([^>]*?) clearance="[^"]*"', r'<class number="0"\1 clearance="0.1mm"', t)
        if k == 0:
            t, k = re.subn(r'<class number="0"', '<class number="0" clearance="0.1mm"', t, count=1)
        assert k == 1, "class"
    open(dst, "w", encoding="utf-8").write(t)


def typed(*cmds):
    out = []
    for c in cmds:
        out += [CMDLINE, "type " + c, "key enter", "sleep 1000"]
    return out


def capture(case):
    r = CASES[case]
    cls = False
    if isinstance(r, tuple):
        cls, r = True, r[1]
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, "fanout.brd")
    board(f, r, cls)
    if case in FLOW:
        return flow(case, d, f)
    steps = ["wait Board", "activate", "mark"] + typed("DRC")[:-1] + ["sleep 1500", "waitnew", "sleep 500",
                                                                     "dump dialog.txt", "mark"]
    action = WHEN.get(case, "Check")
    if action in ("Apply", "OK"):
        steps += ["click Button:" + action, "sleep 1500", "trynew", "dump question.txt", "snap question.png"]
    else:
        steps += ["click Button:Check", "sleep 1500", "trynew", "dump question.txt", "snap question.png"]
        if action in ("Yes", "No"):
            steps += ["click Button:" + action, "sleep 4000", "windows", "winfo after.txt"]
    steps += ["windows"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write(NL.join(steps) + NL)
    p = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "120s", "--", f], capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(p.stdout + p.stderr)
    q = os.path.join(d, "question.txt")
    got = open(q, encoding="utf-8", errors="replace").read() if os.path.exists(q) else ""
    warn = [w for w in ("different signals are zero", "same signals are larger") if w in got]
    print("%-28s rc=%d %s" % (case, p.returncode, ", ".join(warn) or ("no question" if not got else "other window")),
          flush=True)


def flow(case, d, f):
    button, answer = FLOW[case]
    cmd = "DRC *" if case == "keep-star-ok" else "DRC"
    steps = ["wait Board", "activate", "mark"] + typed(cmd)[:-1] + ["sleep 1500", "waitnew", "sleep 500",
             "dump dialog.txt", "click TabItem:Sizes", "set Edit:#1 = 12mil", "mark", "click Button:" + button,
             "sleep 1500", "trynew", "dump question.txt", "snap question.png"]
    if answer:
        steps += ["click Button:" + answer, "sleep 3000"]
    steps += ["windows"]
    if button == "Apply" or answer == "No":
        steps += ["wait DRC", "activate", "click Button:Cancel", "sleep 1000"]
    steps += ["wait Board", "activate", "key esc", "key esc"] + typed("WRITE '%s';" % os.path.join(d, "after.brd").replace(os.sep, "/")) + ["sleep 1500", "windows"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write(NL.join(steps) + NL)
    p = subprocess.run([EXE, "ui", "-steps", sf, "-out", d, "-timeout", "120s", "--", f], capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(p.stdout + p.stderr)
    q = os.path.join(d, "question.txt")
    got = open(q, encoding="utf-8", errors="replace").read() if os.path.exists(q) else ""
    a = os.path.join(d, "after.brd")
    kept = ""
    if os.path.exists(a):
        m = re.search(r'<param name="msWidth" value="([^"]*)"', open(a, encoding="utf-8").read())
        kept = "msWidth=" + (m.group(1) if m else "?")
    print("%-28s rc=%d %s %s" % (case, p.returncode, "asked" if "plausibility" in got else "not asked", kept), flush=True)


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        capture(c)
