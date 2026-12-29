#!/bin/sh
# autoroutebench.sh [names...]: autoroutes the baseline boards in
# testdata/golden/autoroute (and the validation folder's, tools/datapath.sh)
# with Beagle (after RIPUP, as the Eagle runs) and prints Beagle's and
# Eagle's figures side by side.
. "$(dirname "$0")/datapath.sh"
OUT=${OUT:-/tmp/autoroutebench}
mkdir -p "$OUT"
names=${*:-$(names testdata/golden/autoroute)}
for n in $names; do
	G=$(data "testdata/golden/autoroute/$n")
	[ -f "$G/$n.b#1" ] || continue
	cp "$G/$n.b#1" "$OUT/$n.brd"
	pre="SET CONFIRM YES; RIPUP;"
	# hexapodu keeps its hand-routed AC traces (its Eagle run had no RIPUP).
	[ "$n" = hexapodu ] && pre="SET CONFIRM YES;"
	# The synthetic boards routed in part keep their predefined tracks.
	case $n in *-pre) pre="SET CONFIRM YES;" ;; esac
	start=$(date +%s)
	./bin/beaglecon.exe autoroute -pre "$pre" -o "$OUT/$n.out.brd" "$OUT/$n.brd" > "$OUT/$n.log" 2>&1
	end=$(date +%s)
	echo "== $n ($((end-start)) s; Eagle $(grep Elapsed "$G/$n.pro" | cut -c17-))"
	grep 'RoutingGrid' "$OUT/$n.log" | sed 's/^/beagle /'
	grep 'RoutingGrid' "$G/$n.pro" | sed 's/^/eagle  /'
	./bin/routestat.exe ${DRC:+-drc} "$OUT/$n.out.brd" | sed 's/^[^ ]* */beagle /'
	./bin/routestat.exe ${DRC:+-drc} "$G/$n.brd" | sed 's/^[^ ]* */eagle  /'
done
