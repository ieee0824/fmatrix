//go:build !purego && !armprobe

package trittail

import (
	"golang.org/x/sys/cpu"
	"slices"
	"testing"
)

func TestOneARM64(t *testing.T) {
	for k := 1; k <= 127; k++ {
		const m = 19
		a, b := samples(m, k)
		p, e := PackDirect(a, m, k, 2048)
		if e != nil {
			t.Fatal(e)
		}
		dst := make([]int32, m)
		want := expectOne(a, b[:k], m, k)
		var tail [64]int8
		prepareOne(b[:k], p.groups, &tail)
		oneWide(&dst[0], &p.data[0], &b[0], &tail[0], m, p.groups)
		if !slices.Equal(dst, want) {
			t.Fatal("wide", k, dst, want)
		}
		if cpu.ARM64.HasASIMDDP {
			oneDot(&dst[0], &p.data[0], &b[0], &tail[0], m, p.groups)
			if !slices.Equal(dst, want) {
				t.Fatal("dot", k, dst, want)
			}
		}
	}
}
