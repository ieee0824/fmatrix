package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare the pooled-histogram shortcut to physically reordering all
// complete strips. Include partial strips and zeros in the last block.
func TestPairCounts(t *testing.T) {
	rng := rand.New(rand.NewPCG(613, 539))
	for _, shape := range [][2]int{{8, 1}, {11, 17}, {24, 64}, {17, 129}} {
		m, k := shape[0], shape[1]
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(rng.IntN(16) - 8)
		}
		l, _ := PackLeft(x, m, k, 4)
		var h histograms
		fixed := l.pairs(&h)
		seen := map[permutation]bool{}
		eachOrder(func(o permutation) {
			if seen[o] {
				t.Fatal("duplicate order", o)
			}
			seen[o] = true
			cnt := fixed
			h.add(&cnt, o)
			var got byteCounts
			l.permutePacked(o[:], func(_ int, data []int8) {
				for _, v := range data {
					got[uint8(v)]++
				}
			})
			if cnt != got {
				t.Fatal("wrong symbol histogram", o)
			}
		})
		if len(seen) != 1680 || !seen[original()] {
			t.Fatal("coverage", len(seen))
		}
	}
}

func pairedFixture(m, k int) []int8 {
	x := make([]int8, m*k)
	rng := rand.New(rand.NewPCG(1890, 713))
	for i := 0; i < m; i++ {
		for j := range k {
			t := i*k + j
			x[t] = int8(rng.IntN(16) - 8)
			if i%2 == 1 {
				x[t] = -1 - x[t-k]
			}
		}
	}
	return x
}

// Independent brute force: keep all 8! orders and rebuild each pair
// histogram directly from the original, signed matrix.
func TestPairOptimum(t *testing.T) {
	const k = 64
	x := pairedFixture(8, k)
	l, _ := PackLeft(x, 8, k, 4)
	p, err := l.IndexRows()
	if err != nil {
		t.Fatal(err)
	}
	minimum := 4 * k
	order := [8]int{0, 1, 2, 3, 4, 5, 6, 7}
	first := order
	evaluated := 0
	var enumerate func(depth int)
	enumerate = func(depth int) {
		if depth < 8 {
			for i := depth; i < 8; i++ {
				order[depth], order[i] = order[i], order[depth]
				enumerate(depth + 1)
				order[depth], order[i] = order[i], order[depth]
			}
			return
		}
		evaluated++
		var counts [256]int
		for g := range 4 {
			for j := range k {
				a := int(x[order[g]*k+j])
				b := int(x[order[g+4]*k+j])
				counts[16*(a+8)+b+8]++
			}
		}
		slices.Sort(counts[:])
		for bits := 1; bits <= 7; bits++ {
			table := 1 << bits
			cost := 4*k/8*bits + table
			if order != first {
				cost += 8
			}
			if counts[255-table] != 0 {
				cost += 16
				for _, n := range counts[:257-table] {
					cost += n
				}
			}
			minimum = min(minimum, cost)
		}
	}
	enumerate(0)
	if evaluated != 40320 || p.Bytes() != int64(minimum+32) || p.RowOrder() == original() {
		t.Fatal(evaluated, minimum+32, p.Bytes(), p.RowOrder())
	}
}

func TestPairProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(527, 1930))
	for _, s := range [][2]int{{1, 17}, {7, 16}, {8, 32}, {9, 47}, {17, 95}, {24, 129}, {53, 512}, {16, 1280}} {
		m, k := s[0], s[1]
		x := pairedFixture(m, k)
		l, _ := PackLeft(x, m, k, 4)
		p, err := l.IndexRows()
		normal, _ := l.Index(0)
		if err != nil || p.Bytes() > normal.Bytes() {
			t.Fatal("size", err)
		}
		if m >= 16 && k >= 128 && p.RowOrder() == original() {
			t.Fatal("no reordering")
		}
		for _, w := range []int{1, 2, 4, 8} {
			for _, n := range []int{1, 3, 8} {
				y := make([]int8, k*n)
				for i := range y {
					y[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
				}
				r, _ := PackRight(y, k, n, w)
				c, want := make([]int32, m*n), make([]int32, m*n)
				if err := l.Mul(want, r); err != nil {
					t.Fatal(err)
				}
				work := make([]int8, p.WorkBytes()+3)
				if err := p.Mul(c, r, work); err != nil || !slices.Equal(c, want) {
					t.Fatal("mul", m, k, n, w, err)
				}
				if n == 1 {
					clear(c)
					if err := p.MulVec(c, y, work); err != nil || !slices.Equal(c, want) {
						t.Fatal("vector", m, k, w, err)
					}
				}
				if testing.AllocsPerRun(2, func() { p.Mul(c, r, work) }) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
	var empty Left
	if _, err := empty.IndexRows(); err != ErrShape {
		t.Fatal(err)
	}
	l, _ := PackLeft([]int8{0}, 1, 1, 8)
	if _, err := l.IndexRows(); err != ErrPairs {
		t.Fatal(err)
	}
}
