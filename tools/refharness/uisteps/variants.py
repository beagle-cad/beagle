"""Eagle's autorouter variants, one by one (refharness ui): for a board,
Effort Low/Medium/High with TopRouter off, every variant's final line
("3 completed Optimize4: 100.0%  Vias: 120") and, for each variant, the
board Eagle writes after End Job with that variant selected (plus its .pro
statistics). Output: testdata/golden/autoroute-variants/<name>/<effort>/
of the validation folder (out/ref/ without one).

    python tools/refharness/uisteps/variants.py name board.brd [low|medium|high] [seconds] [variants]

seconds is how long the variants may take to route at most (default
120: the harness polls until none is waiting or running); variants
limits the runs to some ("1,3"; default: all).
"""
import os
import re
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import eaglesettings  # noqa: E402
import objects  # noqa: E402
import testfix  # noqa: E402


def outdir(board):
    """Where a board's variants go: a board of the repository's under
    autodesk/, any other under owner/."""
    if not testfix.PRIVATE:
        return os.path.join(objects.REPO, "out", "ref", "autoroute-variants")
    public = os.path.abspath(board).startswith(os.path.join(objects.REPO, "testdata") + os.sep)
    return os.path.join(testfix.PRIVATE, "autodesk" if public else "owner", "testdata", "golden", "autoroute-variants")


# The Effort list opens on Medium: Low is one up, High one down.
EFFORT_KEYS = {"low": ["key up"], "medium": [], "high": ["key down"]}


def steps(effort, wait, pick):
    s = ["wait  - ", "activate", "click Edit:", "type SET CONFIRM YES; RIPUP; SET CONFIRM OFF;", "key enter",
         "sleep 2000", "click Edit:", "type AUTO", "key enter", "wait Autorouter Main Setup", "activate",
         "toggle CheckBox:Variant with TopRouter", "click ComboBox: Down", "sleep 800"]
    s += EFFORT_KEYS[effort] + ["key enter", "sleep 500", "click Button:Continue...", "wait Routing Variants",
                                "activate", "click Button:Start", "sleep 3000", "waitdone %d" % wait, "dump variants.txt",
                                "snap variants.png"]
    if pick:
        s += ["click ListItem:%d completed" % pick, "sleep 1000", "click Button:End Job", "sleep 3000",
              "wait  - ", "activate", "click Edit:", "type WRITE;", "key enter", "sleep 3000"]
    return "\n".join(s) + "\n"


def normalize(path):
    """The dialog starts from the board's own settings: make them Medium,
    TopRouter on and Auto grid on, so the same keys give the effort asked
    for with TopRouter off."""
    text = open(path, encoding="utf-8").read()
    for k, v in (("Efforts", "1"), ("TopRouterVariant", "1"), ("AutoGrid", "1")):
        text, n = re.subn(r'(<param name="%s" value=")[^"]*(")' % k, r"\g<1>%s\g<2>" % v, text, count=1)
        if n == 0:
            text = text.replace('<pass name="Default">', '<pass name="Default">\n<param name="%s" value="%s"/>' % (k, v), 1)
    open(path, "w", encoding="utf-8").write(text)


def run(name, board, effort, wait, pick):
    d = os.path.join(outdir(board), name, effort, "v%d" % pick if pick else "all")
    if os.path.isdir(d):
        shutil.rmtree(d)
    os.makedirs(d)
    f = os.path.join(d, name + ".brd")
    shutil.copy(board, f)
    normalize(f)
    sf = os.path.join(d, "steps.txt")
    with open(sf, "w") as fh:
        fh.write(steps(effort, wait, pick))
    eaglesettings.reset()
    r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", d,
                        "-timeout", "%ds" % (wait + 180), "--", f], capture_output=True, text=True)
    for j in os.listdir(d):
        if j.endswith(".job"):
            os.remove(os.path.join(d, j))
    rows = []
    try:
        for line in open(os.path.join(d, "variants.txt"), encoding="utf-8"):
            m = re.match(r'ListItem "(\d+ \w+.*?)"', line)
            if m:
                rows.append(m.group(1))
    except OSError:
        pass
    err = [l for l in (r.stdout + r.stderr).splitlines() if "error" in l]
    return rows, err


def main(argv):
    name, board = argv[0], os.path.abspath(argv[1])
    effort = argv[2] if len(argv) > 2 else "low"
    wait = int(argv[3]) if len(argv) > 3 else 120
    picks = [int(x) for x in argv[4].split(",")] if len(argv) > 4 else None
    rows, err = run(name, board, effort, wait, 0)
    print("variants:", *rows, *err, sep="\n  ")
    for k in picks or range(1, len(rows) + 1):
        _, err = run(name, board, effort, wait, k)
        print("v%d" % k, "written" if not err else err)


if __name__ == "__main__":
    main(sys.argv[1:])
