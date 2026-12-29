"""Does an autorouter's result depend on things that should not matter?

Makes copies of a board that differ only in how the file is written, routes
each in Eagle (tools/eaglepass.py, hidden, private settings) and in Beagle
(bin/arfirst.exe -o, or -beagle EXE), and compares the copper (wires and vias by geometry,
whatever their signal's name):

  base, base2   the board as it is, twice (run-to-run repeatability)
  sigrev        the <signal> elements in reverse order
  sigpref       every signal renamed with a prefix (same name order)
  signame       signals renamed so that their name order is reversed
  elemrev       the <element> elements in reverse order

  arperturb.py run BOARD.b#1 GRID DIRS OUTDIR [-workers N] [-k K] [-beagle EXE]
  arperturb.py compare OUTDIR

GRID and DIRS are an Effort Low variant's (12.5mil "|-"); K is its number
for Beagle. Results: OUTDIR/<copy>/eagle/*.brd, OUTDIR/<copy>/beagle.brd
(delete them to route again).
"""
import argparse
import glob
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import eaglefiles  # noqa: E402

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PY = sys.executable

SIG = re.compile(r'<signal\b[^>]*?(?:/>|>.*?</signal>)', re.S)
ELEM = re.compile(r'<element\b[^>]*?(?:/>|>.*?</element>)', re.S)


def permute(text, block, item, order):
    """Reorders the item chunks inside the first <block>...</block>."""
    a = text.index("<%s>" % block)
    b = text.index("</%s>" % block, a)
    inner = text[a:b]
    chunks = list(item.finditer(inner))
    new = order([m.group(0) for m in chunks])
    out, last = [], 0
    for m, c in zip(chunks, new):
        out.append(inner[last:m.start()])
        out.append(c)
        last = m.end()
    out.append(inner[last:])
    return text[:a] + "".join(out) + text[b:]


def rename(text, mapping):
    a = text.index("<signals>")
    b = text.index("</signals>", a)
    inner = re.sub(r'(<signal\b[^>]*?\bname=")([^"]*)(")',
                   lambda m: m.group(1) + mapping[m.group(2)] + m.group(3), text[a:b])
    return text[:a] + inner + text[b:]


def copies(text):
    names = re.findall(r'<signal\b[^>]*?\bname="([^"]*)"', text)
    srt = sorted(names)
    rev = {n: "S%04d" % (len(srt) - i) for i, n in enumerate(srt)}
    return {
        "base": text,
        "base2": text,
        "sigrev": permute(text, "signals", SIG, lambda c: c[::-1]),
        "sigpref": rename(text, {n: "Q_" + n for n in names}),
        "signame": rename(text, rev),
        "elemrev": permute(text, "elements", ELEM, lambda c: c[::-1]),
    }


def copper(path):
    """Wires (layers 1-16) and vias inside <signals>, by geometry."""
    t = open(path, encoding="utf-8", errors="replace").read()
    a, b = t.find("<signals>"), t.find("</signals>")
    t = t[a:b]
    wires, vias = set(), set()
    for m in re.finditer(r'<wire ([^>]*)/?>', t):
        at = dict(re.findall(r'(\w+)="([^"]*)"', m.group(1)))
        if not 1 <= int(at.get("layer", 0)) <= 16:
            continue
        p = (round(float(at["x1"]), 4), round(float(at["y1"]), 4))
        q = (round(float(at["x2"]), 4), round(float(at["y2"]), 4))
        wires.add((at["layer"], min(p, q), max(p, q)))
    for m in re.finditer(r'<via ([^>]*)/?>', t):
        at = dict(re.findall(r'(\w+)="([^"]*)"', m.group(1)))
        vias.add((round(float(at["x"]), 4), round(float(at["y"]), 4)))
    return wires, vias


def run(a):
    text = open(a.board, encoding="utf-8").read()
    name = os.path.basename(a.board).split(".")[0]
    jobs = []
    for i, (tag, t) in enumerate(copies(text).items()):
        d = os.path.join(a.out, tag)
        os.makedirs(d, exist_ok=True)
        b = os.path.join(d, name + ".b#1")
        open(b, "w", encoding="utf-8", newline="").write(t)
        jobs.append((i, tag, d, b))

    def eagle(job):
        i, tag, d, b = job
        if glob.glob(os.path.join(d, "eagle", "*.pro")):
            return
        rc = eaglefiles.rc(i % a.workers)
        args = [PY, os.path.join(REPO, "tools", "eaglepass.py"), b, os.path.join(d, "eagle"), "-grid", a.grid,
                "-dirs=", "-keep", "-rc", rc, "-timeout", "900"]
        if a.dirs:
            args.append("-vdirs=" + a.dirs)
        subprocess.run(args, capture_output=True, text=True)

    def beagle(job):
        i, tag, d, b = job
        out = os.path.join(d, "beagle.brd")
        if os.path.exists(out):
            return
        r = subprocess.run([os.path.abspath(a.beagle), "-order", str(a.k), "-o", out, b],
                           capture_output=True, text=True)
        open(os.path.join(d, "beagle.json"), "w").write(r.stdout)

    with ThreadPoolExecutor(a.workers) as ex:
        list(ex.map(eagle, jobs))
        list(ex.map(beagle, jobs))


def pro(d):
    p = glob.glob(os.path.join(d, "eagle", "*.pro"))
    if not p:
        return "no result"
    t = open(p[0], encoding="utf-8", errors="replace").read()
    rip = re.search(r"Number of Ripups\s*:(.*)", t)
    via = re.search(r"\nVias\s*:(.*)", t)
    fin = re.search(r"Final\s*:\s*(\S+)", t)
    return "%s, ripups%s, vias%s" % (fin.group(1) if fin else "?", " ".join(rip.group(1).split()[:3]) if rip else "",
                                     via.group(1).split()[-1] if via else "")


def compare(a):
    tags = ["base", "base2", "sigrev", "sigpref", "signame", "elemrev"]
    for who in ("eagle", "beagle"):
        ref = None
        for tag in tags:
            d = os.path.join(a.out, tag)
            f = glob.glob(os.path.join(d, "eagle", "*.brd")) if who == "eagle" else glob.glob(os.path.join(d, "beagle.brd"))
            if not f:
                print("%-6s %-8s no result" % (who, tag))
                continue
            w, v = copper(f[0])
            if ref is None:
                ref = (w, v)
            dw = len(w ^ ref[0])
            dv = len(v ^ ref[1])
            same = "SAME" if dw == 0 and dv == 0 else "differs: %d wires, %d vias not in both" % (dw, dv)
            extra = pro(d) if who == "eagle" else open(os.path.join(d, "beagle.json")).read().strip()[-60:]
            print("%-6s %-8s %5d wires %4d vias  %s  (%s)" % (who, tag, len(w), len(v), same, extra))


def main():
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("run")
    r.add_argument("board")
    r.add_argument("grid")
    r.add_argument("dirs")
    r.add_argument("out")
    r.add_argument("-workers", type=int, default=6)
    r.add_argument("-k", type=int, default=3)
    r.add_argument("-beagle", default=os.path.join(REPO, "bin", "arfirst.exe"))
    c = sub.add_parser("compare")
    c.add_argument("out")
    a = ap.parse_args()
    {"run": run, "compare": compare}[a.cmd](a)


if __name__ == "__main__":
    main()
