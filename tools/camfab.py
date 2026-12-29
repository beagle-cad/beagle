"""Runs CAM jobs on boards with Eagle 9.6.1 (refharness con, cached) and
with beaglecon, then checks both outputs and compares them
(tools/fabcheck). A board whose inner copper layers carry copper gets the
four layer job, the others the two layer job.

The boards: the synthetic ones as Eagle routed them (synth-*) and with
ground pours (*-pour), with Beagle's own jobs (testdata/camjobs). With a
validation folder (BEAGLE_PRIVATE) also those its camfab.json lists, with
the jobs it names: {"jobs": {"2layer": path, "4layer": path}, "sources":
[[tag, pattern], ...]}, paths and patterns as in this repository, the
boards called <tag>-<name>.

Output: <board>/<job>/ (in, eagle, beagle, fabcheck.json, fabcheck.txt) and
summary.txt in out/camfab, or with a validation folder in its
owner/docs/ref/camfab.

    python tools/camfab.py [-j 6] [-redo-eagle] [name-filter ...]
    python tools/camfab.py -golden name/job ...

-golden copies cases (their board and Eagle's files) to
testdata/golden/camjobs/<name>-<job>/ (the validation folder's for its own
boards) for internal/fabcheck's tests.
"""
import concurrent.futures as cf
import glob
import json
import os
import re
import shutil
import subprocess
import sys

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.append(os.path.join(REPO, "tools", "pybeagle"))
import testfix  # noqa: E402

OUT = (os.path.join(testfix.PRIVATE, "owner", "docs", "ref", "camfab") if testfix.PRIVATE
       else os.path.join(REPO, "out", "camfab"))
# Beagle's own generic jobs, for the synthetic boards.
JOBS = {"beagle-2layer": os.path.join(REPO, "testdata", "camjobs", "beagle-2layer.cam"),
        "beagle-4layer": os.path.join(REPO, "testdata", "camjobs", "beagle-4layer.cam")}
SOURCES = [  # The synthetic boards as Eagle routed them (testdata/synth).
           ("synth", "testdata/golden/autoroute/synth-*/synth-*.brd"),
           # With GND polygons on every layer (tools/synthboards/derive.py).
           ("pour", "testdata/synth/*-pour.brd")]
_cfg = os.path.join(testfix.PRIVATE, "camfab.json")
if testfix.PRIVATE and os.path.exists(_cfg):
    _cfg = json.load(open(_cfg, encoding="utf-8"))
    JOBS.update((k, testfix.data(os.path.join(REPO, p))) for k, p in _cfg["jobs"].items())
    SOURCES = [tuple(s) for s in _cfg["sources"]] + SOURCES


def win(p):
    return os.path.abspath(p).replace("/", "\\")


def boards():
    out = []
    for tag, pat in SOURCES:
        for p in testfix.glob(os.path.join(REPO, pat)):
            s = open(p, encoding="utf-8", errors="replace").read()
            sig = s[s.find("<signals>"):s.find("</signals>")]
            layers = set(int(m) for m in re.findall(r'<(?:wire|polygon)[^>]*layer="(\d+)"', sig))
            if not layers & set(range(1, 17)):
                continue  # nothing routed
            inner = bool(layers & set(range(2, 16)))
            base = os.path.splitext(os.path.basename(p))[0]
            name = tag + "-" + base
            job = "4layer" if inner else "2layer"
            if tag in ("synth", "pour"):
                # The synthetic boards: their own names, Beagle's jobs.
                name, job = base, "beagle-" + job
            out.append((name, p, job))
    return out


def run_one(name, path, jobtag, redo_eagle):
    d = os.path.join(OUT, name, jobtag)
    os.makedirs(os.path.join(d, "in"), exist_ok=True)
    brd = os.path.join(d, "in", os.path.basename(path))
    shutil.copy(path, brd)
    job = os.path.join(d, "in", "job.cam")
    shutil.copy(JOBS[jobtag], job)
    e = os.path.join(d, "eagle")
    failed = os.path.join(d, "eagle.failed")
    eagle_error = None
    if os.path.exists(failed) and not redo_eagle:
        eagle_error = open(failed).read()
    elif redo_eagle or not os.path.exists(os.path.join(e, ".done")):
        if os.path.isdir(e):
            shutil.rmtree(e)
        os.makedirs(e)
        r = subprocess.run([os.path.join(REPO, "bin", "refharness.exe"), "con", "-timeout", "300s", "--", "-X", "-dCAMJOB",
                            "-j" + win(job), "-o" + win(e), win(brd)], capture_output=True, text=True, cwd=REPO)
        if r.returncode != 0:
            eagle_error = (r.stdout + r.stderr).strip()[-300:]
            open(failed, "w").write(eagle_error)
        else:
            if os.path.exists(failed):
                os.remove(failed)
            open(os.path.join(e, ".done"), "w").close()
    b = os.path.join(d, "beagle")
    if os.path.isdir(b):
        shutil.rmtree(b)
    os.makedirs(b)
    # BEAGLECON: another build (comparing two versions of Beagle).
    exe = os.environ.get("BEAGLECON") or os.path.join(REPO, "bin", "beaglecon.exe")
    r = subprocess.run([exe, "-X", "-dCAMJOB", "-j" + win(job), "-o" + win(b), win(brd)],
                       capture_output=True, text=True, cwd=REPO)
    if r.returncode != 0:
        return name, jobtag, {"error": "beagle: " + (r.stdout + r.stderr).strip()[-300:]}
    if eagle_error is not None:
        # No reference: Beagle's files are still checked on their own.
        js = os.path.join(d, "fabcheck.json")
        if os.path.exists(js):
            os.remove(js)
        r = subprocess.run([os.path.join(REPO, "bin", "fabcheck.exe"), "-json", js, job, brd, b],
                           capture_output=True, text=True, cwd=REPO)
        open(os.path.join(d, "fabcheck.txt"), "w").write(r.stdout + r.stderr)
        res = {"error": "eagle: " + eagle_error}
        if os.path.exists(js):
            res["beagle"] = json.load(open(js))["files"]
        return name, jobtag, res
    # The reference without its marker file.
    ref = os.path.join(d, "eagle-files")
    if os.path.isdir(ref):
        shutil.rmtree(ref)
    shutil.copytree(e, ref, ignore=shutil.ignore_patterns(".done"))
    js = os.path.join(d, "fabcheck.json")
    r = subprocess.run([os.path.join(REPO, "bin", "fabcheck.exe"), "-json", js, "-ref", ref, job, brd, b],
                       capture_output=True, text=True, cwd=REPO)
    open(os.path.join(d, "fabcheck.txt"), "w").write(r.stdout + r.stderr)
    if not os.path.exists(js):
        return name, jobtag, {"error": "fabcheck: " + (r.stdout + r.stderr).strip()[-300:]}
    return name, jobtag, json.load(open(js))


