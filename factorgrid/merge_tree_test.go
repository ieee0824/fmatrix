package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Price the exact selected tree directly from physical row segments.
// Sharing and zero handling use neither the compiler nor integer class IDs.
func mergePrice(a []int64, m, n int, opt MergeOptions, split []int) (adds, prods, rev int) {
	if opt.ByRows {
		b := make([]int64, len(a))
		for i := range m {
			for j := range n {
				b[j*m+i] = a[i*n+j]
			}
		}
		m, n, a = n, m, b
	}
	seen := make([]bool, n)
	for i := range m {
		nz := false
		for j, v := range a[i*n : (i+1)*n] {
			if v != 0 {
				nz = true
				seen[j] = true
			}
		}
		if nz {
			rev++
		}
	}
	for _, v := range seen {
		if v {
			rev--
		}
	}
	var visit func(int, int)
	visit = func(lo, hi int) {
		if hi-lo == 1 {
			coeff := map[int64]bool{}
			for i := range m {
				v := a[i*n+lo]
				if v != 0 && v != 1 {
					coeff[v] = true
				}
			}
			prods += len(coeff)
			return
		}
		t := lo + (hi-lo)/2
		if opt.Mode == MergePrefix {
			t = hi - 1
		}
		if split != nil {
			t = split[lo*n+hi-1]
		}
		var classes [][]int64
	rows:
		for i := range m {
			var left, right bool
			for j := lo; j < hi; j++ {
				if a[i*n+j] != 0 {
					if j < t {
						left = true
					} else {
						right = true
					}
				}
			}
			if left && right {
				v := a[i*n+lo : i*n+hi]
				for _, w := range classes {
					if slices.Equal(v, w) {
						continue rows
					}
				}
				classes = append(classes, v)
			}
		}
		adds += len(classes)
		visit(lo, t)
		visit(t, hi)
	}
	visit(0, n)
	rev += adds
	if opt.ByRows {
		adds, rev = rev, adds
	}
	return
}

func checkCompiledMerge(t *testing.T, a []int64, m, n int, opt MergeOptions, split []int, rng *rand.Rand) {
	t.Helper()
	raw := slices.Clone(a)
	p, err := CompileMerge(raw, m, n, opt)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw)
	if p.Rows() != m || p.Cols() != n || p.RetainedBytes() == 0 {
		t.Fatal(p)
	}
	adds, prods, rev := mergePrice(a, m, n, opt, split)
	st, ts := p.Stats(), p.TransposeStats()
	if st.CoreRows != m || st.CoreCols != n || st.Additions != adds || ts.Additions != rev ||
		prods != st.Multiplies || ts.Multiplies != prods {
		t.Fatal(opt, m, n, st, ts, adds, prods, rev)
	}
	if p.WorkLen() == 0 {
		x, y := make([]int64, n), make([]int64, m)
		for i := range x {
			x[i] = int64(i + 1)
		}
		for i := range y {
			y[i] = int64(i + 1)
		}
		if p.Mul(y, x, 1, nil) != nil || !slices.Equal(y, make([]int64, m)) ||
			p.MulTranspose(x, y, 1, nil) != nil || !slices.Equal(x, make([]int64, n)) {
			t.Fatal("zero")
		}
	} else {
		checkArithmetic(t, a, m, n, rng, p)
	}
	if gates := len(p.program.code); gates > 1 {
		opt.Gates = gates - 1
		if q, err := CompileMerge(a, m, n, opt); err != ErrMergeLimit || q != nil {
			t.Fatal("gates", gates, err)
		}
		opt.Gates = gates
		if _, err := CompileMerge(a, m, n, opt); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMergeShapes(t *testing.T) {
	rng := rand.New(rand.NewPCG(621, 874))
	values := []int64{0, 0, 0, 1, 1, -1, -3, 1<<63 - 1, -1 << 63, 7}
	for trial := range 250 {
		m, n := 1+rng.IntN(35), 1+rng.IntN(35)
		if trial%4 == 0 {
			n = m
		}
		if trial%8 == 0 {
			n = 1
		}
		a := make([]int64, m*n)
		for i := range a {
			switch trial % 10 {
			case 0:
			case 1:
				a[i] = int64(rng.Uint64())
			case 2:
				a[i] = 1
			case 3:
				a[i] = int64(i % n)
			default:
				a[i] = values[rng.IntN(len(values))]
			}
		}
		for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
			for _, byRows := range []bool{false, true} {
				checkCompiledMerge(t, a, m, n, MergeOptions{Mode: mode, ByRows: byRows}, nil, rng)
			}
		}
	}
}

func TestMergeBounds(t *testing.T) {
	for _, v := range [][2]int{{1, -1}, {2, 0}, {0, 2}, {2, 2}, {3, 2}, {1, 1 << 30}} {
		if _, err := CompileMerge([]int64{1, 2}, v[0], v[1], MergeOptions{}); err != ErrShape {
			t.Fatal(v)
		}
	}
	for _, opt := range []MergeOptions{{Mode: 255}, {Gates: -1}, {Gates: linearMax + 1}} {
		if _, err := CompileMerge([]int64{1, 2}, 2, 1, opt); err != ErrShape {
			t.Fatal(opt)
		}
	}
	var p *MergeTree
	var empty MergeTree
	if p.Mul(nil, nil, 1, nil) != ErrShape || empty.Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("empty")
	}
	p, err := CompileMerge([]int64{2, 0}, 2, 1, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	x := []int64{1, 2}
	if p.Mul(x, x[:1], 1, make([]int64, p.WorkLen())) != ErrShape {
		t.Fatal("rectangular alias")
	}
}
