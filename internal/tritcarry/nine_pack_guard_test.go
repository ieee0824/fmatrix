//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"
)

func TestNinePackGuard(t *testing.T) {
	const m, k = 18, 128
	src, out := mmPage(t), mmPage(t)
	for _, last := range []bool{false, true} {
		x, y := mmEdge[int8](src, m*k, last), mmEdge[int8](out, 4*k, last)
		for i := range x {
			x[i] = int8((i+i/k)%3) - 1
		}
		want := make([]int8, len(y))
		if !packNineGo(want, x, m, k) || !packNine(y, x, m, k) || !slices.Equal(y, want) {
			t.Fatal(last)
		}
	}
}
