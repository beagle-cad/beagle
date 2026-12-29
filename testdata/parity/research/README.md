Parity scripts Beagle does not match yet, kept for study (TestParity does
not run them). Their Eagle results are in ../eagle/<case>/; to rerun one,
copy it into ../cases and run `go run ./tools/parity -v -run <case>`.
Those marked (validation) use drawings that are not in the repository:
they, their drawings and their results are in the validation folder
(BEAGLE_PRIVATE, see internal/testfix).

- brd-auto-bga-180, brd-auto-bga-180b (validation): Eagle's BGA router
  (AUTO BGA) on its 180-ball bga example; brd-bgastudy-8-checker: on an
  8x8 grid with every other ball connected (tools/bgastudy.py). Eagle picks other
  channels where several are as short (on the checkerboard Beagle's order
  leaves one ball with no way out, so it routes none, all or nothing): no
  fixed order of diagonals, ways out and balls (one ball at a time,
  shortest first, also ordered by the direction from the grid's centre)
  gets more than 39 of the 51 top-layer escapes in the 4x4, 5x5, 8x8 ring
  and checker cases right. Eagle's search is something else.
- brd-bga180-ripup (validation): RIPUP; on the bga example: the airwire
  trees of a few signals differ (Eagle's internal node order).

- brd-move-ctrl-wire-arc, brd-move-ctrl-wire-arcs, brd-move-ctrl-arc,
  research-move-ctrl-pos: MOVE with Ctrl bending a board wire (or arc)
  through a point. Eagle's board curves come out up to 0.08 degrees off
  the arc through the point (-106.332363 for the exact -106.260205), the
  error changing with the wire's position and width; in a schematic they
  are exact (sch-move-ctrl-* pass). Beagle draws the exact arc.

- research-qtie-h-r2, research-qtie-h-swap: QROUTEAIRWIRE
  round a via exactly on a horizontal airwire, in both directions. Eagle
  passes on the other side from Beagle's in both (above where Beagle goes
  below, and the other way round), and its way is three segments, 45
  degrees off each pad and straight across, where Beagle's quick router
  lays four; the walkaround's way is not what Beagle keeps there.

- research-qroute-e, research-qroute-e2 (validation): QROUTEAIRWIRE from
  an IC's pad to a pad on the bottom of the board, whole and after a route
  that stopped short. Eagle routes on layer 16 from the pad (not the
  track's end) along other corners than Beagle's quick router (which goes on
  layer 1 with a via); the quick router's geometry is still open.
