#!/bin/sh
# arboards.sh: the recipes of the autorouter test boards in
# testdata/arboards, and of the boards that Eagle's results in
# testdata/golden/autoroute-passes/busdevlen* and
# testdata/golden/autoroute/toporder were made from: each board's
# tools/arboard.py kind and settings. The boards are deterministic.
#
#   PYTHON=python.exe sh tools/arboards.sh OUTDIR [board ...]
#
# writes OUTDIR/<board>.brd for the boards named, or for all: the 45 of
# testdata/arboards, busdevlen8 to busdevlen24 and the three toporder ones.
# Eagle's runs on them: tools/arrandom.sh (r1l*, r2l*, random*) and
# tools/eaglepass.py (the others).
set -e
P=${PYTHON:-python}
T=$(dirname "$0")
if [ -z "$1" ]; then
	echo "usage: arboards.sh OUTDIR [board ...]" >&2
	exit 2
fi
out=$1
shift
want=" $* "
mkdir -p "$out"
# Settings of the caller's own would change the boards.
unset TEMPLATE STEP DRILL SHORT LEN WALLS SEED CHIPS FILL
make() { # name kind [VAR=value ...]
	name=$1 kind=$2
	shift 2
	case $want in "  " | *" $name "*) ;; *) return 0 ;; esac
	env "$@" "$P" "$T/arboard.py" "$kind" "$out/$name.brd"
}

for k in busalign busdev busjogs buslong busnear busorder buspairs bussame bussmd bustol diag order; do
	make $k $k
done
make busdev120 busdev LEN=120
make busdevs busdev DRILL=0.4
make busdev2 busdev2 STEP=0.3175
make busdev3 busdev2 STEP=0.3175 WALLS=6,7,8
make busrace busrace DRILL=0.4
make busshort busshortrow
make busshort2 busshortrow SHORT=6,7,8,9,10,12,16
make busshort3 busshort STEP=0.127 SHORT=30,31,32,33,34,35
make busshort3s busshort STEP=0.127 SHORT=30,31,32,33,34,35 DRILL=0.4
make busshort4 busshort STEP=0.127 SHORT=18,19,20,21,22,23,24,25,26 DRILL=0.4
for s in 11 12 13 14 15 16 17 18 19 20; do
	make r1l$s random SEED=$s CHIPS=3 FILL=0.8
done
for s in 21 22 23 24 25 26 27 28 29 30; do
	make r2l$s random SEED=$s CHIPS=9 FILL=1.0
done
make random1 random SEED=1 CHIPS=6 FILL=0.7
make random2 random SEED=2 CHIPS=9 FILL=0.9
make random3 random SEED=3 CHIPS=3 FILL=0.8

for n in 8 12 16 20 24; do
	make busdevlen$n busdev LEN=$n
done
for k in toporder toporder2 topcomb; do
	make $k $k
done
