package main

import (
	"strings"
	"testing"
)

func TestProgressDoesNotFloodOrPrintTwice(t *testing.T) {
	for _, total := range []int{1, 3, 10, 513, 8192} {
		var b strings.Builder
		s := stageProgress{&b, "rows", total, 1}
		for i := 0; i <= total; i++ {
			s.advance(i)
			s.advance(i)
		}
		if n := strings.Count(b.String(), "\n"); n != min(total, 10) || strings.Count(b.String(), "100%") != 1 {
			t.Fatalf("unexpected progress: %s", b.String())
		}
	}
	var off stageProgress
	off.advance(80)
}
