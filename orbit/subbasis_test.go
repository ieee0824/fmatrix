package orbit

import "testing"

// Verify the certificate against the supplied B rather than repeating the
// pivot calculation. A nontrivial relation must kill every coordinate of
// its B row, and its oldest source may never be used as oldest again.
func checkSubbasisRows(t *testing.T, b []int64, m, r int, p *BasisPlan) {
	t.Helper()
	if len(p.target) != m || len(p.end) != m {
		t.Fatal("wrong number of rows")
	}
	p.subbasisCounts()
	s := p.Stats()
	if s.Rank > r || s.MaxRow > s.Rank+1 || s.MaxColumn > s.Rank+1 {
		t.Fatalf("incidence bound broken on %v: %+v", b, s)
	}
	used := make([]bool, m)
	survive, start := 0, 0
	for i := range m {
		end := int(p.end[i])
		row := append([]int64(nil), b[i*r:(i+1)*r]...)
		oldest := m
		var oldestValue int64
		for k := start; k < end; k++ {
			j := int(p.source[k])
			if j >= i || j < 0 || p.coeff[k] == 0 {
				t.Fatal("invalid dependency")
			}
			if j < oldest {
				oldest, oldestValue = j, p.coeff[k]
			}
			for h := range row {
				row[h] -= p.coeff[k] * b[j*r+h]
			}
		}
		if start != end {
			if used[oldest] || oldestValue&1 == 0 {
				t.Fatal("invalid pivot")
			}
			used[oldest] = true
		}
		nonzero := false
		for _, v := range row {
			nonzero = nonzero || v != 0
		}
		if nonzero {
			if start != end {
				t.Fatalf("B relation failed: B=%v, row=%d", b, i)
			}
			survive++
		}
		start = end
	}
	if survive != s.Rank || start != len(p.coeff) {
		t.Fatal("wrong rank or tail")
	}
}

func TestSubbasisTinyCertificates(t *testing.T) {
	const m, r = 4, 2
	leaders := []int{0, 1, 2, 3}
	for _, alphabet := range []int{2, 3} {
		total := 1
		for range m * r {
			total *= alphabet
		}
		ok, fail := 0, 0
		for code := range total {
			b := make([]int64, m*r)
			for z, j := code, 0; j < len(b); j++ {
				b[j] = int64(z % alphabet)
				z /= alphabet
			}
			p := new(BasisPlan)
			err := p.subbasisRows(leaders, b, r)
			if err == ErrSubbasis {
				fail++
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			checkSubbasisRows(t, b, m, r, p)
			ok++
		}
		if alphabet == 2 && fail != 0 || alphabet == 3 && (fail != 5681 || ok != 880) {
			t.Fatal(alphabet, ok, fail)
		}
		t.Logf("alphabet=%d accepted=%d rejected=%d", alphabet, ok, fail)
	}
}

func TestSubbasisChangingSlots(t *testing.T) {
	// The first occupied coordinate is not necessarily the oldest.
	// A skipped zero row must not force a pivot.
	b := []int64{0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 1, 1, 0, 0, 0, 1, 2, 1, 1, 2, 1, 1, 2}
	leaders := []int{0, 1, 2, 3, 4, 5, 6, 7}
	p := new(BasisPlan)
	if err := p.subbasisRows(leaders, b, 3); err != nil {
		t.Fatal(err)
	}
	checkSubbasisRows(t, b, len(leaders), 3, p)
	for _, v := range []int64{1, -1, 3, 5, 17, -13, 1<<63 - 1, -1<<63 + 1} {
		if v*subbasisInverse(v) != 1 {
			t.Fatal("inverse", v)
		}
	}
}
