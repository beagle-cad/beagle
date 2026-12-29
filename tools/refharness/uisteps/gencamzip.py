"""File > Generate CAM data in Eagle 9.6.1 (refharness ui, the hidden
desktop), carried through: the file list it shows, OK, the archive saved
where the save dialog is told, for boards of two layers, of four layers
used and of a four layer setup with two used. Output under
eagle-ui/gencamzip/<board>/ (gencam.txt, the zip).

    python tools/refharness/uisteps/gencamzip.py
"""
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import objects  # noqa: E402

OUT = os.path.join(objects.UI, "gencamzip")
# The boards, by their paths in the repository.
BOARDS = [objects.ref(p) for p in objects.pick(
    "gencamzip boards", ("testdata/parity/base/{base}.brd", "testdata/synth/synth-logic-grid-4l.brd"))]


def steps(zip_path):
    return "\n".join([
        "wait Board", "activate", "sleep 1500", "mark", "click MenuItem:File Alt+F", "sleep 800",
        "menuclick Generate CAM data", "sleep 6000", "trynew", "dump gencam.txt", "snap gencam.png",
        "click Button:OK", "sleep 3000", "wait Create ZIP CAM archive", "activate", "dump save.txt",
        "type " + zip_path, "sleep 500", "key enter", "sleep 15000", "windows", "wait Board", "sleep 500"]) + "\n"


def main():
    names = sys.argv[1:]
    for brd in BOARDS:
        name = os.path.splitext(os.path.basename(brd))[0]
        if names and name not in names:
            continue
        out = os.path.join(OUT, name)
        if os.path.isdir(out):
            shutil.rmtree(out)
        os.makedirs(out)
        b = os.path.join(out, os.path.basename(brd))
        shutil.copy(brd, b)
        zp = os.path.join(out, "eagle-cam.zip")
        sf = os.path.join(out, "steps.txt")
        open(sf, "w").write(steps(zp.replace("/", "\\")))
        r = subprocess.run([objects.EXE, "ui", "-steps", sf, "-out", out, "-timeout", "300s", "--", b],
                           capture_output=True, text=True)
        open(os.path.join(out, "run.log"), "w").write(r.stdout + r.stderr)
        print(name, "rc", r.returncode, "zip" if os.path.exists(zp) else "no zip", flush=True)


if __name__ == "__main__":
    main()
