//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"
)

// Put both ends of each operand directly next to inaccessible pages in
// separate runs. 91 rows still fit the minimum 4 KiB packed-data page.
func TestCoverGuard(t *testing.T) {
	code, right, out, work := mmPage(t), mmPage(t), mmPage(t), mmPage(t)
	const k = 128
	for m := 18; m <= 91; m++ {
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8((i*7+i/128)%3) - 1
		}
		p, err := PackCover(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		if p.fallback != nil {
			continue
		}
		orig := slices.Clone(p.data)
		for _, last := range []bool{false, true} {
			p.data = mmEdge[int8](code, len(orig), last)
			copy(p.data, orig)
			for _, n := range []int{1, 2, 4} {
				b := mmEdge[int8](right, n*k, last)
				for i := range b {
					b[i] = int8(i*31 - 128)
				}
				c := mmEdge[int32](out, m*n, last)
				var scratch []int8
				if width := p.WorkLen(n); width > 0 {
					scratch = mmEdge[int8](work, width, last)
				}
				if err := p.Mul(c, b, n, scratch); err != nil || !slices.Equal(p.data, orig) {
					t.Fatal(m, n, err)
				}
				for i, z := range c {
					var want int32
					for j := range k {
						want += int32(a[(i/n)*k+j]) * int32(b[j*n+i%n])
					}
					if z != want {
						t.Fatal(m, n, i, z, want)
					}
				}
			}
		}
	}
}
