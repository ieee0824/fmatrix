//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// A literal scan of all masks implements colex without binomial ranks or
// the production iterator. It also checks the semantic meaning of a row.
func colexReference(n, a int, b []int8) ([]int32, []uint32) {
	m := colexBinomial(n, a)
	y := make([]int32, 0, 4*m)
	masks := make([]uint32, 0, m)
	for z := range uint32(1) << n {
		if bits.OnesCount32(z) != a {
			continue
		}
		masks = append(masks, z)
		var row [4]int32
		for s := z; s != 0; s &= s - 1 {
			col := 4 * bits.TrailingZeros32(s)
			for j := range 4 {
				row[j] += int32(b[col+j])
			}
		}
		y = append(y, row[:]...)
	}
	return y, masks
}

func colexCheckOps(t *testing.T, p *ColexPlan, masks []uint32) {
	t.Helper()
	a, n, q := p.a, p.n, p.n-p.a
	if p.mode >= ColexLookup {
		return
	}
	levels := make([]byte, p.m)
	at, deep := 1, 0
	var used [1024]bool
	unique := 0
	scatter := p.mode == ColexStar || p.mode == ColexTree
	for _, op := range p.ops {
		count, id := int(op.code>>10), int(op.code&1023)
		if len(p.diffs) > 0 {
			id = int(p.diffs[id])
		}
		if !used[id] {
			unique++
			used[id] = true
		}
		if scatter {
			at = count
			count = 1
		} else if int(op.from)+count > at {
			t.Fatal("overlap", op, at)
		}
		if count == 0 {
			t.Fatal("zero-length run")
		}
		for i := range count {
			prev, dest := int(op.from)+i, at+i
			if prev != 0 && levels[prev] == 0 || dest == 0 || levels[dest] != 0 || masks[prev]&(1<<(id&31)) == 0 ||
				masks[prev]^(1<<(id>>5)|1<<(id&31)) != masks[dest] {
				t.Fatal("not an exchange", p.mode, prev, dest, op, id)
			}
			levels[dest] = levels[prev] + 1
			deep = max(deep, int(levels[dest]))
		}
		at += count
	}
	if slices.Contains(levels[1:], 0) || (!scatter && (at != p.m || len(p.ops) != a*q)) {
		t.Fatal("missing or repeated rows")
	}
	if len(p.diffs) > 0 && unique != len(p.diffs) {
		t.Fatal("unused difference")
	}
	want, e := 0, n-1
	switch p.mode {
	case ColexStar:
		want = 2*a - 1
	case ColexTree:
		want = min(2*a-1, a+(q-1)/2)
		e = unique
	case ColexWide, ColexWideTable:
		want = q
		e = a * q
	case ColexPath, ColexPathTable:
		want = a * q
	case ColexBroom, ColexBroomTable:
		want = a*q - a*(a-1)/2
	case ColexJump, ColexJumpTable:
		want = a*q - a*(a-1)/2
		if a >= 3 && q >= 3 {
			e++
			// DP over every hole in the final set, independent of
			// the closed form used to select the extra edge.
			for step := 2; step <= min(a, q-1); step++ {
				var d [colexLimit]int
				for x := a; x < n; x++ {
					best := 0
					for j := range a {
						best = max(best, d[j])
						b := x - a + j
						d[j] = best + min(x-b, x-a+1)
						if x >= a+step && b <= a {
							d[j] -= step - 1
						}
					}
				}
				want = min(want, slices.Max(d[:a]))
			}
		}
	}
	if want != deep || e != unique {
		t.Fatal("depth or differences", n, a, p.mode, "got", deep, unique, "want", want, e)
	}
}

