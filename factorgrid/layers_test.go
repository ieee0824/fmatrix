package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLayerCrossRecovery(t *testing.T) {
	rng := rand.New(rand.NewPCG(265, 900))
	cases, cells := 0, 0
	for k := 2; k <= 10; k++ {
		for r := 1; r < k; r++ {
			for s := 1; s < k; s++ {
				d := min(r, s, k-r, k-s)
				// Include layers heavier than k/2. A complement may reflect
				// and translate the argument of the recovered profile.
				w := []uint64{1, 3, 2, 17, 4, 7, 11, 13, 19, 23}[:min(r, s)+1]
				a, x, y := crossFixture(rng, k, r, s, w, cases%7, cases%19)
				src := slices.Clone(a)
				p, err := RecognizeLayers(src, len(x), len(y))
				if err != nil {
					t.Fatal(k, r, s, err)
				}
				clear(src)
				clear(p.Profile())
				if p.GroundSize() != k || p.RowWeight() != min(r, k-r) || p.ColumnWeight() != min(s, k-s) || len(p.Profile()) != d+1 {
					t.Fatal(k, r, s, p)
				}
				row, col := layerMasks(k, p.r), layerMasks(k, p.s)
				for i, u := range p.rows {
					for j, v := range p.cols {
						h := d - bits.OnesCount(uint(row[u.index()]&col[v.index()]))
						if u.scale*v.scale*int64(p.weights[h]) != a[i*len(y)+j] {
							t.Fatal(k, r, s, i, j)
						}
						cells++
					}
				}
				cases++
			}
		}
	}
	t.Log("reconstructed shapes", cases, "physical cells", cells)
}

func TestLayerValidation(t *testing.T) {
	if _, err := RecognizeLayers(nil, 1, 2); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := RecognizeLayers([]int64{1, -1, 1, 1}, 2, 2); err != ErrSign {
		t.Fatal(err)
	}
	if _, err := RecognizeLayers([]int64{math.MinInt64, -1, -1, math.MinInt64}, 2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := RecognizeLayers([]int64{1, 4, 1, 1}, 2, 2); err != ErrJohnson {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(265, 902))
	a, x, y := crossFixture(rng, 8, 2, 3, []uint64{1, 5, 7}, 3, 4)
	if _, err := RecognizeLayers(a, len(x), len(y)); err != nil {
		t.Fatal(err)
	}
	for i := range a {
		keep := a[i]
		a[i] *= 3
		if _, err := RecognizeLayers(a, len(x), len(y)); err != ErrJohnson {
			t.Fatal(i, err)
		}
		a[i] = keep
	}
	// Alter two labels in one row but preserve that row's frequencies.
	// Verify the supplied candidate directly to exercise the last pass.
	v, _ := source(a, len(x), len(y))
	p, _ := inspectLayers(v)
	w, adj, _ := p.orderColors()
	row, col := p.recoverRanks(w, adj)
	if !p.verifyCross(w, row, col) {
		t.Fatal("valid input rejected")
	}
	i, j := 0, 1
	for p.cell(0, i) == p.cell(0, j) {
		j++
	}
	u, tgt := p.cell(0, i), p.cell(0, j)
	a[i] = a[i] / int64(u) * int64(tgt)
	a[j] = a[j] / int64(tgt) * int64(u)
	if p.verifyCross(w, row, col) {
		t.Fatal("accepted wrong row")
	}
}

func TestLayerNoMaskLimit(t *testing.T) {
	// Singletons against pairs, in both physical orientations.
	const k = 67
	n := k * (k - 1) / 2
	a, b := make([]int64, k*n), make([]int64, k*n)
	col := 0
	for i := 1; i < k; i++ {
		for j := 0; j < i; j++ {
			for u := range k {
				v := int64(3)
				if u == i || u == j {
					v = 7
				}
				a[u*n+col], b[col*k+u] = v, v
			}
			col++
		}
	}
	for i, data := range [][]int64{a, b} {
		m, nc := k, n
		if i == 1 {
			m, nc = nc, m
		}
		p, err := RecognizeLayers(data, m, nc)
		if err != nil || p.k != k || p.r != 1+i || p.s != 2-i {
			t.Fatal(i, err)
		}
	}
}
