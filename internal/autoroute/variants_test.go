package autoroute

import (
	"fmt"
	"strconv"
	"testing"
)

// The variants of each effort, with and without Auto grid selection and
// TopRouter, as Eagle 9.6.1 writes them to its job files (grid in mil,
// preferred directions of the outer layers).
func TestEagleVariants(t *testing.T) {
	low := "25:|- 25:-| 12.5:|- 12.5:-|"
	med := "25:|- 25:-| 25:** 12.5:|- 12.5:-| 12.5:** 6.25:|- 6.25:-| 6.25:**"
	high := "25:|- 25:-| 25:** 25:|* 25:-* 25:*| 25:*- 12.5:|- 12.5:-| 12.5:** 12.5:|* 12.5:-* 12.5:*| 12.5:*- " +
		"6.25:|- 6.25:-| 6.25:** 6.25:|* 6.25:-* 6.25:*| 6.25:*-"
	for _, c := range []struct {
		effort    int
		top, auto bool
		want      string
	}{
		{0, false, true, low}, {0, true, true, "5:** " + low}, {0, false, false, "0:|- 0:-|"},
		{1, false, true, med}, {1, true, true, "5:** " + med}, {1, false, false, "0:|- 0:-| 0:**"},
		{2, false, true, high}, {2, true, true, "5:** " + high},
		{2, false, false, "0:|- 0:-| 0:** 0:|* 0:-* 0:*| 0:*-"},
	} {
		p := DefaultParams().WithDefaults()
		p.Set("Default", "Efforts", strconv.Itoa(c.effort))
		p.Set("Default", "TopRouterVariant", map[bool]string{true: "1", false: "0"}[c.top])
		p.Set("Default", "AutoGrid", map[bool]string{true: "1", false: "0"}[c.auto])
		got := ""
		for i, s := range EagleVariants(p) {
			if i > 0 {
				got += " "
			}
			got += fmt.Sprintf("%s:%s", strconv.FormatFloat(roundTo(s.GridMM/0.0254, 4), 'f', -1, 64), s.OuterDirs)
		}
		if got != c.want {
			t.Errorf("effort %d, TopRouter %v, auto grid %v:\n got  %s\n want %s", c.effort, c.top, c.auto, got, c.want)
		}
	}
}

func roundTo(v float64, n int) float64 {
	m := 1.0
	for i := 0; i < n; i++ {
		m *= 10
	}
	return float64(int64(v*m+0.5)) / m
}