func TestColex(t *testing.T) {
	rng := rand.New(rand.NewPCG(83, 902))
	hi := 13
	if os.Getenv("FMATRIX_COLEX") == "full" {
		hi = 22
	}
	for n := 2; n <= hi; n++ {
		for a := 1; a <= n/2; a++ {
			b := make([]int8, 4*n+1)
			for i := range b {
				b[i] = int8(rng.Uint32())
			}
			b[0], b[1], b[2], b[3], b[4], b[5] = -128, -128, 127, 0, 127, 127
			right := b[: 4*n : 4*n]
			if (n+a)%2 == 1 {
				right = b[1:]
			}
			want, masks := colexReference(n, a, right)
			if len(masks) != colexBinomial(n, a) {
				t.Fatal("binomial")
			}
			dst := make([]int32, len(want)+2)
			for kind := ColexPath; kind <= ColexLong; kind++ {
				p, err := NewColex(n, a, kind)
				if err != nil || p.Rows() != len(masks) {
					t.Fatal(n, a, kind, err)
				}
				colexCheckOps(t, p, masks)
				work := make([]uint32, p.WorkLen4()+2)
				for _, native := range []bool{false, true} {
					for i := range want {
						dst[1+i] = ^want[i]
					}
					for i := range work {
						work[i] = 0x9ae109ab
					}
					dst[0], dst[len(dst)-1] = 7989, 9879
					err := p.mul(dst[1:1+len(want):1+len(want)], right, work[1:len(work)-1:len(work)-1], native)
					if err != nil || dst[0] != 7989 || dst[len(dst)-1] != 9879 || work[0] != 0x9ae109ab || work[len(work)-1] != 0x9ae109ab {
						t.Fatal("canary", n, a, kind, native, err)
					}
					for i, v := range want {
						if dst[1+i] != v {
							t.Fatal(n, a, kind, native, i, dst[1+i], v)
						}
					}
				}
			}
		}
	}
	t.Log("checked all shapes through", hi)
}

func TestColexArbitraryHalves(t *testing.T) {
	rng := rand.New(rand.NewPCG(74, 119))
	for n := 2; n <= colexLimit; n++ {
		for _, m := range []int{1, 2, 3, 4, 127, 128, 129} {
			left := make([]int8, m*n)
			for i := range left {
				left[i] = int8(rng.Uint32() & 1)
			}
			right := make([]int8, 4*n)
			for i := range right {
				right[i] = int8(rng.Uint32())
			}
			p, e := PackBinaryHalves(left, m, n)
			if e != nil {
				t.Fatal(e)
			}
			w := make([]uint32, p.WorkLen4())
			dst := make([]int32, 4*m)
			if e = p.Mul4(dst, right, w); e != nil {
				t.Fatal(e)
			}
			for i, v := range dst {
				var want int32
				for j := range n {
					want += int32(left[n*(i/4)+j]) * int32(right[4*j+i%4])
				}
				if want != v {
					t.Fatal(n, m, i, v, want)
				}
			}
			left[len(left)-1] = -1
			if _, e = PackBinaryHalves(left, m, n); e == nil {
				t.Fatal("nonbinary")
			}
		}
	}
}

func TestColexPack(t *testing.T) {
	const n, a = 9, 4
	right := make([]int8, 4*n)
	for i := range right {
		right[i] = int8(137*i + 128)
	}
	want, masks := colexReference(n, a, right)
	left := make([]int8, len(masks)*n)
	for i, v := range masks {
		for j := range n {
			left[n*i+j] = int8(v >> j & 1)
		}
	}
	for kind := ColexPath; kind <= ColexLong; kind++ {
		original := slices.Clone(left)
		p, e := PackColex(original, len(masks), n, kind)
		if e != nil || p.Bytes() < 3 {
			t.Fatal(kind, e)
		}
		clear(original)
		w, d := make([]uint32, p.WorkLen4()), make([]int32, len(want))
		if n := testing.AllocsPerRun(10, func() {
			if p.Mul4(d, right, w) != nil {
				panic("unexpected shape")
			}
		}); n != 0 {
			t.Fatal("allocations", n)
		}
		if !slices.Equal(d, want) {
			t.Fatal(kind, "aliased source")
		}
		if p.Mul4(d[1:], right, w) == nil || p.Mul4(d, right[1:], w) == nil || len(w) > 0 && p.Mul4(d, right, w[1:]) == nil {
			t.Fatal("size checks")
		}
	}
	for _, i := range []int{0, 1, len(left) / 2, len(left) - 1} {
		left[i] ^= 1
		if _, e := PackColex(left, len(masks), n, ColexTree); e == nil {
			t.Fatal("missed bit", i)
		}
		left[i] ^= 1
	}
	copy(left[n:2*n], left[:n])
	if _, e := PackColex(left, len(masks), n, ColexTree); e == nil {
		t.Fatal("accepted duplicate")
	}
	if _, e := NewColex(23, 4, ColexPath); e == nil {
		t.Fatal("too wide")
	}
	if _, e := NewColex(12, 7, ColexPath); e == nil {
		t.Fatal("too dense")
	}
	if _, e := NewColex(12, 5, ColexLong+1); e == nil {
		t.Fatal("unknown mode")
	}
	if e := (*ColexPlan)(nil).Mul4(nil, nil, nil); e == nil {
		t.Fatal("nil plan")
	}
}
