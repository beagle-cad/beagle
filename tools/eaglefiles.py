"""Where the tools that run Eagle keep its files: its settings, and its
results for a drawing (the Go tools' tools/valdir does the latter).

Settings: Eagle writes its settings file (eaglerc) when it exits, and names
folders and recent files in it, so none is kept in the repository. Runs use
copies of eaglerc.pristine in the folder BEAGLE_EAGLE_SETTINGS_DIR names,
else in the validation folder's owner/testdata/eagle-settings
(BEAGLE_PRIVATE, see tools/pybeagle/testfix.py), else in out/eagle-settings.
eaglerc.pristine is looked for there, then in the validation folder;
without one, it is made from the user's own Eagle 9.6.1 settings, without
their recent files, command history, printer and folders (clean).

Results: the repository holds results for its own synthetic drawings only.

    python tools/eaglefiles.py settings              # a fresh eaglerc; prints its path
    python tools/eaglefiles.py results DRAWING DIR   # prints the folder for DIR's results
    python tools/eaglefiles.py scrub FILE...         # paths in Eagle's logs made relative
    python tools/eaglefiles.py clean FILE...         # settings files without their user's own entries
"""
import os
import re
import shutil
import sys

sys.path.append(os.path.join(os.path.dirname(os.path.abspath(__file__)), "pybeagle"))
import testfix  # noqa: E402

REPO = testfix.REPO


def settings_folder():
    d = os.environ.get("BEAGLE_EAGLE_SETTINGS_DIR")
    if not d:
        d = (os.path.join(testfix.PRIVATE, "owner", "testdata", "eagle-settings") if testfix.PRIVATE
             else os.path.join(REPO, "out", "eagle-settings"))
    os.makedirs(d, exist_ok=True)
    return os.path.abspath(d)


def pristine():
    p = os.path.join(settings_folder(), "eaglerc.pristine")
    if os.path.exists(p):
        return p
    shared = testfix.data(os.path.join(REPO, "testdata", "eagle-settings", "eaglerc.pristine"))
    if os.path.exists(shared):
        return shared
    user = os.path.join(os.environ.get("APPDATA", ""), "Eagle", "settings", "9.6.1", "eaglerc")
    if not os.path.exists(user):
        raise SystemExit("no Eagle settings: start Eagle 9.6.1 once, or put an eaglerc.pristine in " + settings_folder())
    open(p, "wb").write(clean(open(user, "rb").read()))
    return p


# Entries that say what the user worked on (the layer presets and bus names
# of the command popups stay), and Eagle's own folders.
_PERSONAL = re.compile(rb"^(Recent\.|Cam\.RecentCAMFiles\.|Printer\.Name |Project\.Dir |[A-Za-z]+\.CommandPopup\.)")
_KEPT = re.compile(rb"^[A-Za-z]+\.CommandPopup\.(Display|Bus)\.")
_DIR = re.compile(rb'^Directories\.([A-Za-z]+) = "(.*)"$')
_DIRS = {b"Cam": b"$HOME/EAGLE/cam", b"Dbl": b"$HOME/EAGLE/design blocks", b"Dru": b"$HOME/EAGLE/design rules",
         b"Epf": b"$HOME/EAGLE/projects", b"Lbr": b"$HOME/EAGLE/libraries", b"Scr": b"$HOME/EAGLE/scripts",
         b"Sim": b"$EAGLEDIR/ngspice/bin", b"SimModels": b"$HOME/EAGLE/spice", b"Ulp": b"$HOME/EAGLE/ulps"}


def clean(b):
    """An Eagle settings file without what is its user's own: recent files,
    the history of the command popups, the printer, and folders of Options >
    Directories other than Eagle's (those become Eagle's again). Display
    options, keys and window sizes stay. The same as eaglerun.CleanSettings
    of tools/refharness."""
    out = []
    for line in b.splitlines(keepends=True):
        text = line.rstrip(b"\r\n")
        if _PERSONAL.match(text) and not _KEPT.match(text):
            continue
        m = _DIR.match(text)
        if m and m.group(1) in _DIRS and any(
                d and not d.startswith((b"$HOME", b"$EAGLEDIR")) for d in m.group(2).split(b";")):
            line = b'Directories.' + m.group(1) + b' = "' + _DIRS[m.group(1)] + b'"' + line[len(text):]
        out.append(line)
    return b"".join(out)


def rc(worker=None):
    """The path of a run's settings file: each Eagle running at the same
    time needs its own (worker, a number)."""
    return os.path.join(settings_folder(), "eaglerc" if worker is None else "eaglerc.w%d" % worker)


def fresh(path):
    """Makes path a copy of eaglerc.pristine."""
    shutil.copy(pristine(), path)
    return path


def _under(p, d):
    norm = lambda x: os.path.normcase(os.path.abspath(x))
    return norm(p).startswith(norm(d) + os.sep)


def results(drawing, d):
    """The folder that takes the place of d (a folder of the repository, as
    testdata/golden/autoroute) for results made from drawing: d itself for a
    drawing under testdata/, else its place in the validation folder, else
    under out/."""
    if _under(drawing, os.path.join(REPO, "testdata")):
        return os.path.join(REPO, d)
    if not testfix.PRIVATE:
        return os.path.join(REPO, "out", d)
    eagles = _under(drawing, os.path.join(testfix.PRIVATE, "autodesk")) or "eagle-9.6.1" in drawing.replace("\\", "/").split("/")
    return os.path.join(testfix.PRIVATE, "autodesk" if eagles else "owner", d)


def scrub(path):
    """Takes the repository's absolute path out of a text file Eagle wrote
    (the Job line of an autorouter log), leaving paths relative to it."""
    b = open(path, "rb").read()
    pat = re.compile(rb"[\\/]+".join(re.escape(s).encode() for s in REPO.replace("\\", "/").split("/")) + rb"[\\/]+", re.I)
    out = pat.sub(b"", b)
    if out != b:
        open(path, "wb").write(out)


def main(argv):
    if argv[:1] == ["settings"]:
        print(fresh(rc()).replace("\\", "/"))
    elif argv[:1] == ["results"] and len(argv) == 3:
        print(os.path.abspath(results(argv[1], argv[2])).replace("\\", "/"))
    elif argv[:1] == ["scrub"]:
        for p in argv[1:]:
            scrub(p)
    elif argv[:1] == ["clean"]:
        for p in argv[1:]:
            b = open(p, "rb").read()
            if clean(b) != b:
                open(p, "wb").write(clean(b))
    else:
        raise SystemExit(__doc__)


if __name__ == "__main__":
    main(sys.argv[1:])
