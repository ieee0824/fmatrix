package mixedrank

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkGrouped(t *testing.T, raw []int64, d Shape, mask []bool) (int, int) {
	t.Helper()
	x := Split{ByRow: mask}
	a := Project(raw)
	f, s, err := Compile(a, d, x)
	if err != nil {
		t.Fatal(err)
	}
	group := f.Grouped()
	if group.Multiplies() > f.Sparse().Multiplies() || group.Additions() > s.Additions || group.RetainedBytes() == 0 {
		t.Fatal("field group", s, group.Multiplies())
	}
	checkField(t, group, d, a)

	p, z, err := CompileLifted(raw, d, x)
	if err != nil {
		t.Fatal(err)
	}
	q := p.Grouped()
	if q.Multiplies() > p.Sparse().Multiplies() || q.Multiplies() < group.Multiplies() || q.Additions() > z.Additions || q.RetainedBytes() == 0 {
		t.Fatal("lift group", z, q.Multiplies())
	}
	for _, n := range []int{1, 4} {
		x, y := make([]int64, d.Cols*n), make([]int64, d.Rows*n)
		r := make([]int64, len(y))
		w := make([]int64, q.WorkLen())
		for i := range w {
			w[i] = -12
		}
		for i := range x {
			x[i] = int64(i+1) * 0x5df8742ebec70a81
		}
		for i := range y {
			y[i] = -247
		}
		if p.Mul(r, x, n, w) != nil || q.Mul(y, x, n, w) != nil || !slices.Equal(r, y) {
			t.Fatal("group mismatch", d, raw, mask, n, r, y)
		}
		if q.Merged() != 0 && len(raw) <= 80 {
			if a := testing.AllocsPerRun(3, func() {
				if q.Mul(y, x, n, w) != nil {
					panic("workspace")
				}
			}); a != 0 {
				t.Fatal(a)
			}
		}
	}
	return group.Multiplies(), q.Multiplies()
}

func TestMergeDirections(t *testing.T) {
	for i, c := range [][]int64{{1, 2, 3, -4}, {2, 1, 4, -6}, {1, 32760, -32000, -1}} {
		// Independent u, v followed by four multiples of u+v.
		a := []int64{1, 0, c[0], c[1], c[2], c[3], 0, 1, c[0], c[1], c[2], c[3]}
		target := 9
		if i == 1 {
			target++
		} // the first group would require a ratio 1/2
		for _, row := range []bool{true, false} {
			d, raw := Shape{2, 6, 2, 1}, a
			mask := make([]bool, 6)
			if row {
				for j := range mask {
					mask[j] = true
				}
			} else {
				d = Shape{6, 2, 1, 2}
				raw = make([]int64, len(a))
				for j, v := range a {
					raw[2*(j%6)+j/6] = v
				}
			}
			if field, lift := checkGrouped(t, raw, d, mask); field != 9 || lift != target {
				t.Fatal(row, field, lift, target)
			}
		}
	}
}

func TestGroupedShapes(t *testing.T) {
	rng := rand.New(rand.NewPCG(117, 20261230))
	count := 0
	for rep := range 600 {
		h, w := 2+rng.IntN(4), 2+rng.IntN(4)
		m, k := h*(rng.IntN(7)+1), w*(rng.IntN(7)+1)
		d := Shape{m, k, h, w}
		a := make([]int64, m*k)
		for j := range a {
			switch rep % 5 {
			case 0:
				a[j] = int64(rng.IntN(2))
			case 1:
				a[j] = int64(rng.IntN(3) - 1)
			case 2:
				a[j] = int64(rng.Uint64())
			case 3:
				a[j] = int64((j/k + 1) * (1 + j%k))
			}
		}

		mask := make([]bool, (m/h)*(k/w))
		for j := range mask {
			mask[j] = rng.IntN(2) == 1
		}
		if rep%5 == 4 && k/w >= 4 {
			// The first row of blocks shares two pivots, with random signs
			// and followers. Other column blocks also add to these outputs.
			for j := range k / w {
				mask[j] = j < 4 || rng.IntN(2) == 1
				for q := range w {
					switch j {
					case 0:
						a[q] = 1
					case 1:
						a[k+w+q] = 1
					default:
						z := int64(j - 1)
						if q%2 == 0 {
							z = -z
						}
						a[j*w+q], a[k+j*w+q] = z, -z
					}
				}
			}
			for j := h * k; j < len(a); j++ {
				a[j] = int64(rng.IntN(4))
			}
		}
		price, _ := checkGrouped(t, a, d, mask)
		original, _, _ := Compile(Project(a), d, Split{ByRow: mask})
		if price < original.Sparse().Multiplies() {
			count++
		}
	}
	if count == 0 {
		t.Fatal("merge cases")
	}
	t.Log("field improvements", count)
}
