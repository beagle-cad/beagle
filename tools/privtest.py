"""Runs Go commands with the validation folder's test files added.

The validation folder (BEAGLE_PRIVATE, see internal/testfix) may hold Go
test files under gotests/, laid out as this repository
(gotests/internal/autoroute/x_test.go): tests that only make sense on its
designs, and the values testfix.Pick returns for them. They are added to
the packages with go's -overlay, without being copied here. It may also
hold whole commands (gotests/tools/x/main.go) for directories this
repository does not have: those are added for build and run only, since
go test and go vet need the directory.

    python tools/privtest.py test ./internal/...      # go test -overlay=... ./internal/...
    python tools/privtest.py vet ./...
    python tools/privtest.py build -o bin/x.exe ./tools/x
    python tools/privtest.py                          # only write and print the overlay file

Without BEAGLE_PRIVATE the command runs as it is.
"""
import json
import os
import subprocess
import sys

REPO = os.path.abspath(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))


def overlay(whole=True):
    priv = os.environ.get("BEAGLE_PRIVATE", "")
    src = os.path.join(priv, "gotests")
    if not priv or not os.path.isdir(src):
        return None
    rep = {}
    for d, _, fs in os.walk(src):
        for f in fs:
            if f.endswith(".go"):
                p = os.path.join(d, f)
                to = os.path.join(REPO, os.path.relpath(p, src))
                if whole or os.path.isdir(os.path.dirname(to)):
                    rep[to] = p
    out = os.path.join(REPO, "out", "private-overlay.json")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    with open(out, "w", encoding="utf-8") as f:
        json.dump({"Replace": rep}, f, indent=1)
    return out


def main():
    args = sys.argv[1:]
    ov = overlay(whole=not args or args[0] not in ("test", "vet"))
    if not args:
        print(ov or "no validation folder (BEAGLE_PRIVATE) or no gotests/ in it")
        return 0
    cmd = ["go", args[0]] + (["-overlay=" + ov] if ov else []) + args[1:]
    return subprocess.call(cmd, cwd=os.getcwd())


if __name__ == "__main__":
    sys.exit(main())
