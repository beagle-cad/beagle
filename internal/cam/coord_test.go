package cam

import "testing"

func TestFileCoord(t *testing.T) {
	for _, c := range []struct {
		v    float64
		dec  int
		want int64
	}{
		{5.842, 3, 5842}, {-25.59, 3, -25590}, {0.0001, 4, 1}, {-0.0001, 4, -1}, {12.7, 4, 127000}, {23.1776, 3, 23178},
	} {
		if got := fileCoord(c.v, c.dec); got != c.want {
			t.Errorf("fileCoord(%v, %d) = %d, want %d", c.v, c.dec, got, c.want)
		}
	}
}
