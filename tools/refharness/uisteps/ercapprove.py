"""ERC approvals in Eagle 9.6.1 (refharness ui): on the pair's
schematic, ERC, a warning and an error (or a second warning) approved in
the "ERC Errors" window, WRITE to after.sch (where the approvals are
stored); then a second Eagle loads after.sch and runs ERC again (how
approved ones show). Output under eagle-ui/ercapprove/.

    python tools/refharness/uisteps/ercapprove.py
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

REPO = objects.REPO
OUT = os.path.join(objects.UI, "ercapprove")
EXE = objects.EXE
SRC = objects.ref("{base}.sch")
NAME = os.path.basename(SRC)
# The two messages approved (two warnings on the synthetic pair, which has
# no errors) and the group the second run opens.
FIRST, SECOND, GROUP = objects.pick("ercapprove", ("POWER pin U1 IN connected to VIN",
                                                   "POWER pin U2 VSS connected to GND", "Warnings (4)"))
CMDLINE = objects.CMDLINE
NL = chr(10)


def typed(*cmds):
    out = []
    for c in cmds:
        out += [CMDLINE, "type " + c, "key enter", "sleep 1500"]
    return out


ERC = ["mark"] + typed("ERC") + ["sleep 3000", "wait ERC Errors", "activate"]

RUNS = [
    (NAME, ["wait Schematic", "activate"] + ERC + [
        "dump e0.txt", "snap e0.png",
        "click TreeItem:" + FIRST, "sleep 800", "dump e1.txt",
        "click Button:Approve", "sleep 1000", "dump e2.txt", "snap e2.png",
        "click TreeItem:" + SECOND, "sleep 800",
        "click Button:Approve", "sleep 1000", "dump e3.txt", "snap e3.png",
        "close", "sleep 800", "wait Schematic", "activate"] + typed("WRITE after.sch;") + ["sleep 1500"]),
    ("after.sch", ["wait Schematic", "activate"] + ERC + ["dump a0.txt", "snap a0.png",
                   "click TreeItem:" + GROUP, "key end", "sleep 800", "dump a1.txt", "snap a1.png",
                   "key up", "sleep 500", "dump a2.txt", "snap a2.png",
                   "key down", "key right", "sleep 500", "key down", "sleep 500", "dump a3.txt", "snap a3.png",
                   "click Button:Disapprove", "sleep 800", "key end", "sleep 500", "dump a4.txt", "snap a4.png",
                   "key home", "key down", "sleep 500", "dump a5.txt", "snap a5.png"]),
]


def main():
    os.makedirs(OUT, exist_ok=True)
    for n in os.listdir(OUT):
        p = os.path.join(OUT, n)
        if os.path.isfile(p):
            os.remove(p)
    shutil.copy(SRC, os.path.join(OUT, NAME))
    for i, (f, steps) in enumerate(RUNS):
        sf = os.path.join(OUT, "steps%d.txt" % i)
        open(sf, "w").write(NL.join(steps) + NL)
        r = subprocess.run([EXE, "ui", "-steps", sf, "-out", OUT, "-timeout", "300s", "--", os.path.join(OUT, f)],
                           capture_output=True, text=True)
        open(os.path.join(OUT, "run%d.log" % i), "w").write(r.stdout + r.stderr)
        print("run", i, "rc", r.returncode, flush=True)


if __name__ == "__main__":
    main()
