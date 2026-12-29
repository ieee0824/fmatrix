package rowsum

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func verifyStream[T Integer](t *testing.T, a []T, m, k int, opt Options, rng *rand.Rand) {
	t.Helper()
	p, s, err := Compile(a, m, k, opt)
	if err != nil {
		t.Fatal(err)
	}
	q, u, err := CompileStream(a, m, k, opt)
	if err != nil || s != u {
		t.Fatal("planner", err, s, u)
	}
	if q.Shared() > s.DirectAdditions-s.Additions ||
		q.References() != s.Additions+q.Shared()+s.ActiveRows ||
		q.References() > s.Nonzeros || q.RetainedBytes() < q.PayloadBytes() ||
		q.WorkLen(1) > p.WorkLen(1) {
		t.Fatal("resource bounds", m, k, s, q.Shared(), q.References(), p.WorkLen(1), q.WorkLen(1))
	}
	for _, n := range []int{1, 5} {
		b := make([]int64, k*n)
		dst := make([]int64, m*n)
		for _, width := range []int{1, 2, n} {
			for i := range b {
				b[i] = int64(rng.Uint64())
			}
			for i := range dst {
				dst[i] = 17
			}
			work := make([]int64, q.WorkLen(width))
			for i := range work {
				work[i] = -1
			}
			if err := q.Mul(dst, b, n, work); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(dst, direct(a, m, k, b, n)) {
				t.Fatal("result", m, k, n, width)
			}
		}
	}
}

func TestStreams(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 86))
	for trial := 0; trial < 600; trial++ {
		m, k := 1+rng.IntN(35), 1+rng.IntN(21)
		a := make([]int16, m*k)
		for i := range a {
			switch trial % 4 {
			case 0:
				a[i] = int16(rng.IntN(2))
			case 1:
				a[i] = int16(rng.IntN(3) - 1)
			case 2:
				a[i] = int16(rng.IntN(17) - 8)
			case 3:
				if i >= k && rng.IntN(5) != 0 {
					a[i] = a[i-k]
				} else if i/k%4 == 0 {
					a[i] = 1
				}
			}
		}
		opt := Options{}
		if trial%3 == 0 {
			opt = Options{OverlapBudget: 4000, FactorBudget: 20000, ConflictBudget: 1000, ExtraBudget: 200}
		}
		verifyStream(t, a, m, k, opt, rng)
	}
	verifyStream(t, []uint64{math.MaxUint64, 0, 1, 1, math.MaxInt64, 0}, 2, 3, Options{}, rng)
	verifyStream(t, []int8{0, 0, 0, 0, 0, 0}, 2, 3, Options{}, rng)
	verifyStream(t, []int8{0, 0, 1, 1, 0, 0}, 3, 2, Options{}, rng)
	for _, k := range []int{1, 2, 254, 255, 256, 65534, 65535, 65536} {
		a := make([]int8, 2*k)
		for i := range k {
			a[i] = 1
		}
		q, _, err := CompileStream(a, 2, k, Options{})
		if err != nil || q.PayloadBytes() != uint64((k+2)*width(k)) || q.WorkLen(1) != 1+k {
			t.Fatal("header or ID width", k, err)
		}
		verifyStream(t, a, 2, k, Options{}, rng)
		for i := range k {
			a[k+i] = 1
		}
		verifyStream(t, a, 2, k, Options{}, rng)
	}
}

func TestStreamContract(t *testing.T) {
	if _, _, err := CompileStream([]int{3}, 1, 2, Options{}); err != ErrShape {
		t.Fatal(err)
	}
	a := []int{1, 1, 0, 1, 1, 1, 1, 1, 0}
	q, s, err := CompileStream(a, 3, 3, Options{})
	if err != nil || q.Shared() != 1 || q.References() != 6 || s.Additions != 2 {
		t.Fatal(q, s, err)
	}
	clear(a)
	b := []int64{1, 2, 3}
	dst := make([]int64, 3)
	work := make([]int64, q.WorkLen(1))
	if q.Mul(dst, b, 1, work[:len(work)-1]) != ErrWork || q.Mul(dst[:2], b, 1, work) != ErrShape ||
		q.Mul(dst, b[:2], 1, work) != ErrShape || q.Mul(dst, b, 0, work) != ErrShape ||
		q.WorkLen(0) != -1 || q.WorkLen(math.MaxInt) != -1 {
		t.Fatal("validation")
	}
	if n := testing.AllocsPerRun(25, func() {
		if err := q.Mul(dst, b, 1, work); err != nil {
			t.Fatal(err)
		}
	}); n != 0 || !slices.Equal(dst, []int64{3, 6, 3}) {
		t.Fatal(n, dst)
	}
	var empty *Stream
	if empty.WorkLen(1) != -1 || empty.Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("nil stream")
	}
}

// R contains all inputs, T contains all x, and the remaining outputs
// are x_i+y_i. Holding T alone costs one more addition than holding
// every pair, but saves n-2 references.
func TestReferencesVsAdditions(t *testing.T) {
	for n := 3; n <= 40; n++ {
		makePlan := func(holdPairs bool) circuit {
			c := start(n+2, 2*n)
			for i := range n {
				x, y := id(i+1), id(n+i+1)
				c.out[i+2] = c.add(x, y)
				c.out[1] = c.add(c.out[1], x)
				if holdPairs {
					c.out[0] = c.add(c.out[0], c.out[i+2])
				} else {
					c.out[0] = c.add(c.out[0], y)
				}
			}
			if !holdPairs {
				c.out[0] = c.add(c.out[0], c.out[1])
			}
			return c
		}
		for i, pairs := range []bool{true, false} {
			c := makePlan(pairs)
			s := Stream{data: Matrix{rows: n + 2, cols: 2 * n}}
			if err := s.pack(c, n+2); err != nil {
				t.Fatal(err)
			}
			if len(c.sums) != 3*n-2+i || s.References() != 5*n-i*(n-2) {
				t.Fatal(n, pairs, s.References())
			}
			in := make([]int64, 2*n)
			for j := range in {
				in[j] = int64(j + 1)
			}
			dst := make([]int64, n+2)
			if err := s.Mul(dst, in, 1, make([]int64, s.WorkLen(1))); err != nil {
				t.Fatal(err)
			}
			if dst[0] != int64(n*(2*n+1)) || dst[1] != int64(n*(n+1)/2) {
				t.Fatal(n, dst)
			}
			for j := range n {
				if dst[j+2] != int64(n+2*(j+1)) {
					t.Fatal(n, j, dst)
				}
			}
		}
	}
}
