package mixedrank

import (
	"math/rand/v2"
	"testing"
)

// Use cross-products, without normalization, to discard zero vectors
// and find distinct directions. Try every remaining pivot subset.
func oracleGroup(v [][]int, dim int) (int, int, int) {
	var dirs [][]int
	copies := 0
	for _, x := range v {
		h := 0
		for h < dim && x[h] == 0 {
			h++
		}
		if h == dim {
			continue
		}
		found := false
		for _, y := range dirs {
			if y[h] == 0 {
				continue
			}
			ok := true
			for i := range x {
				if (int64(x[i])*int64(y[h])-int64(y[i])*int64(x[h]))%Prime != 0 {
					ok = false
					break
				}
			}
			if ok {
				found = true
				break
			}
		}
		if found {
			copies++
		} else {
			dirs = append(dirs, x)
		}
	}
	r, p, q := oracleBundle(dirs, dim)
	return r, p, q + copies
}

func TestGroupCut(t *testing.T) {
	if _, _, err := GroupCut([]uint16{Prime}, Shape{1, 1, 1, 1}); err != ErrShape {
		t.Fatal(err)
	}
	dims := []Shape{{4, 6, 2, 2}, {6, 8, 3, 2}, {4, 8, 2, 2}, {3, 6, 3, 1}, {8, 4, 1, 4}, {8, 2, 2, 1}, {6, 12, 3, 3}, {3, 14, 3, 2}, {12, 3, 2, 3}}
	rng := rand.New(rand.NewPCG(20261230, 118))
	total, hits, low2, merged := 0, 0, 0, 0
	for rep := range 660 {
		d := dims[rep%len(dims)]
		a := make([]uint16, d.Rows*d.Cols)
		for j := range a {
			a[j] = uint16(rng.IntN([]int{1, 2, 3, 4, 3, Prime, 7}[rep%7]))
		}
		if rep%7 == 4 || rep%7 == 5 {
			for j := range a {
				a[j] = 1 + a[j]%(Prime-1)
			}
		}
		if rep%3 == 0 && d.Rows == 3 {
			for i := range d.Rows {
				for j := range d.Width {
					a[(i+1)*d.Cols-1-j] = mult(2, a[i*d.Cols+j])
				}
			}
		}
		split, z, err := GroupCut(a, d)
		if err != nil {
			t.Fatal(err, d)
		}
		p, _, err := Compile(a, d, split)
		if err != nil {
			t.Fatal(err)
		}
		q := p.Grouped()
		best := len(a) + 1
		for mask := 0; mask < 1<<len(split.ByRow); mask++ {
			_, _, cost := oracleApply(a, d, maskAt(len(split.ByRow), mask), oracleGroup)
			best = min(best, cost)
			total++
		}
		if z.Attained != (z.Floor == best) || z.Lower > best || z.Lower < z.Floor || !z.Attained && z.Lower == z.Floor ||
			q.Multiplies() < best || z.Attained && q.Multiplies() != best {
			t.Fatal(rep, d, z, best, split, q.Multiplies(), a)
		}
		if z.Attained {
			hits++
		}
		if d.Width <= 2 && d.Height <= 2 {
			low2++
			if !z.Attained {
				t.Fatal("rank at most two", d, z, a)
			}
		}
		if q.Merged() > 0 {
			merged++
		}
	}
	t.Log("masks", total, "attained", hits, "rank two or lower by dimension", low2, "at least one merge", merged)
}

// Deterministic residual and clause cases. Each integer in an expected
// set denotes the mask whose block choices encode that integer.
func TestResidualExamples(t *testing.T) {
	for _, tc := range []struct {
		d     Shape
		a     string
		floor int
		q, p  []int
	}{
		{Shape{4, 2, 1, 2}, "11111001", 5, []int{12}, []int{12}},
		{Shape{4, 3, 1, 3}, "110120100100", 6, []int{15}, []int{15}},
		{Shape{5, 3, 1, 3}, "111123110101011", 12, []int{28, 29, 30, 31}, []int{28, 29, 30, 31}},
		{Shape{3, 5, 3, 1}, "100110101000101", 7, []int{0}, []int{0}},
		{Shape{4, 3, 1, 3}, "110110120130", 6, nil, nil},
		{Shape{2, 4, 2, 2}, "01011000", 5, []int{3}, nil},
		{Shape{2, 4, 2, 2}, "01010010", 5, []int{3}, nil},
		{Shape{2, 8, 2, 2}, "1111110111213101", 11, []int{15}, nil},
		{Shape{2, 8, 2, 2}, "1111111111112121", 11, []int{15}, nil},
		{Shape{2, 6, 2, 2}, "111101010011", 9, []int{5}, []int{5}},
		{Shape{3, 3, 1, 3}, "000101101", 4, []int{0, 1, 6, 7}, []int{1, 6, 7}},
	} {
		a := make([]uint16, len(tc.a))
		for i, x := range tc.a {
			a[i] = uint16(x - '0')
		}
		z, err := Attain(a, tc.d)
		if err != nil || z.Lower != tc.floor {
			t.Fatal(tc, z, err)
		}
		for i, want := range [][]int{tc.q, tc.p} {
			hit := func(x int) bool {
				for _, m := range want {
					if m == x {
						return true
					}
				}
				return false
			}
			got := [][]bool{z.Sparse, z.Dense}[i]
			mask := 0
			for j, on := range got {
				if on {
					mask |= 1 << j
				}
			}
			if (got == nil) != (want == nil) || got != nil && !hit(mask) {
				t.Fatal("residual", tc, z)
			}
			for j := range 1 << len(z.Plain) {
				_, p, q := oracleCosts(a, tc.d, maskAt(len(z.Plain), j))
				if ([]int{q, p}[i] == z.Lower) != hit(j) {
					t.Fatal("witness", tc, j, p, q)
				}
			}
		}
	}
}
