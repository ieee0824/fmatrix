//go:build !purego

package tritcarry

import "testing"

func TestWidePrefixNEON(t *testing.T) {
	const m, k = 20, 256
	for off := 1; off <= 16; off++ {
		in, out := make([]int8, off+m*k), make([]int8, off+m*k/5+1)
		out[off-1], out[len(out)-1] = 83, -67
		a, dst := in[off:], out[off:len(out)-1]
		checkWidePrefix(t, dst, a, m, k)
		if out[off-1] != 83 || out[len(out)-1] != -67 {
			t.Fatal("guard", off)
		}
		if testing.AllocsPerRun(3, func() {
			if used, ok := packFiveBlocks(dst, a, m, k); !used || !ok {
				panic("NEON")
			}
		}) != 0 {
			t.Fatal("heap allocation")
		}
	}
}
