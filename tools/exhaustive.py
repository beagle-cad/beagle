"""Does every board Eagle routes also route in Beagle? For each board of
a folder of your own (-src, or without it the validation folder's
owner/sample/exhaustive, BEAGLE_PRIVATE; XML boards with connections): a
routing copy without the outer ground/power pours (tools/noplanes.sh),
then Eagle's Effort Low variants (TopRouter off), finest grid first, each
run alone on the hidden desktop (tools/eaglepass.py, the board's own
passes), stopping at the first that routes everything; then Beagle
(tools/arfirst) the same way, the variant Eagle succeeded with first.
Results are kept per board in out/exhaustive/<board>/ (eagle.json,
beagle.json; another Beagle run of the boards it missed goes in
beagle2.json and on), so a run resumes where it stopped.

    python tools/exhaustive.py run [-src dir] [-eagle 6] [-beagle 6] [boards...]
    python tools/exhaustive.py report      # out/exhaustive/report.md

Eagle runs in several copies at once, each with its own settings file
(eaglerc.w<N>, see tools/eaglefiles.py).
"""
import argparse
import glob
import json
import os
import queue
import re
import subprocess
import sys
import threading
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import eaglefiles  # noqa: E402

REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
OUT = os.path.join(REPO, "out", "exhaustive")
PY = sys.executable
lock = threading.Lock()


def log(*a):
    with lock:
        print(time.strftime("%H:%M:%S"), *a, flush=True)


def boards(src, names):
    out = []
    for f in sorted(glob.glob(os.path.join(src, "*.brd"))):
        name = os.path.basename(f)[:-4]
        if names and name not in names:
            continue
        head = open(f, "rb").read(300)
        if b"<eagle" not in head and b"<?xml" not in head:
            continue  # Eagle's old binary format
        text = open(f, encoding="utf-8", errors="replace").read()
        m = re.search(r"<signals>(.*?)</signals>", text, re.S)
        sigs = re.findall(r"<signal [^>]*>(.*?)</signal>", m.group(1) if m else "", re.S)
        conns = sum(max(0, len(re.findall(r"<contactref ", s)) - 1) for s in sigs)
        if conns == 0:
            continue
        out.append((name, f, conns))
    return out


def prep(name, src):
    d = os.path.join(OUT, name)
    os.makedirs(d, exist_ok=True)
    b = os.path.join(d, name + ".b#1")
    if not os.path.exists(b):
        subprocess.run(["sh", os.path.join(REPO, "tools", "noplanes.sh"), src, b], check=True)
    vfile = os.path.join(d, "variants.txt")
    if not os.path.exists(vfile):
        r = subprocess.run([os.path.join(REPO, "bin", "arfirst.exe"), "-list", b], capture_output=True, text=True)
        open(vfile, "w").write(r.stdout)
    variants = []
    for line in open(vfile):
        parts = line.split()
        if parts:
            variants.append((int(parts[0]), parts[1], parts[2] if len(parts) > 2 else ""))
    # Finest grid first.
    unit = lambda g: float(re.sub(r"[a-z]+$", "", g)) * (0.0254 if g.endswith("mil") else 1)
    variants.sort(key=lambda v: (unit(v[1]), v[0]))
    return d, b, variants


def pro_left(path):
    t = open(path, encoding="utf-8", errors="replace").read()
    c = re.search(r"(?m)^Connections\s*:\s*(\d+)\s*predefined:\s*(\d+)", t)
    r = re.search(r"(?m)^Routed\s*:.*?(\d+)\s*$", t)
    v = re.search(r"(?m)^Vias\s*:.*?(\d+)\s*$", t)
    if not c or not r:
        return None
    return int(c.group(1)) - int(c.group(2)) - int(r.group(1)), int(v.group(1)) if v else 0, int(c.group(1)) - int(c.group(2))


