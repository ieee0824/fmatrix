package orbit

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

// An arbitrary-precision oracle for rational slopes with extreme
// anchors. The production test uses only full-width integer products.
func TestBlindExactLines(t *testing.T) {
	const low, high int64 = -1 << 63, 1<<63 - 1
	values := []int64{low, low + 1, -123, -1, 0, 1, 3, high - 1, high}
	rng := rand.New(rand.NewPCG(1, 8))
	pick := func() int64 {
		if rng.IntN(3) == 0 {
			return int64(rng.Uint64())
		}
		return values[rng.IntN(len(values))]
	}
	sub := func(a, b int64) *big.Int { return new(big.Int).Sub(big.NewInt(a), big.NewInt(b)) }
	for trial := range 2000 {
		x, y, u, v := pick(), pick(), pick(), pick()
		if trial == 0 {
			x, y, u, v = low, high, high, low
		}
		if x == u {
			continue
		}
		if x > u {
			x, u = u, x
		}
		line := blindThrough(x, y, u, v)
		dx, dy := sub(u, x), sub(v, y)
		for _, point := range [][2]int64{{x, y}, {u, v}, {pick(), pick()}, {low, high}, {high, low}} {
			a, b := point[0], point[1]
			left := new(big.Int).Mul(sub(a, x), dy)
			right := new(big.Int).Mul(sub(b, y), dx)
			if line.contains(a, b) != (left.Cmp(right) == 0) {
				t.Fatal("support", line, point)
			}
			value, ok := line.inverse(b)
			if dy.Sign() == 0 {
				if ok {
					t.Fatal("inverse of a constant")
				}
				continue
			}
			var z, r big.Int
			z.QuoRem(right, dy, &r)
			z.Add(&z, big.NewInt(x))
			if ok != (r.Sign() == 0 && z.IsInt64()) || ok && value != z.Int64() {
				t.Fatalf("inverse %+v for %d: %d (%t), want %s with remainder %s", line, b, value, ok, &z, &r)
			}
		}
	}
}

func TestBlindSignedBlocks(t *testing.T) {
	const minValue int64 = -1 << 63
	p := BlindPlan{n: 6}
	terms := []blindTerm{{0, minValue}, {1, minValue}, {2, -1}, {3, 17}, {4, -17}, {5, minValue}}
	p.emitBlind(0, terms)
	if p.stat.Pairs != 2 || p.stat.NonUnit != 2 || len(p.refs) != 4 {
		t.Fatal(p.stat, p.refs)
	}
	v := []int64{0, 0, 0, 0, 0, 0, minValue, 1, -2, 7, 3, 9}
	var suffix int64
	for i := 5; i >= 0; i-- {
		suffix += v[6+i]
		v[i] = suffix
	}
	got := []int64{7}
	p.blindUpdate(got, 1, v, 0, len(p.blocks))
	want := int64(7)
	for _, e := range terms {
		want += e.v * v[e.t]
	}
	if got[0] != want {
		t.Fatal(got, want)
	}
}

func checkBlindPlan(t *testing.T, a []int64, m, n, e int) *BlindPlan {
	t.Helper()
	copyA := slices.Clone(a)
	p, err := CompileBlind(copyA, m, n, e)
	if err != nil {
		t.Fatal(err)
	}
	clear(copyA)
	if p.Rows() != m || p.Cols() != n || p.RetainedBytes() == 0 || p.WorkLen(0) != 0 || p.WorkLen(-1) != 0 || p.WorkLen(maxElements+1) != 0 {
		t.Fatal("metadata", m, n)
	}
	prod, add := p.Operations()
	if prod < 0 || add < 0 || prod+add > 2*m*n {
		t.Fatal("operation cap", m, n, prod, add)
	}
	for _, w := range []int{1, 2, 5} {
		x, y := make([]int64, n*w), make([]int64, m*w)
		for j := range x {
			x[j] = int64(j%47 - 23)
		}
		x[0] = -1 << 63
		if len(x) > 1 {
			x[1] = 1<<63 - 1
		}
		for i := range m {
			for j := range w {
				for k := range n {
					y[i*w+j] += a[i*n+k] * x[k*w+j]
				}
			}
		}
		work := make([]int64, p.WorkLen(w))
		for i := range work {
			work[i] = 12345
		}
		for _, offset := range []int{-1, 0, 1} {
			buf := make([]int64, max(len(x), len(y))+1)
			r, s := max(0, offset), max(0, -offset)
			src, dst := buf[r:r+len(x)], buf[s:s+len(y)]
			copy(src, x)
			keep := slices.Clone(buf)
			if err := p.Mul(dst, src, w, work[:len(work)-1]); err != ErrWork || !slices.Equal(keep, buf) {
				t.Fatal("short work", err)
			}
			if err := p.Mul(dst[1:], src, w, work); err != ErrShape || !slices.Equal(keep, buf) {
				t.Fatal("short result", err)
			}
			if err := p.Mul(dst, src[1:], w, work); err != ErrShape || !slices.Equal(keep, buf) {
				t.Fatal("short rhs", err)
			}
			if err := p.Mul(dst, src, w, work); err != nil || !slices.Equal(dst, y) {
				t.Fatalf("shape %d x %d width %d offset %d plan %+v error %v", m, n, w, offset, p.stat, err)
			}
		}
	}
	return p
}

