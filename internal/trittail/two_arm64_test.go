//go:build !purego && !armprobe

package trittail

import (
	"golang.org/x/sys/cpu"
	"slices"
	"testing"
)

func TestTwoARM64(t *testing.T) {
	const m = 47
	for k := 1; k <= 127; k++ {
		a, b := samples(m, k)
		for i := range 2 * k {
			b[i] = int8(149*i - 128)
		}
		p, e := PackDirect(a, m, k, 2048)
		if e != nil {
			t.Fatal(e)
		}
		want, d := make([]int32, 2*m), make([]int32, 2*m)
		twoScalar(want, p.data, b[:2*k], m, k)
		var tail [128]int8
		prepareTwo(b[:2*k], p.groups, &tail)
		twoWide(&d[0], &p.data[0], &b[0], &tail[0], m, p.groups)
		if !slices.Equal(want, d) {
			t.Fatal("wide", k, d, want)
		}
		if cpu.ARM64.HasASIMDDP {
			twoDot(&d[0], &p.data[0], &b[0], &tail[0], m, p.groups)
			if !slices.Equal(want, d) {
				t.Fatal("dot", k)
			}
		}
	}
}
