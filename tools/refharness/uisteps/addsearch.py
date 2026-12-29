"""The ADD browser's Search in Eagle 9.6.1 (refharness ui): for each query,
ADD in the pair's schematic, the query typed into Search and Enter, then
the tree's rows (libraries and the devices under them). Output under
eagle-ui/addsearch/<n>/ (query.txt, dialog.txt, dialog.png).

    python tools/refharness/uisteps/addsearch.py [query ...]
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402
from eaglesettings import pristine  # noqa: E402

OUT = os.path.join(objects.UI, "addsearch")
SCH = objects.ref("{base}.sch")
QUERIES = ["74* nand", "LM358", "R-EU", "*0805*", "CA", "pinhead"]
HEIGHT = 8000  # pixels: some 480 rows


def rows(d):
    """The tree's rows in order, merged from the pages: (depth, name),
    depth 0 a library, 1 a device."""
    out = []
    files = ["dialog.txt"] + sorted(f for f in os.listdir(d) if f.startswith("page"))
    for f in files:
        page = []
        for line in open(os.path.join(d, f), encoding="utf-8", errors="replace"):
            m = re.match(r'TreeItem "(.*)" at (\d+),(-?\d+) (\d+)x(\d+)', line)
            if m and int(m.group(2)) < 120 and m.group(1):
                page.append((int(m.group(3)), 0 if int(m.group(2)) < 50 else 1, m.group(1)))
        page = [(dep, n) for _, dep, n in sorted(page)]
        # Join where the page overlaps the rows so far.
        best = 0
        for k in range(min(len(out), len(page)), 0, -1):
            if out[-k:] == page[:k]:
                best = k
                break
        out += page[best:]
    return out


def run(i, q):
    d = os.path.join(OUT, str(i))
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    open(os.path.join(d, "query.txt"), "w").write(q + "\n")
    f = os.path.join(d, os.path.basename(SCH))
    shutil.copy(SCH, f)
    steps = ["wait Schematic", "activate", "sleep 1000", objects.CMDLINE, "mark", "type ADD", "key enter",
             "waitnew", "sleep 3000", "click Edit:#1", "sleep 300", "type " + q, "key enter", "sleep 4000",
             "dump dialog.txt", "snap dialog.png"]

    # A private eaglerc with the ADD dialog as tall as the results (the
    # tree cannot be scrolled with posted input).
    sd = os.path.join(OUT, "settings")
    os.makedirs(sd, exist_ok=True)
    rc = open(pristine(), encoding="utf-8").read()
    rc = re.sub(r'Dialog\.Add\.Sch\.Size = "[^"]*"', 'Dialog.Add.Sch.Size = "1707 %d"' % HEIGHT, rc)
    open(os.path.join(sd, "eaglerc"), "w", encoding="utf-8").write(rc)
    env = dict(os.environ, BEAGLE_EAGLE_SETTINGS_DIR=sd)
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "600s", "--", f],
                       capture_output=True, text=True, env=env)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(i, repr(q), "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for i, q in enumerate(sys.argv[1:] or QUERIES):
        run(i, q)
