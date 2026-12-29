package mixedrank

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Compute the marks of a specific assignment with an independent
// elimination, separately for each cell. Equality of rank detects
// span membership. A cross-product detects a repeated direction.
func oracleMark(a []uint16, d Shape, mask []bool, k int) bool {
	i, j := k/d.Cols, k%d.Cols
	n := d.Cols / d.Width
	row := mask[i/d.Height*n+j/d.Width]
	pos, dim, step := i%d.Height, d.Height, d.Cols
	stop := j / d.Width
	if !row {
		pos, dim, step = j%d.Width, d.Width, 1
		stop = i / d.Height
	}
	vec := func(off int) []int {
		at := k - pos*step
		if row {
			at -= off * d.Width
		} else {
			at -= off * d.Height * d.Cols
		}
		v := make([]int, dim)
		for z := range v {
			v[z] = int(a[at+z*step])
		}
		return v
	}
	v := vec(0)
	at := 0
	for at < len(v) && v[at] == 0 {
		at++
	}
	if at == len(v) {
		return true
	}
	if pos == 0 {
		return false
	}
	var prev [][]int
	for h := 1; h <= stop; h++ {
		r, c := i/d.Height, j/d.Width
		if row {
			c -= h
		} else {
			r -= h
		}
		if mask[r*n+c] != row {
			continue
		}
		w := vec(h)
		if pos == 1 {
			if w[at] == 0 {
				continue
			}
			match := true
			for q, x := range w {
				if (int64(x)*int64(v[at])-int64(w[at])*int64(v[q]))%Prime != 0 {
					match = false
					break
				}
			}
			if match {
				return true
			}
		} else {
			prev = append(prev, w)
		}
	}
	if pos == 1 {
		return false
	}
	var original [][]int
	for _, w := range prev {
		original = append(original, slices.Clone(w))
	}
	return rankOf(prev) == rankOf(append(original, v))
}

func TestScreen(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261230, 122))
	if _, err := Screen(nil, Shape{}, 24, rng); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := Screen([]int64{1}, Shape{1, 1, 1, 1}, 1, rng); err != ErrOptions {
		t.Fatal(err)
	}
	if _, err := Screen([]int64{1}, Shape{1, 1, 1, 1}, 24, nil); err != ErrOptions {
		t.Fatal(err)
	}
	if ok, err := Screen([]int64{1}, Shape{1, 1, 1, 1}, 24, rng); ok || err != nil {
		t.Fatal(err, ok)
	}
	if ok, err := Screen([]int64{Prime}, Shape{1, 1, 1, 1}, 24, rng); !ok || err != nil {
		t.Fatal(err, ok)
	}

	trap := []int64{2, 2, 2, 1, 2, 1, 2, 1, 2, 2, 1, 1, 1, 1, 1, 1}
	p := newProbe(trap, Shape{4, 4, 2, 2})
	// A row hit and column hit from different blocks both need
	// the top-left block. One activation of each cannot coexist.
	if !p.mark(6, true, -1) || !p.mark(9, false, -1) || p.twoMarks(2, func(i int) int { return 6 + 3*i }) || !p.twoMarks(2, func(i int) int { return 6 }) {
		t.Fatal("conflict or repeated draw")
	}
	bound := math.Pow(.75, 24) + 24*.25*math.Pow(.75, 23)
	if bound >= 0.009031 {
		t.Fatal(bound)
	}
}
func TestScreenOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(122, 20261230))
	total, pairs, blocked := 0, 0, 0
	for _, d := range []Shape{{4, 6, 2, 2}, {6, 4, 3, 2}, {8, 6, 4, 2}, {3, 6, 1, 2}, {3, 3, 1, 1}, {6, 3, 2, 1}, {6, 9, 3, 3}, {3, 15, 3, 3}, {15, 3, 3, 3}} {
		for rep := range 21 {
			raw := make([]int64, d.Rows*d.Cols)
			for j := range raw {
				switch rep % 7 {
				case 0:
					raw[j] = int64(rng.Uint64())
				case 1:
					raw[j] = int64(rng.IntN(2))
				case 2:
					raw[j] = int64(j%7-3) * Prime
				case 3:
					raw[j] = int64(rng.IntN(5) - 2)
				case 4:
					raw[j] = int64(j/d.Cols+1) * int64(j%d.Cols+1)
				case 5:
					raw[j] = int64(j/d.Cols + j%d.Cols)
				case 6:
					raw[j] = int64(rng.IntN(3) + 1)
				}
			}
			a := Project(raw)
			probe := newProbe(raw, d)
			n := len(raw)
			possible := make([]bool, n*n)
			for b := range 1 << (probe.nr * probe.nc) {
				mask := maskAt(probe.nr*probe.nc, b)
				var marked []int
				for j := range raw {
					if oracleMark(a, d, mask, j) {
						marked = append(marked, j)
					}
				}
				_, _, q := oracleApply(a, d, mask, oracleGroup)
				if q+len(marked) < n {
					t.Fatal("unsafe bound", d, raw, mask, q, marked)
				}
				for _, x := range marked {
					for _, y := range marked {
						possible[x*n+y] = true
					}
				}
				total++
			}
			for x := range n {
				for y := 0; y <= x; y++ {
					hit := probe.twoMarks(2, func(i int) int {
						if i == 0 {
							return x
						}
						return y
					})
					if hit != possible[x*n+y] {
						t.Fatal("compatibility", d, raw, x, y, hit)
					}
					if !hit && possible[x*n+x] && possible[y*n+y] {
						blocked++
					}
					pairs++
				}
			}
		}
	}
	t.Log("assignments", total, "draw pairs", pairs, "conflicts", blocked)
}
