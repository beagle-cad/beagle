"""Eagle 9.6.1's Design Manager Filter composer (refharness ui, hidden
desktop): its rows' outdent and indent buttons, + and -, the expression
each gives, and expressions typed by hand (nested, negated) read back
into the rows. Output under eagle-ui/dmfilter/<case>/.

    python tools/refharness/uisteps/dmfilter.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
import prompts  # noqa: E402

OUT = os.path.join(objects.UI, "dmfilter")
CMDLINE = objects.CMDLINE
BRD = prompts.WINDOWS["brd"][0]


def typed(*cmds):
    s = []
    for c in cmds:
        s += ["activate", CMDLINE, "type " + c, "key enter", "sleep 1200"]
    return s


def look(p):
    return ["sleep 900", "dump %s.txt" % p, "snap %s.png" % p]


def start():
    return typed("SET DESIGN_MANAGER ON;") + ["click CheckBox:Filter", "sleep 1000"] + look("f0")


def expr(text, p):
    """The expression typed over the Expression field, then Apply."""
    return ["mouse click Edit:rightof:Expression: 0.5 0.5", "sleep 400", "set Edit:rightof:Expression: = " + text, "sleep 500"] + look(p + "-typed") + \
        ["click Button:Apply", "sleep 1500"] + look(p)


# Buttons with no name, in the dump's order: the filter's help, the search
# field's two, then each composer row's outdent, indent, + and -.
def btn(row, which):
    return "Button:#%d" % (4 + 4 * (row - 1) + {"out": 0, "in": 1, "add": 2, "del": 3}[which])


def click(row, which, p):
    return ["click " + btn(row, which), "sleep 1000"] + look(p)


CASES = {
    "probe": start() + click(1, "add", "p1"),
    # Rows added, indented and outdented: the expression after each.
    "compose": start() + click(1, "add", "c1") + click(2, "in", "c2") + click(2, "add", "c3") +
    click(3, "in", "c4") + click(3, "add", "c5") + click(4, "out", "c6") + click(3, "out", "c7") +
    click(2, "out", "c8") + click(1, "in", "c9") + click(1, "out", "c10") + click(4, "del", "c11") +
    click(2, "in", "c12") + click(2, "del", "c13"),
    # Expressions typed (each in a session of its own: after an invalid
    # one Eagle's field takes no new value): nested, negated, AND and OR
    # mixed, extra parentheses; what the rows show after Apply.
    "t1": start() + expr('(ObjectType = Device) AND ((Name = R*) OR (Name = C*))', "t1"),
    "t2": start() + expr('(!IsLocked)', "t2"),
    "t3": start() + expr('((ObjectType = Device) OR (Name = R*)) AND (Value = 10k)', "t3"),
    "t4": start() + expr('(ObjectType = Device) AND (!(Name = R*))', "t4"),
    "t5": start() + expr('(ObjectType = Device) OR (Name = R*) AND (Value = 1k)', "t5"),
    "t6": start() + expr('((Name = R*))', "t6"),
    "t7": start() + expr('(IsMirrored) AND (((Name = R*) OR (Name = C*)) AND (Value = 1k))', "t7"),
    "t8": start() + expr('(ObjectType = Device) AND (Name = ', "t8"),
    "t9": start() + expr('(!(ObjectType = Device))', "t9"),
    "t10": start() + expr('(Name != R*)', "t10"),
    "t11": start() + expr('(IsLocked)', "t11"),
    "t12": start() + expr('(!IsMirrored)', "t12"),
    "t13": start() + expr('(! IsLocked)', "t13"),
    "t14": start() + expr('(ObjectType = Device) AND (!IsMirrored)', "t14"),
    "t15": start() + expr('(ObjectType = Device) OR (Name = R*) OR (Value = 1k)', "t15"),
    "t16": start() + expr('(ObjectType = Device) AND (Name = R*) OR (Value = 1k) AND (Name = C*)', "t16"),
    "t17": start() + expr('(OnLayer Top)', "t17"),
    "t18": start() + expr('(!OnLayer Top)', "t18"),
    "t19": start() + expr('(ObjectType = Device) and (Name = R*)', "t19"),
    "t20": start() + expr('ObjectType = Device', "t20"),
    # Eagle's own expressions from the composer (compose c2, c4, c6, c8)
    # typed back, and two with OR.
    "t21": start() + expr('((ObjectType = Device) AND ((Name = R*)))', "t21"),
    "t22": start() + expr('((ObjectType = Device) AND (((Name = R*) AND ((Name = C*)))))', "t22"),
    "t23": start() + expr('((ObjectType = Device) AND (((Name = R*) AND ((Name = C*))) AND (Value = 1k)))', "t23"),
    "t24": start() + expr('(ObjectType = Device) AND ((Name = R*) AND ((Name = C*) AND (Value = 1k)))', "t24"),
    "t25": start() + expr('(ObjectType = Device) OR ((Name = R*) AND (Value = 1k)) OR (Name = C*)', "t25"),
    "t26": start() + expr('((Name = R*) OR (Name = C*)) AND ((Value = 1k) OR (Value = 2k))', "t26"),
    "t27": start() + expr('(Name = R*) AND ((Value = 1k) OR (Value = 2k)) AND ((Name = C*) OR (Value = 3k))', "t27"),
    # The NOT box of keyword and unary rows: the expression it gives.
    "n1": start() + expr('(IsLocked)', "n1a") + ["click CheckBox:NOT", "sleep 1000"] + look("n1b"),
    "n2": start() + expr('(OnLayer Top)', "n2a") + ["click CheckBox:NOT", "sleep 1000"] + look("n2b"),
    "n3": start() + expr('(ObjectType = Device) AND (IsMirrored)', "n3a") + ["click CheckBox:NOT", "sleep 1000"] +
    look("n3b") + ["click Button:Apply", "sleep 1500"] + look("n3c"),
}


def capture(case):
    d = os.path.join(OUT, case)
    if os.path.exists(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, os.path.basename(BRD))
    shutil.copy(BRD, f)
    steps = ["wait Board", "mark", "activate"] + CASES[case]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "300s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    want = sys.argv[1:]
    for c in CASES:
        if not want or c in want:
            capture(c)