def eagle_board(name, src, worker, timeout):
    d, b, variants = prep(name, src)
    res_path = os.path.join(d, "eagle.json")
    if os.path.exists(res_path):
        return
    rc = eaglefiles.rc(worker)
    res = {"board": name, "variants": [], "success": 0, "best": -1}
    t0 = time.time()
    for k, grid, dirs in variants:
        vd = os.path.join(d, "eagle-v%d" % k)
        args = [PY, os.path.join(REPO, "tools", "eaglepass.py"), b, vd, "-grid", grid, "-dirs=", "-keep",
                "-rc", rc, "-timeout", str(timeout)]
        if dirs:
            args.append("-vdirs=" + dirs)
        ts = time.time()
        subprocess.run(args, capture_output=True, text=True)
        pros = glob.glob(os.path.join(vd, "*.pro"))
        v = {"k": k, "grid": grid, "dirs": dirs, "secs": round(time.time() - ts, 1)}
        got = pro_left(pros[0]) if pros else None
        if got is None:
            v["error"] = "no statistics (timeout or crash)"
        else:
            v["left"], v["vias"], res["conns"] = got
            if res["best"] < 0 or v["left"] < res["best"]:
                res["best"] = v["left"]
        res["variants"].append(v)
        if v.get("left") == 0:
            res["success"] = k
            break
    res["secs"] = round(time.time() - t0, 1)
    json.dump(res, open(res_path, "w"))
    log("eagle ", name, "success v%d" % res["success"] if res["success"] else "best %s" % res["best"], "%.0fs" % res["secs"])


def beagle_board(name, src, timeout):
    d, b, variants = prep(name, src)
    res_path = os.path.join(d, "beagle.json")
    if os.path.exists(res_path):
        return
    order = [k for k, _, _ in variants]
    try:
        e = json.load(open(os.path.join(d, "eagle.json")))
        if e.get("success"):
            order.remove(e["success"])
            order.insert(0, e["success"])
    except (OSError, ValueError):
        pass
    t0 = time.time()
    r = subprocess.run([os.path.join(REPO, "bin", "arfirst.exe"), "-order", ",".join(map(str, order)),
                        "-timeout", "%ds" % timeout, b], capture_output=True, text=True)
    try:
        res = json.loads(r.stdout.strip().splitlines()[-1])
    except (ValueError, IndexError):
        res = {"board": name, "error": (r.stderr or r.stdout)[-300:], "success": 0, "best": -1}
    res["board"], res["secs"] = name, round(time.time() - t0, 1)
    json.dump(res, open(res_path, "w"))
    log("beagle", name, "success v%d" % res["success"] if res.get("success") else "best %s" % res.get("best"), "%.0fs" % res["secs"])


def run(a):
    src = a.src or (os.path.join(eaglefiles.testfix.PRIVATE, "owner", "sample", "exhaustive") if eaglefiles.testfix.PRIVATE else "")
    if not os.path.isdir(src):
        raise SystemExit("which boards? give their folder with -src")
    todo = boards(src, set(a.boards))
    log("boards:", len(todo))
    eq, bq = queue.Queue(), queue.Queue()
    # Small boards first: most results soonest.
    for t in sorted(todo, key=lambda t: t[2]):
        eq.put(t)

    def eworker(w):
        while True:
            try:
                name, src, _ = eq.get_nowait()
            except queue.Empty:
                return
            try:
                eagle_board(name, src, w, a.eagle_timeout)
            except Exception as ex:  # keep going
                log("eagle ", name, "error", ex)
            bq.put((name, src))

    def bworker():
        while True:
            try:
                item = bq.get(timeout=5)
            except queue.Empty:
                if all(not t.is_alive() for t in ets) and bq.empty():
                    return
                continue
            name, src = item
            try:
                e = json.load(open(os.path.join(OUT, name, "eagle.json")))
            except (OSError, ValueError):
                e = {}
            if not e.get("success") and not a.all:
                continue  # Eagle can't route it: not the question
            try:
                beagle_board(name, src, a.beagle_timeout)
            except Exception as ex:
                log("beagle", name, "error", ex)

    ets = [threading.Thread(target=eworker, args=(w,)) for w in range(a.eagle)]
    bts = [threading.Thread(target=bworker) for _ in range(a.beagle)]
    for t in ets + bts:
        t.start()
    for t in ets + bts:
        t.join()
    report()


def esc(s):
    return s.replace("|", "\\|")


