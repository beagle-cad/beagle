#!/bin/sh
# check.sh [names...]: routes the synthetic boards with Beagle (as
# tools/autoroutebench.sh does) and compares the airwires left with
# testdata/synth/baseline.txt: a board left with more fails (a routing
# regression), fewer is reported as a gain (update the baseline).
OUT=${OUT:-/tmp/synthcheck}
mkdir -p "$OUT"
names=${*:-$(grep -v '^#' testdata/synth/baseline.txt | cut -d' ' -f1)}
fail=0
for n in $names; do
	G=testdata/golden/autoroute/$n
	cp "$G/$n.b#1" "$OUT/$n.brd"
	pre="SET CONFIRM YES; RIPUP;"
	case $n in *-pre) pre="SET CONFIRM YES;" ;; esac
	./bin/beaglecon.exe autoroute -pre "$pre" -o "$OUT/$n.out.brd" "$OUT/$n.brd" > "$OUT/$n.log" 2>&1
	got=$(./bin/routestat.exe "$OUT/$n.out.brd" | sed 's/.*airwires *\([0-9]*\).*vias *\([0-9]*\).*/\1 \2/')
	set -- $(grep "^$n " testdata/synth/baseline.txt)
	a=${got% *}; v=${got#* }
	if [ "$a" -gt "$2" ]; then
		echo "REGRESSION $n: $a airwires left (baseline $2, Eagle $4)"; fail=1
	elif [ "$a" -lt "$2" ]; then
		echo "gain $n: $a airwires left (baseline $2, Eagle $4), vias $v"
	else
		echo "ok $n: $a airwires left (Eagle $4), vias $v (baseline $3, Eagle $5)"
	fi
done
exit $fail
