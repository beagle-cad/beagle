package editor

import "testing"

// A bus range beyond Eagle's indices (0..511) is not expanded.
func TestBusRangeLimit(t *testing.T) {
	if got := busMembers("D[0..7]"); len(got) != 8 || got[7] != "D7" {
		t.Errorf("D[0..7]: %v", got)
	}
	if got := busMembers("D[7..0],CLK"); len(got) != 9 || got[0] != "D7" || got[8] != "CLK" {
		t.Errorf("D[7..0],CLK: %v", got)
	}
	if got := busMembers("A[0..511]"); len(got) != 512 {
		t.Errorf("A[0..511]: %d members", len(got))
	}
	for _, n := range []string{"D[0..512]", "D[00..73333333]", "D[99999999999999999999..3]"} {
		if got := busMembers(n); len(got) != 1 {
			t.Errorf("%s: %d members", n, len(got))
		}
	}
}