def report():
    rows = []
    for d in sorted(glob.glob(os.path.join(OUT, "*"))):
        if not os.path.isdir(d):
            continue
        name = os.path.basename(d)
        try:
            e = json.load(open(os.path.join(d, "eagle.json")))
        except (OSError, ValueError):
            continue
        try:
            b = json.load(open(os.path.join(d, "beagle.json")))
        except (OSError, ValueError):
            b = None
        # Further runs of Beagle on the boards it missed: beagle2.json, then
        # beagle3.json, ...; the latest counts.
        for k in range(2, 10):
            try:
                b2 = json.load(open(os.path.join(d, "beagle%d.json" % k)))
            except (OSError, ValueError):
                continue
            if b2.get("variants") is not None:
                b2["rerun"] = k
                b = b2
        rows.append((name, e, b))

    def vname(res, k):
        for v in res.get("variants", []):
            if v.get("k") == k:
                if "grid" in v:
                    return esc(("%s %s" % (v["grid"], v.get("dirs", ""))).strip())
                return esc(v.get("name", ""))
        return ""

    eagle_ok = [r for r in rows if r[1].get("success")]
    both = [r for r in eagle_ok if r[2] and r[2].get("success")]
    missing = [r for r in eagle_ok if not r[2]]
    fail = [r for r in eagle_ok if r[2] and not r[2].get("success")]
    eagle_no = [r for r in rows if not r[1].get("success")]
    fixed = [r for r in both if r[2].get("rerun")]
    L = ["# Exhaustive boards: does Beagle route what Eagle routes?", "",
         "Run %s. XML boards with connections; outer ground/power pours removed "
         "(two-sided boards are routed without them, the pours added after). Effort Low, TopRouter off, "
         "the boards' own autorouter settings; finest grid first, stopping at the first variant that "
         "routes everything (tools/exhaustive.py)." % time.strftime("%Y-%m-%d %H:%M"), "",
         "| | Boards |", "|---|---|",
         "| Eagle tried | %d |" % len(rows),
         "| Eagle routes 100%% | %d |" % len(eagle_ok),
         "| ... and Beagle routes 100%% too | %d (%d of them on a rerun) |" % (len(both), len(fixed)),
         "| ... and Beagle does NOT | %d |" % len(fail),
         "| ... Beagle not run yet | %d |" % len(missing),
         "| Eagle routes no variant to 100%% | %d |" % len(eagle_no), ""]
    if fail:
        L += ["## Eagle routes them, Beagle doesn't", "",
              "| Board | Connections | Eagle's variant | Beagle's best (left) | Beagle's variants |", "|---|---|---|---|---|"]
        for name, e, b in fail:
            vs = ", ".join("%s: %s" % (esc(v.get("name", "")), v.get("left") if v.get("left", -1) >= 0 else v.get("error"))
                           for v in b.get("variants", []))
            L.append("| %s | %s | %s | %s | %s |" % (name, e.get("conns", ""), vname(e, e["success"]), b.get("best"), vs))
        L.append("")
    L += ["## Both route them", "", "| Board | Connections | Eagle's variant (vias, s) | Beagle's variant (vias, s) |",
          "|---|---|---|---|"]
    for name, e, b in both:
        ev = next(v for v in e["variants"] if v["k"] == e["success"])
        bv = next(v for v in b["variants"] if v["k"] == b["success"])
        L.append("| %s | %s | %s (%s, %.0f) | %s (%s, %.0f)%s |" % (name, e.get("conns", ""), vname(e, e["success"]), ev.get("vias"),
                                                                 e.get("secs", 0), esc(bv.get("name", "")), bv.get("vias"),
                                                                 b.get("secs") or round(sum(x.get("secs", 0) for x in b.get("variants", []))), " on a rerun" if b.get("rerun") else ""))
    L += ["", "## Eagle routes no variant to 100%", "", "| Board | Connections | Eagle's best (left) | Beagle's best |", "|---|---|---|---|"]
    for name, e, b in eagle_no:
        L.append("| %s | %s | %s | %s |" % (name, e.get("conns", ""), e.get("best"), b.get("best") if b else "not run"))
    os.makedirs(OUT, exist_ok=True)
    open(os.path.join(OUT, "report.md"), "w", encoding="utf-8").write("\n".join(L) + "\n")
    print("report:", os.path.join(OUT, "report.md"), "| eagle ok", len(eagle_ok), "both", len(both), "beagle fails", len(fail))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("cmd", choices=["run", "report"])
    ap.add_argument("boards", nargs="*")
    ap.add_argument("-src", default="", help="the folder of boards")
    ap.add_argument("-eagle", type=int, default=6, help="Eagle copies at once")
    ap.add_argument("-beagle", type=int, default=6, help="Beagle boards at once")
    ap.add_argument("-eagle-timeout", dest="eagle_timeout", type=int, default=900, help="seconds per Eagle variant")
    ap.add_argument("-beagle-timeout", dest="beagle_timeout", type=int, default=1200, help="seconds per Beagle variant")
    ap.add_argument("-all", action="store_true", help="run Beagle also where Eagle routes no variant")
    a = ap.parse_args()
    if a.cmd == "run":
        run(a)
    else:
        report()


if __name__ == "__main__":
    main()
