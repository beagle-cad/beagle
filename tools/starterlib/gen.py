"""Generates the part libraries Beagle ships with.

    python tools/starterlib/gen.py [-o internal/starter/files/libraries]

Every symbol and land pattern is drawn here, from public package outlines
(JEDEC, IPC nominal land patterns, 2.54 mm headers) and the pinouts that the
makers of the standard parts share. Nothing comes from another library.
The output is the same on every run. libxml.py has the drawing primitives,
lands.py the packages several libraries use, each other module one library.
"""
import argparse
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import connectors  # noqa: E402
import frames  # noqa: E402
import ics  # noqa: E402
import passives  # noqa: E402
import semis  # noqa: E402
import supply  # noqa: E402
from libxml import REPO  # noqa: E402


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("-o", default=os.path.join(REPO, "internal", "starter", "files", "libraries"))
    a = ap.parse_args()
    os.makedirs(a.o, exist_ok=True)
    for m in (passives, semis, ics, connectors, supply, frames):
        lib = m.library()
        with open(os.path.join(a.o, lib.name + ".lbr"), "w", encoding="utf-8", newline="\n") as fp:
            fp.write(lib.xml())
        print("%s: %d device sets, %d devices, %d packages, %d symbols" % (
            lib.name, len(lib.sets), sum(len(s.devices) for s in lib.sets), len(lib.packages()), len(lib.symbols())))


if __name__ == "__main__":
    main()
