#!/bin/sh
# autoroutegold.sh name board.brd [commands]: runs Eagle's autorouter on a
# copy of a board (after the given commands, default "SET CONFIRM YES; RIPUP;") on the
# hidden desktop, keeping the routed board and Eagle's statistics in
# testdata/golden/autoroute/NAME (TIMEOUT=3h for slow boards), or for a
# board that is not under testdata/ in the same place of the validation
# folder (tools/eaglefiles.py). PYTHON names the Python to use.
PY=${PYTHON:-python}
T=$(dirname "$0")
name=$1; brd=$2; pre=${3:-SET CONFIRM YES; RIPUP;}
D=$("$PY" "$T/eaglefiles.py" results "$brd" testdata/golden/autoroute) || exit 1
RC=$("$PY" "$T/eaglefiles.py" settings) || exit 1
G=$D/$name
mkdir -p "$G"
cp "$brd" "$G/$name.brd"
chmod u+w "$G/$name.brd"
# Variant jobs left by an interrupted run make Eagle ask about them.
rm -f "$G/$name"_*.job
./bin/refharness.exe eagle -timeout ${TIMEOUT:-3600s} -- -U "$RC" -C "$pre AUTO; WRITE; QUIT;" "$G/$name.brd" | tail -1
"$PY" "$T/eaglefiles.py" scrub "$G/$name.pro"
grep 'Final\|Vias  \|Elapsed\|RoutingGrid' "$G/$name.pro"
