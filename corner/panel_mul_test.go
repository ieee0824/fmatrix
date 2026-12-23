package corner

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func panelPair(t *testing.T, l, r *Stream, h, w int) PanelPlan {
	t.Helper()
	a, _ := l.Split(h)
	b, _ := r.Split(w)
	p, err := JoinPanels(a, b)
	if err != nil || p.Bytes() != a.Bytes()+b.Bytes() {
		t.Fatal(err)
	}
	return p
}

func checkPanelProduct(t *testing.T, p PanelPlan, want []int64) {
	t.Helper()
	m, _, n := p.Dims()
	nw, nz := p.WorkLen()
	work, words := make([]WordSlot, nw+2), make([]uint32, nz+2)
	out, carry := make([]int64, len(want)+2), make([]int64, p.VisitLen()+2)
	for i := range work {
		work[i].at = -1
	}
	for i := range words {
		words[i] = 0xf00d
	}
	for i := range out {
		out[i] = -123
	}
	for i := range carry {
		carry[i] = -19
	}
	w, z, s, dst := work[1:nw+1], words[1:nz+1], carry[1:len(carry)-1], out[1:len(out)-1]
	if err := p.Mul(dst, w, z); err != nil || !slices.Equal(dst, want) {
		t.Fatal("mul", err, dst[:min(24, len(dst))], want[:min(24, len(dst))])
	}
	clear(dst)
	next := make([]int, m)
	err := p.Visit(w, z, s, func(i, j int, values []int64) error {
		if i < 0 || i >= m || j != next[i] || j+len(values) > n || len(values) == 0 || cap(values) != len(values) {
			t.Fatal("sequence", m, n, i, j, len(values))
		}
		copy(dst[i*n+j:], values)
		next[i] += len(values)
		return nil
	})
	if err != nil || !slices.Equal(dst, want) || slices.Min(next) != n {
		t.Fatal("visit", err, next)
	}
	if work[0].at != -1 || work[nw+1].at != -1 || words[0] != 0xf00d || words[nz+1] != 0xf00d ||
		out[0] != -123 || out[len(out)-1] != -123 || carry[0] != -19 || carry[len(carry)-1] != -19 {
		t.Fatal("guard")
	}
	stop := errors.New("stop")
	calls := 0
	fn := func(int, int, []int64) error { calls++; return stop }
	if p.Visit(w, z, s, fn) != stop || calls != 1 || p.Visit(w, z, s[:len(s)-1], fn) != ErrShape ||
		p.Visit(w, z, s, nil) != ErrShape || p.Mul(dst[1:], w, z) != ErrShape ||
		nw > 0 && p.Mul(dst, w[1:], z) != ErrShape || nz > 0 && p.Visit(w, z[1:], s, fn) != ErrShape {
		t.Fatal("bounds")
	}
}

func TestPanelCuts(t *testing.T) {
	r := rand.New(rand.NewPCG(82812, 8811))
	for test := range 700 {
		m, k, n := 1+r.IntN(39), 1+r.IntN(31), 1+r.IntN(47)
		random := func(size int, empty bool) []int32 {
			v := make([]int32, size)
			if !empty {
				for i := range v {
					if r.IntN(5) == 0 {
						v[i] = int32(r.IntN(4001) - 2000)
					}
				}
			}
			return v
		}
		x, y := random(m*k, test%23 == 0), random(k*n, test%31 == 0)
		a, _ := Pack(x, m, k)
		b, _ := Pack(y, k, n)
		l, _ := PrepareLeftStream(a)
		o, _ := PrepareRightStream(b)
		want := direct(x, y, m, k, n)
		for _, size := range [][2]int{{1, 1}, {3, 2}, {1 + r.IntN(m), 1 + r.IntN(n)}, {m, n}, {math.MaxInt, 11}} {
			checkPanelProduct(t, panelPair(t, l, o, size[0], size[1]), want)
		}
	}
}

func TestPanelLongAndLarge(t *testing.T) {
	const k = math.MaxInt32
	a, _ := New(4, k, []Entry{{0, 0, 1}, {2, 0, 1}, {3, 0, 1}})
	b, _ := New(k, 3, []Entry{{0, 0, -2}, {0, 2, -2}})
	l, _ := PrepareLeftStream(a)
	r, _ := PrepareRightStream(b)
	want := []int64{-2 * k, -2 * k, -4 * k, -2 * k, -2 * k, -4 * k, -4 * k, -4 * k, -8 * k, -6 * k, -6 * k, -12 * k}
	p := panelPair(t, l, r, 2, 2)
	checkPanelProduct(t, p, want)
	nw, nz := p.WorkLen()
	w, z, s := make([]WordSlot, nw), make([]uint32, nz), make([]int64, p.VisitLen())
	dst := make([]int64, len(want))
	fn := func(int, int, []int64) error { return nil }
	if testing.AllocsPerRun(20, func() {
		if p.Mul(dst, w, z) != nil || p.Visit(w, z, s, fn) != nil {
			panic("product")
		}
	}) != 0 {
		t.Fatal("alloc")
	}
	// A 32 GiB dense output is deliberately never allocated.
	const d = 1 << 16
	large, _ := New(d, d, []Entry{{0, 0, 7}})
	bigL, _ := PrepareLeftStream(large)
	bigR, _ := PrepareRightStream(large)
	u := panelPair(t, bigL, bigR, 48, 48)
	nw, nz = u.WorkLen()
	rows := make([]int64, u.VisitLen())
	if len(rows) != d+48 || u.WorkBytes() >= 1<<17 {
		t.Fatal("scratch")
	}
	stop := errors.New("prefix read")
	count := 0
	err := u.Visit(make([]WordSlot, nw), make([]uint32, nz), rows, func(i, j int, row []int64) error {
		for _, v := range row {
			if v != 49*d {
				t.Fatal(i, j, v)
			}
		}
		count += len(row)
		if j >= 48 && i == 0 {
			return stop
		}
		return nil
	})
	if err != stop || count != 48*49 {
		t.Fatal(err, count)
	}
}
