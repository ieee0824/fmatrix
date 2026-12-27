//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Independent of the vote rule: for tiny inputs try every scalar table
// with both possible bases, reconstruct all cells, then count corrections.
func bruteRagged(bitsIn, m, b, price int) axisFit {
	best := axisFit{score: radixInfinity.units}
	for _, inner := range []bool{false, true} {
		n := (m + b - 1) / b
		if inner {
			n = b
		}
		for base := 0; base < 2; base++ {
			for pattern := 0; pattern < 1<<n; pattern++ {
				pred := 0
				for i := range m {
					j := i / b
					if inner {
						j = i % b
					}
					pred |= ((pattern >> j) & 1) << i
				}
				errors := bits.OnesCount(uint(pred ^ bitsIn))
				ids := bits.OnesCount(uint(pattern))
				if base == 1 {
					ids = 1 + n - ids
				}
				score := ids + errors*price
				if score < best.score || score == best.score && errors < best.errors {
					best = axisFit{score, errors, base != 0, inner}
				}
			}
		}
	}
	return best
}

func TestRaggedTables(t *testing.T) {
	tested := 0
	for m := 3; m <= 10; m++ {
		x := make([]int8, m)
		for mask := 0; mask < 1<<m; mask++ {
			for i := range m {
				x[i] = int8(mask >> i & 1)
			}
			for _, c := range []int{3, 11} {
				v, _, _ := axisInput(x, m, 1, c)
				u := newRagged(v)
				for b := 2; b < m; b++ {
					shape := shapeForWidth(m, b)
					want := bruteRagged(mask, m, b, c)
					got := u.fitBudget(shape, 0, 1<<28)
					if got != want || u.raw(shape, 0, nil) != want {
						t.Fatal(m, mask, b, c, got, u.raw(shape, 0, nil), want)
					}
					tested++
				}
				if a, b := u.solveAll(1<<28, true), u.solveAll(1<<28, false); a != b {
					t.Fatal(m, mask, a, b)
				}
			}
		}
	}
	t.Log("tables", tested)
}

func TestRaggedBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(731, 2226))
	shapes := []int{3, 5, 7, 11, 17, 23, 31, 32, 33, 47, 54, 59, 64, 65, 79, 97, 127, 131, 151, 191, 257}
	for trial := range 210 {
		m := shapes[trial%len(shapes)]
		k := 1 + rng.IntN(9)
		x := make([]int8, m*k)
		for j := range k {
			q := 2 + rng.IntN(m-2)
			mode := rng.IntN(6)
			mask := rng.Uint32()
			for i := range m {
				z := i / q
				if mode%2 == 1 {
					z = i % q
				}
				bit := int8(mask >> (z % 32) & 1)
				if mode < 2 && rng.IntN(4) == 0 {
					bit ^= 1
				}
				if mode == 2 && j > 0 {
					bit = x[i*k]
				}
				if mode == 3 && j > 0 {
					bit = 1 - x[i*k]
				}
				x[i*k+j] = bit
			}
		}
		for _, c := range []int{3, 11} {
			v, _, _ := axisInput(x, m, k, c)
			u := newRagged(v)
			want := u.solveAll(1<<28, false)
			if got := u.solveAll(1<<28, true); got != want {
				t.Fatal("winner", trial, c, want, got)
			}
			if u.solveAll(want.score, true).q != 0 || u.solveAll(want.score+1, true) != want {
				t.Fatal("threshold", trial, c)
			}
			if a := v.solve(1<<28, false); a.better(want) {
				t.Fatal("lost factor", trial, c, want, a)
			}
			for b := 2; b < m; b++ {
				s := shapeForWidth(m, b)
				for j := range k {
					raw := u.raw(s, j, nil)
					if f := u.fitBudget(s, j, 1<<28); f != raw {
						t.Fatal("fit", trial, b, c, j, f, raw)
					}
					w := u.ones[j]
					hi, lo := u.hist(j, s.a, b, ^uint32(0)/uint32(b)+1)
					a := s.tally(hi, false).fit(c, 2*w > m, false)
					z := s.tally(lo, true).fit(c, 2*w > m, true)
					if a.score < s.outerBound(w, c) || z.score < s.innerBound(w, (u.lag(j, b)+1)/2, c) {
						t.Fatal("unsafe floor", trial, b, c, j, a, z, w)
					}
				}
			}
			for _, mode := range []AxisMode{AxisMin, AxisMinGo, AxisWork} {
				if (mode == AxisWork) != (c == 11) {
					continue
				}
				p := &RaggedPlan{m: m, k: k, data: u.encodeRagged(x, want, mode)}
				if p.Bytes()+4*p.WorkLen4()+(c-3)*p.Corrections() != want.score {
					t.Fatal("charge", want)
				}
				expectColumnProduct(t, p, m, k, p.data, x)
				plan, err := PackRagged(x, m, k, mode)
				if err != nil {
					t.Fatal("pack", err)
				}
				expectColumnProduct(t, plan, m, k, plan.data, x)
			}
		}
	}
}

func TestRaggedEnd(t *testing.T) {
	const m, k = 65535, 128
	x := make([]int8, m*k)
	for _, test := range []struct {
		name              string
		width, left, work int
	}{
		{"last", 217, 652, 4160}, {"swap", 217, 716, 4160}, {"alternate", 88, 6469, 6664},
	} {
		for i := range m {
			for j := range k {
				var v int8
				switch test.name {
				case "last":
					if i == m-1 {
						v = 1
					}
				case "swap":
					if (i == m-1) == (j >= k/2) {
						v = 1
					}
				case "alternate":
					v = int8(i & 1)
				}
				x[i*k+j] = v
			}
		}
		for _, mode := range []AxisMode{AxisMin, AxisWork} {
			p, err := PackRagged(x, m, k, mode)
			if err != nil {
				t.Fatal(err)
			}
			if p.Span() != test.width || p.Bytes() != test.left || p.WorkLen4()*4 != test.work || p.Corrections() != 0 {
				t.Fatal(test.name, mode, p.Span(), p.Bytes(), 4*p.WorkLen4(), p.Corrections())
			}
			expectColumnProduct(t, p, m, k, p.data, x)
		}
	}
}

func TestRaggedShape(t *testing.T) {
	for _, m := range []int{1, 2, 3, 11, 239} {
		x := make([]int8, m)
		p, e := PackRagged(x, m, 1, AxisMin)
		if e != nil || p.Encoded() || p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal(m, e)
		}
		expectColumnProduct(t, p, m, 1, nil, x)
	}
	if _, e := PackRagged([]int8{-1}, 1, 1, AxisMin); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := PackRagged(nil, 65536, 1, AxisMin); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := PackRagged([]int8{0}, 1, 1, 0); e != ErrShape {
		t.Fatal(e)
	}
	var p *RaggedPlan
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
