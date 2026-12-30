package orbit

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func checkPackProduct(t *testing.T, p *Packed, a []int64, rng *rand.Rand) {
	t.Helper()
	m, n := p.Rows(), p.Cols()
	if p.RetainedBytes() < p.Stats().PayloadBytes+uint64(unsafe.Sizeof(*p)) {
		t.Fatal("missing packed bytes")
	}
	for _, width := range []int{1, 2, 4, 7} {
		// The application copies x before touching output, including
		// in the case of no nonroot transfers.
		buf := make([]int64, max(n*width+1, m*width))
		x := buf[1:][:n*width]
		dst := buf[:m*width]
		for i := range x {
			x[i] = randomWord(rng)
		}
		want := oracleAx(a, x, m, n, width)
		work := make([]int64, p.WorkLen(width))
		for i := range work {
			work[i] = randomWord(rng)
		}
		saved := slices.Clone(buf)
		if p.Mul(dst, x, width, work[:len(work)-1]) != ErrWork ||
			p.Mul(dst[:len(dst)-1], x, width, work) != ErrShape || !slices.Equal(buf, saved) {
			t.Fatal("validation")
		}
		if e := p.Mul(dst, x, width, work); e != nil || !slices.Equal(dst, want) {
			t.Fatalf("shape %dx%d width %d stats %+v: %v", m, n, width, p.Stats(), e)
		}
		if testing.AllocsPerRun(3, func() {
			copy(buf, saved)
			if p.Mul(dst, x, width, work) != nil {
				panic("multiply")
			}
		}) != 0 {
			t.Fatal("allocated during Mul")
		}
	}
}

func TestPack(t *testing.T) {
	rng := rand.New(rand.NewPCG(91124, 91125))
	for z := range 120 {
		m, n := 1+rng.IntN(44), 1+rng.IntN(35)
		g := rng.IntN(min(m+1, 7))
		var lab []int
		if g >= 2 {
			lab = rng.Perm(m)
			for i := range lab {
				lab[i] %= g
			}
		}
		a := make([]int64, m*n)
		for i := range a {
			switch z % 6 {
			case 0:
				a[i] = int64(rng.IntN(3) - 1)
			case 1:
				a[i] = int64(rng.IntN(126) - 60)
			case 2:
				a[i] = int64(rng.IntN(5000) - 2800)
			case 3:
				a[i] = int64(rng.IntN(8000000))
			case 4:
				a[i] = randomWord(rng)
			}
		}
		p, e := CompileGroups(a, m, n, lab, g, Options{Search: Refit, Seed: uint64(z), Objective: Objective(z % 2)})
		if e != nil {
			t.Fatal(e)
		}
		q := p.Pack()
		mul, add := q.Operations()
		total, wantAdd := p.Operations()
		for _, x := range p.coef {
			if x == 1 || x == -1 {
				total--
			}
		}
		if total != mul || wantAdd != add || q.WorkLen(1) != p.WorkLen(1) {
			t.Fatal("pack changed terms")
		}
		clear(p.links)
		clear(p.row)
		clear(p.labels)
		clear(p.coef)
		checkPackProduct(t, q, a, rng)
	}
	var p *Plan
	var q *Packed
	if p.Pack() != nil || q.WorkLen(1) != 0 || q.Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("nil plan")
	}
}

func TestPackWidths(t *testing.T) {
	for _, tc := range []struct {
		v     int64
		bytes int
	}{
		{math.MinInt64, 8}, {math.MaxInt64, 8}, {math.MinInt32, 4}, {math.MaxInt32, 4},
		{-32769, 4}, {-32768, 2}, {-129, 2}, {-128, 1}, {127, 1}, {128, 2}, {32767, 2}, {32768, 4},
	} {
		if valueWidth(tc.v) != tc.bytes {
			t.Fatal(tc)
		}
	}
	// Force all index widths in both directions without allocating a
	// large dense square. Build simple star edges explicitly.
	rng := rand.New(rand.NewPCG(8814, 8815))
	for _, d := range []int{256, 257, 65536, 65537} {
		for _, rows := range []bool{false, true} {
			m, n := d, 1
			if rows {
				m, n = n, m
			}
			p := &Plan{m: m, n: n, stat: Stats{RootEdges: n, Residuals: d}}
			p.links = make([]link, n)
			for i := range n {
				p.links[i] = link{int32(i), 0, int32(i * m), int32((i + 1) * m)}
			}
			p.coef = make([]int64, d)
			p.row = make([]int32, d)
			for i := range d {
				p.coef[i] = 1 - 2*int64(i%2)
				p.row[i] = int32(i % m)
			}
			q := p.Pack()
			want := uint64(16 + d*idWidth(d))
			if q.Stats().PayloadBytes != want || q.Stats().ResidualRows != rows || q.Stats().NonUnits != 0 {
				t.Fatal(d, rows, q.Stats(), want)
			}
			checkPackProduct(t, q, p.coef, rng)
		}
	}
}
