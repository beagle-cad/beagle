#!/bin/sh
# arrandom.sh: makes the random autorouter test boards (tools/arboard.py
# random) and routes each in Eagle (tools/eaglepass.py), keeping Eagle's
# result under testdata/golden/autoroute-passes/<board>/all-25-<dirs>.
# tools/arcmp then routes the same boards in Beagle and compares.
#
#   PYTHON=python.exe sh tools/arrandom.sh [one|def|two|all]
#
# one: ten one-layer boards (3 DIPs, 80% of pins used; Bottom | for odd
#      seeds, - for even), seeds 11-20, plus random3. Ripup-heavy.
# def: eight two-layer boards (9 DIPs) on Beagle's new-board template as it
#      is (Eagle's default autorouter settings, 6 mil rules), seeds 31-38,
#      |- and -| on alternate seeds.
# two: ten two-layer boards (9 DIPs, every pin used; Top |, Bottom -),
#      seeds 21-30, plus random1 and random2. Via counts.
# Eagle takes a few seconds per board; the boards are deterministic, so
# rerunning only refreshes Eagle's results.
set -e
P=${PYTHON:-python}
cd "$(dirname "$0")/.."
which=${1:-all}
mkdir -p testdata/arboards
run() { # name seed chips fill dirs tag
	SEED=$2 CHIPS=$3 FILL=$4 "$P" tools/arboard.py random "testdata/arboards/$1.brd"
	"$P" tools/eaglepass.py "testdata/arboards/$1.brd" "testdata/golden/autoroute-passes/$1/all-25-$6" -grid 25mil "-dirs=$5" |
		grep "^Routed" | sed "s/^/$1 /"
}
if [ "$which" = one ] || [ "$which" = all ]; then
	for s in 11 12 13 14 15 16 17 18 19 20; do
		if [ $((s % 2)) = 1 ]; then run r1l$s $s 3 0.8 "0|" nv; else run r1l$s $s 3 0.8 "0-" nh; fi
	done
	run random3 3 3 0.8 "0|" nv
fi
if [ "$which" = def ] || [ "$which" = all ]; then
	# The default autorouter settings: the via counts of the optimize
	# passes as most boards have them.
	for s in 31 32 33 34 35 36 37 38; do
		if [ $((s % 2)) = 1 ]; then d="|-"; t=vh; else d="-|"; t=hv; fi
		(TEMPLATE=internal/editor/templates/new.brd; export TEMPLATE; run r2d$s $s 9 1.0 "$d" $t)
	done
fi
if [ "$which" = two ] || [ "$which" = all ]; then
	for s in 21 22 23 24 25 26 27 28 29 30; do
		run r2l$s $s 9 1.0 "|-" vh
	done
	run random1 1 6 0.7 "|-" vh
	run random2 2 9 0.9 "|-" vh
fi
