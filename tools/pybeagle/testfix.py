"""Finds the data tests and tools run on (as internal/testfix).

The repository holds synthetic test data only. Everything else lives in a
validation folder named by BEAGLE_PRIVATE: designs that are not public
under owner/, material from an Eagle installation under autodesk/, each
laid out as in this repository. data(), glob() and listdir() look in the
repository first and then there.

The schematic and board pair is written "{base}" and its second library
"{lib}": path() and name() turn that into the synthetic pair
(testdata/parity/base/synth-base.sch/.brd, synth-parts.lbr,
tools/synthboards/genpair.py) or the pair the validation folder's
testfix.json names. pick() chooses what a test expects of the pair; the
validation folder's values are PICKS in its testfix_picks.py.

Without BEAGLE_PRIVATE everything runs on the synthetic pair; with it, on
the validation pair unless BEAGLE_TESTDATA=synth."""
import glob as _glob
import importlib.util
import json
import os

REPO = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".."))
PRIVATE = os.environ.get("BEAGLE_PRIVATE", "")
SYNTH = not PRIVATE or os.environ.get("BEAGLE_TESTDATA") == "synth"
ROOTS = ("owner", "autodesk")

_SYNTH_NAMES = {"base": "synth-base", "lib": "synth-parts"}
_SYNTH_HOME = ("testdata/golden/autoroute/{base}/", "testdata/golden/cam/{base}-pair/in/", "sample/")


def _names():
    if SYNTH:
        return _SYNTH_NAMES
    with open(os.path.join(PRIVATE, "testfix.json"), encoding="utf-8") as f:
        return json.load(f)["names"]


NAMES = _names()
NAME = NAMES["base"]


def _rel(p):
    r = os.path.relpath(os.path.abspath(p), REPO)
    return None if r == ".." or r.startswith(".." + os.sep) else r


def data(p):
    """A file or folder of test data: p when it exists, else its place
    under the validation folder's owner/ or autodesk/ when it is there,
    else p."""
    if os.path.exists(p) or not PRIVATE:
        return p
    r = _rel(p)
    if r is None:
        return p
    for d in ROOTS:
        q = os.path.join(PRIVATE, d, r)
        if os.path.exists(q):
            return q
    return p


def have(p):
    return os.path.exists(data(p))


def _merged(p, anchor, find):
    seen, hits = set(), []

    def add(base, paths):
        for m in paths:
            k = os.path.relpath(m, base).replace("\\", "/")
            if k not in seen:
                seen.add(k)
                hits.append((k, m))

    add(anchor, find(p))
    r, ra = _rel(p), _rel(anchor)
    if PRIVATE and r is not None:
        for d in ROOTS:
            add(os.path.join(PRIVATE, d, ra), find(os.path.join(PRIVATE, d, r)))
    return [m for _, m in sorted(hits)]


def glob(pattern):
    """glob.glob over the repository and the validation folder together."""
    i = min([pattern.find(c) for c in "*?[" if c in pattern] or [len(pattern)])
    anchor = os.path.dirname(pattern[:i] + "x") if i < len(pattern) else pattern
    return _merged(pattern, anchor, _glob.glob)


def listdir(d):
    """The entries of a folder (their paths), over both, in name order."""
    return _merged(d, d, lambda x: [os.path.join(x, e) for e in os.listdir(x)] if os.path.isdir(x) else [])


def name(n):
    """A name written with braces ("{base}") as the drawing's name."""
    for k, v in NAMES.items():
        n = n.replace("{" + k + "}", v)
    return n


def path(p):
    """A path written with "{base}" or "{lib}" as the drawing tests run on,
    found as data() does. On the synthetic pair the folders the validation
    pair is read from become testdata/parity/base."""
    if "{" not in p:
        return data(p)
    s = p.replace("\\", "/")
    if SYNTH:
        for pre in _SYNTH_HOME:
            i = s.find(pre)
            if i >= 0:
                s = s[:i] + "testdata/parity/base/" + s[i + len(pre):]
                break
    return data(os.path.normpath(name(s)))


def ui(p):
    """A capture of Eagle's UI given by its path under docs/ref/eagle-ui:
    on the synthetic pair the same under docs/ref/eagle-ui-synth. Captures
    are only ever in the validation folder."""
    if SYNTH:
        s = p.replace("\\", "/").replace("docs/ref/eagle-ui/", "docs/ref/eagle-ui-synth/", 1)
        if s.endswith("docs/ref/eagle-ui"):
            s += "-synth"
        p = os.path.normpath(s)
    return data(p)


_picks = None


def pick(key, synth):
    """What a test expects of the pair: synth on the synthetic pair, the
    validation folder's value for key (PICKS in its testfix_picks.py)
    otherwise."""
    global _picks
    if SYNTH:
        return synth
    if _picks is None:
        spec = importlib.util.spec_from_file_location("testfix_picks", os.path.join(PRIVATE, "testfix_picks.py"))
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        _picks = mod.PICKS
    return _picks[key]
