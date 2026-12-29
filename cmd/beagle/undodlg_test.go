package main

import (
	"testing"
	"time"
)

func TestUndoAgo(t *testing.T) {
	for s, want := range map[int]string{14: "14s", 78: "78s", 140: "2m", 7199: "119m", 7200: "2h"} {
		if got := ago(time.Duration(s) * time.Second); got != want {
			t.Errorf("ago(%ds) = %q, want %q", s, got, want)
		}
	}
}
