package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func betweenReference(k, r, s int, w []int64, row, col []place) []int64 {
	left, right := layerMasks(k, r), layerMasks(k, s)
	data := make([]int64, len(row)*len(col))
	for i, u := range row {
		for j, v := range col {
			d := min(r, s) - bits.OnesCount(uint(left[u.index()]&right[v.index()]))
			data[i*len(col)+j] = u.scale * v.scale * w[d]
		}
	}
	return data
}

func TestBetween(t *testing.T) {
	rng := rand.New(rand.NewPCG(266, 513))
	id := func(n int) []place {
		a := make([]place, n)
		for i := range a {
			a[i] = place{i, 1}
		}
		return a
	}
	programs := 0
	for k := 2; k <= 10; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				w := make([]int64, min(r, s)+1)
				for i := range w {
					w[i] = int64(rng.Uint64())
				}
				if k%2 == 0 {
					w[0] = math.MinInt64
					w[1] = 0
				}
				input := slices.Clone(w)
				p, err := CompileBetween(k, r, s, input)
				if err != nil {
					t.Fatal(err)
				}
				clear(input)
				m, n := p.Rows(), p.Cols()
				a := betweenReference(k, r, s, w, id(m), id(n))
				checkArithmetic(t, a, m, n, rng, p)
				low := func(r int) int {
					total := 0
					for j := 0; j < r; j++ {
						total += len(layerMasks(k, j))
					}
					return total
				}
				f, b := p.Stats(), p.TransposeStats()
				adds := (k-s)*low(s) + (k-r+1)*low(r)
				if f.Additions != adds || b.Additions != adds+low(s)-low(r) || f.Multiplies != b.Multiplies || p.RetainedBytes() == 0 {
					t.Fatal(k, r, s, f, b)
				}
				value, x, y := crossFixture(rng, k, r, s, []uint64{3, 7, 2, 15, 31, 4}, programs%5, programs%11)
				layers, err := RecognizeLayers(value, len(x), len(y))
				if err != nil {
					t.Fatal(k, r, s, err)
				}
				q, err := layers.Compile()
				if err != nil || q.Rows() != len(x) || q.Cols() != len(y) {
					t.Fatal(err)
				}
				checkArithmetic(t, value, len(x), len(y), rng, q)
				q, err = layers.CompileProfile(w)
				if err != nil {
					t.Fatal(err)
				}
				data := betweenReference(k, r, s, w, layers.rows, layers.cols)
				checkArithmetic(t, data, len(x), len(y), rng, q)
				in, out, work := make([]int64, len(y)), make([]int64, len(x)), make([]int64, q.WorkLen())
				if got := testing.AllocsPerRun(5, func() {
					if q.Mul(out, in, 1, work) != nil || q.MulTranspose(in, out, 1, work) != nil {
						panic("shape")
					}
				}); got != 0 {
					t.Fatal(k, r, s, got)
				}
				programs += 3
			}
		}
	}
	t.Log("programs", programs)
}

func TestBetweenBounds(t *testing.T) {
	if err := (*Between)(nil).Mul(nil, nil, 1, nil); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := (*Layers)(nil).Compile(); err != ErrShape {
		t.Fatal(err)
	}
	for _, q := range [][3]int{{1, 1, 1}, {4, 0, 2}, {4, 1, 0}, {4, 1, 3}, {4, 3, 1}, {2, 0, 0}, {16, 2, 2}, {math.MaxInt, 1, 1}, {5000, 1, 18}} {
		if _, err := CompileBetween(q[0], q[1], q[2], []int64{1, 3}); err != ErrShape {
			t.Fatal(q, err)
		}
	}
}
