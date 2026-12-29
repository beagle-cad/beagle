#!/bin/sh
# noplanes.sh in.brd out.brd: copies a board without the signal polygons on
# the outer copper layers (1 and 16). Boards are commonly routed before
# their ground pours are added (inner planes of 4-layer boards stay), and
# Eagle routes badly around existing pours, so autorouter comparisons
# start from this copy. The copper layers and Vias are made visible:
# RIPUP takes only what is visible, and a board saved with them hidden
# (to print a placement drawing, say) would keep its tracks.
perl -0777 -pe '
	s{(<signals>.*?</signals>)}{
		my $s = $1;
		$s =~ s{\n?<polygon [^>]*layer="(?:1|16)"[^>]*>.*?</polygon>}{}gs;
		$s
	}se;
	s{(<layer number="(\d+)"[^>]*?)visible="no"}{
		($2 >= 1 && $2 <= 16 || $2 == 18) ? $1 . q(visible="yes") : $&
	}ge;
' "$1" > "$2"
