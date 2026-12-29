"""The first dialog of some of Eagle 9.6.1's own ULPs (refharness ui), to
compare Beagle's dlg* dialogs with. Each ULP runs on the pair's board or
schematic; its dialog is pictured and closed unanswered. Output under
eagle-ui/ulpdialogs/<case>/.

    python tools/refharness/uisteps/ulpdialogs.py [case ...]
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "ulpdialogs")
ULPS = os.path.join(objects.REPO, "eagle-9.6.1", "examples", "ulps", "examples")
CMDLINE = objects.CMDLINE

# case: (drawing, window, ULP)
CASES = {
    "drillegend": ("{base}.brd", "Board", "drillegend-stack.ulp"),
    "statistic-brd": ("{base}.brd", "Board", "statistic-brd.ulp"),
    "find": ("{base}.brd", "Board", "find.ulp"),
    "renumber": ("{base}.sch", "Schematic", "renumber-sheet.ulp"),
    "bom": ("{base}.sch", "Schematic", "bom.ulp"),
}


def capture(case):
    drawing, win, ulp = CASES[case]
    d = os.path.join(OUT, case)
    os.makedirs(d, exist_ok=True)
    for n in os.listdir(d):
        os.remove(os.path.join(d, n))
    src = objects.ref(drawing)
    f = os.path.join(d, os.path.basename(src))
    shutil.copy(src, f)
    path = os.path.join(ULPS, ulp).replace(os.sep, "/")
    steps = ["wait " + win, "activate", "mark", CMDLINE, "type RUN '%s';" % path, "key enter", "sleep 5000",
             "windows", "waitnew", "sleep 1500", "dump d1.txt", "snap d1.png", "closenew d1-closed.txt"]
    sf = os.path.join(d, "steps.txt")
    open(sf, "w").write("\n".join(steps) + "\n")
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d, "-timeout", "200s", "--", f],
                       capture_output=True, text=True)
    open(os.path.join(d, "run.log"), "w").write(r.stdout + r.stderr)
    print(case, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    for c in sys.argv[1:] or list(CASES):
        capture(c)
        for l in open(os.path.join(OUT, c, "run.log")):
            if "windows:" in l or "error" in l or "new window" in l:
                print("  ", l.strip()[:200])