def line(name, jobtag, res):
    if "error" in res:
        own = ""
        if "beagle" in res:
            f = res["beagle"]
            own = " (beagle alone: %d err, open %d short %d)" % (len(f["errors"] or []), f["open"], len(f["shorts"] or []))
        return "%-44s %-6s FAILED %s%s" % (name, jobtag, res["error"].replace("\n", " ")[:120], own)
    f, e = res["files"], res["reference"]
    diffs = 0
    texts = 0
    for fd in res.get("diff") or []:
        if fd.get("Missing") or fd.get("Unexpected") or fd.get("Holes"):
            diffs += 1
            continue
        for r in fd.get("Regions") or []:
            if r["Text"]:
                texts += 1
            elif r["Area"] >= res["min_area"]:
                diffs += 1
    gap = lambda s: min(s["min_gap"].values()) if s["min_gap"] else float("nan")
    return ("%-44s %-6s %s beagle %2d err (open %d/%d short %d gap %.3f) eagle %2d err (open %d short %d gap %.3f) diffs %d texts %d"
            % (name, jobtag, "SAME" if res["same"] else "DIFF", len(f["errors"] or []), f["open"], f["unrouted"],
               len(f["shorts"] or []), gap(f), len(e["errors"] or []), e["open"], len(e["shorts"] or []), gap(e), diffs, texts))


def golden(cases):
    for c in cases:
        name, jobtag = c.split("/")
        # The repository keeps the synthetic boards' only.
        own = jobtag.startswith("beagle-")
        root = os.path.join(REPO if own else os.path.join(testfix.PRIVATE, "owner"), "testdata", "golden", "camjobs")
        src = os.path.join(OUT, name, jobtag)
        dst = os.path.join(root, name + "-" + jobtag)
        if os.path.isdir(dst):
            shutil.rmtree(dst)
        os.makedirs(os.path.join(dst, "in"))
        for f in glob.glob(os.path.join(src, "in", "*.brd")):
            shutil.copy(f, os.path.join(dst, "in"))
        shutil.copytree(os.path.join(src, "eagle-files"), os.path.join(dst, "eagle"))
        open(os.path.join(dst, "job.txt"), "w").write(os.path.basename(JOBS[jobtag]) + "\n")
        print("golden", dst)


def main():
    args = sys.argv[1:]
    if args[:1] == ["-golden"]:
        golden(args[1:])
        return
    jobs = 6
    redo = False
    filt = []
    while args:
        a = args.pop(0)
        if a == "-j":
            jobs = int(args.pop(0))
        elif a == "-redo-eagle":
            redo = True
        else:
            filt.append(a)
    todo = [b for b in boards() if not filt or any(f in b[0] for f in filt)]
    print(len(todo), "boards", flush=True)
    os.makedirs(OUT, exist_ok=True)
    results = {}
    with cf.ThreadPoolExecutor(jobs) as ex:
        futs = [ex.submit(run_one, n, p, j, redo) for n, p, j in todo]
        for fu in cf.as_completed(futs):
            name, jobtag, res = fu.result()
            results[name + "/" + jobtag] = res
            print(line(name, jobtag, res), flush=True)
    # eaglecon now and then hangs when several run at once: the timed out
    # boards again, one at a time.
    for n, p, j in todo:
        res = results[n + "/" + j]
        if "timed out" in res.get("error", ""):
            name, jobtag, res = run_one(n, p, j, True)
            results[name + "/" + jobtag] = res
            print("again:", line(name, jobtag, res), flush=True)
    rows = [line(k.split("/")[0], k.split("/")[1], v) for k, v in sorted(results.items())]
    if not filt:
        open(os.path.join(OUT, "summary.txt"), "w").write("\n".join(rows) + "\n")


if __name__ == "__main__":
    main()