func TestBlindContract(t *testing.T) {
	for _, shape := range [][3]int{{0, 1, 0}, {1, 0, 0}, {2, 2, 0}, {1, 1, -1}, {maxElements + 1, 1, 0}} {
		if _, err := CompileBlind([]int64{0}, shape[0], shape[1], shape[2]); err != ErrShape {
			t.Fatal(shape, err)
		}
	}
	for _, p := range []*BlindPlan{nil, {}} {
		if p.WorkLen(1) != 0 || p.Mul(nil, nil, 1, nil) != ErrShape {
			t.Fatal("empty plan")
		}
	}
	if !checkBlindPlan(t, []int64{2, -1, 4, 5, 7, 0}, 3, 2, int(^uint(0)>>1)).stat.Dense {
		t.Fatal("excess damage")
	}
	// Three strict but cyclic preferences in the first five voters.
	rankings := [][]int64{{1, 2, 3}, {1, 2, 3}, {3, 1, 2}, {3, 1, 2}, {2, 3, 1}}
	var cyclic []int64
	for _, r := range rankings {
		cyclic = append(cyclic, r...)
	}
	checkBlindPlan(t, cyclic, 5, 3, 1)
	const lo, hi int64 = -1 << 63, 1<<63 - 1
	checkBlindPlan(t, []int64{lo, hi, lo, 1, 2, 3, 4, 5, 6, 1, 2, 3, 4, 5, 6}, 5, 3, 1)
	checkBlindPlan(t, []int64{hi, lo, hi, lo, hi, lo}, 3, 2, 0)
	r := rand.New(rand.NewPCG(42, 77))
	for trial := range 160 {
		m, n := r.IntN(19)+1, r.IntN(12)+1
		a := make([]int64, m*n)
		for i := range a {
			switch trial % 3 {
			case 0:
				a[i] = int64(r.Uint64())
			case 1:
				a[i] = int64(r.IntN(11) - 5)
			case 2:
				a[i] = int64(100 + (i/n+1)*(i%n+1))
			}
		}
		checkBlindPlan(t, a, m, n, r.IntN((m-1)/4+1))
	}
}

func TestBlindPolynomialOnly(t *testing.T) {
	const m, n = 42, 21
	a := make([]int64, m*n)
	for i := range m {
		for j := range n {
			a[i*n+j] = int64(i*i + 5*i + 7 + 17*j + (i/7)*j*j)
		}
	}
	p := checkBlindPlan(t, a, m, n, 0)
	prod, add := p.Operations()
	if !p.stat.Polynomial || p.stat.Progression || prod != 45 || add != 105 {
		t.Fatal(p.stat, prod, add)
	}
}

func TestBlindProjectionBoundary(t *testing.T) {
	// Two distinct majority lines in the same table. Selecting either
	// need not recover the hidden decomposition, but Mul must be exact.
	points := [][2]int{{0, 0}, {2, 2}, {6, 6}, {4, 8}, {10, 20}}
	var a []int64
	for _, z := range points {
		a = append(a, 1, int64(101+z[0]), int64(201+z[0]+z[1]))
	}
	checkBlindPlan(t, a, 5, 3, 0)
}

// Most rows can have the same coordinate. The first contrast is
// constant except for a single cell, while the second is useful.
func TestBlindDominantCoordinate(t *testing.T) {
	const m, n = 123, 40
	a := make([]int64, m*n)
	for i := range m {
		v := int64(i + 10)
		a[i*n] = v
		for j := 1; j < n; j++ {
			v += int64(100 + j)
			if j > 1 && i >= 114 {
				v += int64((i - 113) * j)
			}
			if i == j {
				v += 13
			}
			a[i*n+j] = v
		}
	}
	p := checkBlindPlan(t, a, m, n, 0)
	if p.stat.Dense || p.stat.Pivot != 2 || p.stat.Groups != 10 || p.stat.CellTerms != 39 {
		t.Fatal(p.stat)
	}
}

func TestBlindWideCrossProducts(t *testing.T) {
	const m, n = 45, 17
	a := make([]int64, m*n)
	for i := range m {
		v := int64(i + 1)
		for j := range n {
			if j > 0 {
				v += (int64(1) << 55) + int64(i%9)*((int64(1)<<53)+int64(37*j))
			}
			w := v
			if (i%3 == 0) != (j%2 == 1) {
				w = -w
			}
			a[i*n+(5*j+7)%n] = w
		}
	}
	p := checkBlindPlan(t, a, m, n, 0)
	if p.stat.Dense || p.stat.Groups != 9 || p.stat.CellTerms+p.stat.GroupTerms+p.stat.Rejected != 0 {
		t.Fatal(p.stat)
	}
}
