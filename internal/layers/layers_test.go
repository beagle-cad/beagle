package layers

import "testing"

func TestBoardDrawOrder(t *testing.T) {
	got := BoardDrawOrder([]int{1, 16, 17, 18, 19, 20, 21, 41, 42, 2})
	pos := map[int]int{}
	for i, n := range got {
		pos[n] = i
	}
	t.Logf("order %v", got)
	if !(pos[16] < pos[2] && pos[2] < pos[1]) {
		t.Errorf("copper order wrong: %v", got)
	}
	if !(pos[42] < pos[1]) {
		t.Errorf("bottom restrict must be drawn before top copper: %v", got)
	}
	if !(pos[1] < pos[41]) {
		t.Errorf("top restrict must be drawn after top copper: %v", got)
	}
}
