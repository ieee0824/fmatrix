//go:build !purego

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func groupedInput(m, k int, shuffle bool) ([]int8, []byte) {
	r := rand.New(rand.NewPCG(182712, uint64(k)))
	perm := r.Perm(k)
	a := make([]int8, m*k)
	var cols []byte
	for i := range m {
		for start := 0; start < k; start += 16 {
			count := min(16, k-start)
			for _, j := range r.Perm(count)[:min(6, count)] {
				col := start + j
				if shuffle {
					col = perm[col]
				}
				a[i*k+col] = 1
			}
		}
		for j, v := range a[i*k : (i+1)*k] {
			if v == 1 {
				cols = append(cols, byte(j))
			}
		}
	}
	return a, cols
}

func TestTiledRightTables(t *testing.T) {
	for rest := range 32 {
		m := 256 + rest
		for _, k := range []int{16, 63, 128} {
			a, cols := groupedInput(m, k, k > 16)
			b := make([]int8, 4*k)
			for layout := Overlap; layout <= Narrow; layout++ {
				p, stats, err := PackTiled(cols, m, k, len(cols)/m, layout)
				if err != nil || stats.Kind == "direct" {
					t.Fatal(k, m, layout, err, stats)
				}
				for run := range 2 {
					for j := range b {
						b[j] = int8(j*71 + run)
						if run == 0 {
							b[j] = -128
						}
					}
					check(t, p, b, reference(a, b, m, k))
				}
				dst, work := make([]int32, 4*m), make([]uint32, p.WorkLen4())
				if testing.AllocsPerRun(3, func() {
					if p.Mul4(dst, b, work) != nil {
						panic("multiply")
					}
				}) != 0 {
					t.Fatal("allocated")
				}
			}
		}
	}
}

func TestTiledLimits(t *testing.T) {
	if _, _, err := PackTiled(nil, 1, 2, 0, Narrow+1); err != ErrShape {
		t.Fatal(err)
	}
	for _, m := range []int{1, 16, 31, 32, 33, 63, 64, 65} {
		cols := make([]byte, m*256)
		for j := range cols {
			cols[j] = byte(j)
		}
		b := make([]int8, 1024)
		for j := range b {
			b[j] = -128
		}
		for layout := Overlap; layout <= Narrow; layout++ {
			p, _, err := PackTiled(cols, m, 256, 256, layout)
			if err != nil {
				t.Fatal(err)
			}
			dst := make([]int32, m*4)
			if err := p.Mul4(dst, b, make([]uint32, p.WorkLen4())); err != nil || slices.Min(dst) != -32768 || slices.Max(dst) != -32768 {
				t.Fatal(m, layout, err)
			}
		}
	}
}
