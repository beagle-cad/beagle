"""Eagle's BGA router on generated ball grids.

Beagle's AUTO BGA matches Eagle on 4x4 grids (tools/parity brd-auto-bga*)
but not on the 180-ball example, where Eagle's search picks other channels.
This makes boards from testdata/parity/base/fanout.brd with an NxN grid
(pitch 1 mm, 0.5 mm balls) whose balls all, or some, connect to a pad grid
far to the left, runs AUTO BGA on each in Eagle through tools/parity
(one Eagle at a time), and writes a map of each result to
out/bgastudy/bga-study.md for working out Eagle's rule.

    python tools/bgastudy.py run      # make the boards, run Eagle (cached)
    python tools/bgastudy.py report   # the maps

The scripts Beagle matches are parity cases (testdata/parity/cases); the
others live in testdata/parity/research (TestParity does not run them),
each copied into the cases for its run and taken out again.
"""
import os
import re
import shutil
import subprocess
import sys

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
BASE = os.path.join(REPO, "testdata", "parity", "base")
CASES = os.path.join(REPO, "testdata", "parity", "cases")
RESEARCH = os.path.join(REPO, "testdata", "parity", "research")
EAGLE = os.path.join(REPO, "testdata", "parity", "eagle")
OUT = os.path.join(REPO, "out", "bgastudy")

ROWS = "ABCDEFGHJKLMNPRTUVWY"

# name: (grid size, which balls connect, element rotation, layer setup)
STUDY = {
    "bgastudy-5": (5, "all", "R0", "(1*16)"),
    "bgastudy-6": (6, "all", "R0", "(1*16)"),
    "bgastudy-8": (8, "all", "R0", "(1*16)"),
    "bgastudy-10": (10, "all", "R0", "(1*16)"),
    "bgastudy-12": (12, "all", "R0", "(1*16)"),
    "bgastudy-8-r90": (8, "all", "R90", "(1*16)"),
    "bgastudy-8-r180": (8, "all", "R180", "(1*16)"),
    "bgastudy-8-checker": (8, "checker", "R0", "(1*16)"),
    "bgastudy-8-ring2": (8, "ring2", "R0", "(1*16)"),
    "bgastudy-8-4layer": (8, "all", "R0", "(1*2*15*16)"),
    "bgastudy-10-4layer": (10, "all", "R0", "(1*2*15*16)"),
    "bgastudy-6-one": (6, "one", "R0", "(1*16)"),
}


