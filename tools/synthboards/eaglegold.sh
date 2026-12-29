#!/bin/sh
# eaglegold.sh [names...]: Eagle 9.6.1's autorouter (hidden desktop, one at
# a time) on the synthetic boards in testdata/synth, kept as goldens in
# testdata/golden/autoroute/<name> (tools/autoroutegold.sh).
names=${*:-$(cd testdata/synth && ls *.brd | grep -v -- '-pour\.brd' | sed 's/\.brd$//')}
for n in $names; do
	echo "== $n $(date +%H:%M:%S)"
	pre="SET CONFIRM YES; RIPUP;"
	# Boards routed in part (derive.py's -pre) keep their tracks.
	case $n in *-pre) pre="SET CONFIRM YES;" ;; esac
	TIMEOUT=${TIMEOUT:-3600s} sh tools/autoroutegold.sh "$n" "testdata/synth/$n.brd" "$pre"
done