def connected(kind, n, i, j):
    ring = min(i, j, n - 1 - i, n - 1 - j)
    return {"all": True, "checker": (i + j) % 2 == 0, "ring2": ring == 1,
            "one": (i, j) == (n // 2, n // 2 - 1)}[kind]


def make_board(name, n, kind, rot, layers):
    src = open(os.path.join(BASE, "fanout.brd"), encoding="utf-8").read()
    pkg = ['<package name="BGA%dX%d">' % (n, n)]
    con = ['<package name="PADS%d">' % n]
    off = (n - 1) / 2
    for j in range(n):
        for i in range(n):
            ball = "%s%d" % (ROWS[n - 1 - j], i + 1)
            pkg.append('<smd name="%s" x="%g" y="%g" dx="0.5" dy="0.5" layer="1" roundness="100"/>'
                       % (ball, i - off, j - off))
            con.append('<smd name="P%s" x="%g" y="%g" dx="1.2" dy="1.2" layer="1"/>'
                       % (ball, (i - off) * 2.54, (j - off) * 2.54))
    pkg.append("</package>")
    con.append("</package>")
    src = src.replace("</packages>", "\n".join(pkg + con) + "\n</packages>", 1)
    src = re.sub(r'(<param name="layerSetup" value=")[^"]*', r"\g<1>" + layers, src)
    els = ('<element name="U9" library="beagle-test" package="BGA%dX%d" value="" x="80" y="50" smashed="yes"%s/>\n'
           '<element name="J9" library="beagle-test" package="PADS%d" value="" x="-30" y="50" smashed="yes"/>\n'
           % (n, n, "" if rot == "R0" else ' rot="%s"' % rot, n))
    src = src.replace("</elements>", els + "</elements>", 1)
    sigs = []
    for j in range(n):
        for i in range(n):
            ball = "%s%d" % (ROWS[n - 1 - j], i + 1)
            if connected(kind, n, i, j):
                sigs.append('<signal name="B%s">\n<contactref element="U9" pad="%s"/>\n'
                            '<contactref element="J9" pad="P%s"/>\n</signal>' % (ball, ball, ball))
    src = src.replace("</signals>", "\n".join(sigs) + "\n</signals>", 1)
    open(os.path.join(BASE, name + ".brd"), "w", encoding="utf-8", newline="\n").write(src)


def run():
    os.makedirs(OUT, exist_ok=True)
    for name, (n, kind, rot, layers) in STUDY.items():
        make_board(name, n, kind, rot, layers)
        case = "brd-" + name
        if os.path.exists(os.path.join(CASES, case + ".scr")):
            continue  # a parity case: Beagle matches
        scr = os.path.join(RESEARCH, case + ".scr")
        open(scr, "w", encoding="utf-8", newline="\n").write(
            "# base: %s.brd\nATTRIBUTE U9 BGA '';\nAUTO BGA;\n" % name)
        dst = os.path.join(CASES, case + ".scr")
        shutil.copy(scr, dst)
        try:
            r = subprocess.run(["go", "run", "./tools/parity", "-run", "^%s$" % case], cwd=REPO,
                               capture_output=True, text=True, timeout=3600)
            print(case, (r.stdout + r.stderr).strip().splitlines()[-2:], flush=True)
        except subprocess.TimeoutExpired:
            print(case, "timed out", flush=True)
        finally:
            os.remove(dst)


def grid_map(path, el="U9"):
    """The escapes of an element's balls: each ball's first move (the
    diagonal), its way out and its layer, on a map."""
    s = open(path, encoding="utf-8").read()
    at = dict(re.findall(r'(\w+)="([^"]*)"', re.search(r'<element name="%s"([^>]*)>' % el, s).group(1)))
    ex, ey = float(at["x"]), float(at["y"])
    sig_of = {}
    tracks = {}
    for name, body in re.findall(r'<signal name="([^"]+)"[^>]*>(.*?)</signal>', s, re.S):
        for e, p in re.findall(r'<contactref element="([^"]+)" pad="([^"]+)"', body):
            if e == el:
                sig_of[p] = name
        ws = [tuple(map(float, w[:4])) + (int(w[4]),) for w in re.findall(
            r'<wire x1="([-\d.]+)" y1="([-\d.]+)" x2="([-\d.]+)" y2="([-\d.]+)" width="[\d.]+" layer="(\d+)"', body)
            if w[4] != "19"]
        vs = [tuple(map(float, v)) for v in re.findall(r'<via x="([-\d.]+)" y="([-\d.]+)"', body)]
        tracks[name] = (ws, vs)
    pk = re.search(r'<package name="%s">(.*?)</package>' % re.escape(at["package"]), s, re.S).group(1)
    balls = {}
    for b, x, y in re.findall(r'<smd name="([^"]+)" x="([-\d.]+)" y="([-\d.]+)"', pk):
        x, y = float(x), float(y)
        r = at.get("rot", "R0")
        x, y = {"R0": (x, y), "R90": (-y, x), "R180": (-x, -y), "R270": (y, -x)}[r]
        balls[(round(ex + x, 3), round(ey + y, 3))] = b
    xs = sorted({p[0] for p in balls})
    ys = sorted({p[1] for p in balls}, reverse=True)
    arrows = {(-1, -1): "↙", (1, 1): "↗", (-1, 1): "↖", (1, -1): "↘"}
    lines = []
    for y in ys:
        row = []
        for x in xs:
            b = balls[(x, y)]
            sig = sig_of.get(b)
            if not sig:
                row.append(" .  ")
                continue
            ws, vs = tracks.get(sig, ([], []))
            cell = " o  "
            for w in ws:
                for (ax, ay, bx, by) in ((w[0], w[1], w[2], w[3]), (w[2], w[3], w[0], w[1])):
                    if abs(ax - x) < 1e-3 and abs(ay - y) < 1e-3:
                        d = (int(round((bx - ax) / abs(bx - ax))) if bx != ax else 0,
                             int(round((by - ay) / abs(by - ay))) if by != ay else 0)
                        out = ""
                        for w2 in ws:
                            if w2 is w:
                                continue
                            for (cx, cy, dx, dy) in ((w2[0], w2[1], w2[2], w2[3]), (w2[2], w2[3], w2[0], w2[1])):
                                if abs(cx - bx) < 1e-3 and abs(cy - by) < 1e-3:
                                    out = {(1, 0): ">", (-1, 0): "<", (0, 1): "^", (0, -1): "v"}.get(
                                        ((dx > cx) - (dx < cx), (dy > cy) - (dy < cy)), "?") + str(w2[4] % 16 or 16)[:2]
                        via = "V" if any(abs(v[0] - bx) < 1e-3 and abs(v[1] - by) < 1e-3 for v in vs) else ""
                        cell = (arrows.get(d, "-") + via + out).ljust(4)
            row.append(cell)
        lines.append("".join(row))
    return lines


def report():
    out = ["# Eagle's BGA router on generated grids (tools/bgastudy.py)", "",
           "Each ball: its diagonal (↙↗↖↘), V for a via at the channel point, then the way out (<>^v) "
           "and its layer; o: not routed; .: not connected.", ""]
    for name, (n, kind, rot, layers) in STUDY.items():
        f = os.path.join(EAGLE, "brd-" + name, name + ".brd")
        out.append("## %s (%dx%d, %s balls, %s, layers %s)" % (name, n, n, kind, rot, layers))
        out.append("")
        if not os.path.exists(f):
            out += ["(no Eagle result)", ""]
            continue
        out += ["```"] + grid_map(f) + ["```", ""]
        bf = os.path.join(REPO, "out", "parity", "brd-" + name, "beagle-" + name + ".brd")
        if os.path.exists(bf):
            out += ["Beagle:", "", "```"] + grid_map(bf) + ["```", ""]
    open(os.path.join(OUT, "bga-study.md"), "w", encoding="utf-8").write("\n".join(out) + "\n")
    print(os.path.join(OUT, "bga-study.md"))


if __name__ == "__main__":
    {"run": run, "report": report}[sys.argv[1] if len(sys.argv) > 1 else "run"]()
