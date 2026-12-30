package orbit

import (
	"slices"
	"testing"
)

func spaceCheck(t *testing.T, a []int64, m, n int, labels []int, g int, opt SpaceOptions) (*Packed, SpaceStats) {
	t.Helper()
	p, st, err := CompileSpace(a, m, n, labels, g, opt)
	if err != nil {
		t.Fatal(err)
	}
	price := func(q *Packed) uint64 {
		c := q.RetainedBytes()
		if opt.PayloadOnly {
			c = q.Stats().PayloadBytes
		}
		return c + 8*uint64(q.WorkLen(opt.WorkWidth))
	}
	if st.Branches <= 0 || st.Bytes != price(p) || st.LowerBytes > st.Bytes || opt.Top == 0 && !st.Exact() {
		t.Fatal("certificate", st, price(p))
	}
	u, err := CompileUnits(a, m, n, labels, g, UnitOptions{Search: Exact, NoSigns: opt.NoSigns})
	if err != nil || st.LowerBytes > price(u) {
		t.Fatal("arithmetic control", st, err)
	}
	for _, width := range []int{1, 4} {
		// Exercise overlap as well as the signed wrapping product.
		buf := make([]int64, max(m, n)*width)
		x := buf[:n*width]
		for j := range x {
			x[j] = int64(uint64(j+1) * 0x9e3779b97f4a7c15)
		}
		x[0] = -1 << 63
		if width > 1 {
			x[1], x[2] = 1, 1<<63-1
		}
		want := make([]int64, m*width)
		for i, c := range a {
			for j := range width {
				want[(i/n)*width+j] += int64(uint64(c) * uint64(x[(i%n)*width+j]))
			}
		}
		if err := p.Mul(buf[:len(want)], x, width, make([]int64, p.WorkLen(width))); err != nil ||
			!slices.Equal(buf[:len(want)], want) {
			t.Fatal("product", width, st, err)
		}
	}
	return p, st
}

func TestSpaceArithmeticTradeoff(t *testing.T) {
	for _, tc := range []struct {
		a                  []int64
		m, n, g            int
		labels             []int
		oldBytes, newBytes uint64
		oldOps, newOps     int
	}{
		{[]int64{17, 17, 17, 17}, 1, 4, 0, nil, 42, 24, 5, 8},
		{[]int64{7, 7, 7, 8}, 4, 1, 1, nil, 35, 24, 3, 8},
		{[]int64{17, -2, 17, -2}, 4, 1, 2, []int{0, 1, 0, 1}, 36, 24, 4, 8},
	} {
		u, err := CompileUnits(tc.a, tc.m, tc.n, tc.labels, tc.g, UnitOptions{Search: Exact})
		if err != nil {
			t.Fatal(err)
		}
		p, _ := spaceCheck(t, tc.a, tc.m, tc.n, tc.labels, tc.g, SpaceOptions{})
		m1, a1 := u.Operations()
		m2, a2 := p.Operations()
		if u.Stats().PayloadBytes != tc.oldBytes || p.Stats().PayloadBytes != tc.newBytes ||
			m1+a1 != tc.oldOps || m2+a2 != tc.newOps {
			t.Fatal(tc, u.Stats(), p.Stats())
		}
	}
	// Keeping one bias for sixteen equal rows saves 30 payload bytes.
	// At four lanes that bias requires an additional 32 work bytes.
	a := slices.Repeat([]int64{17}, 16)
	small, _ := spaceCheck(t, a, 16, 1, nil, 1, SpaceOptions{})
	total, _ := spaceCheck(t, a, 16, 1, nil, 1, SpaceOptions{WorkWidth: 4})
	if small.Stats().PayloadBytes != 18 || total.Stats().PayloadBytes != 48 ||
		small.WorkLen(4) != 8 || total.WorkLen(4) != 4 {
		t.Fatal(small.Stats(), total.Stats())
	}
}

func TestSpaceIndexStep(t *testing.T) {
	for _, tc := range []struct {
		m     int
		bytes uint64
	}{{256, 528}, {257, 787}} {
		a := make([]int64, tc.m)
		labels := make([]int, tc.m)
		for i := range a {
			labels[i] = i % 2
			a[i] = [...]int64{17, -2}[labels[i]]
		}
		p, st := spaceCheck(t, a, tc.m, 1, labels, 2, SpaceOptions{PayloadOnly: true})
		mul, add := p.Operations()
		if st.Bytes != tc.bytes || mul+add != 2*tc.m {
			t.Fatal(tc, st, mul, add)
		}
	}
}

func TestSpaceSigned(t *testing.T) {
	for _, tc := range []struct {
		rows    []int64
		noSigns bool
		bytes   uint64
	}{
		{slices.Repeat([]int64{0, 128}, 17), false, 67},
		{slices.Repeat([]int64{1000, -1000}, 20), false, 84},
		{slices.Repeat([]int64{1000, -1000}, 20), true, 152},
		{make([]int64, 16), true, 0},
	} {
		_, st := spaceCheck(t, tc.rows, len(tc.rows)/2, 2, nil, 0, SpaceOptions{
			PayloadOnly: true, NoSigns: tc.noSigns,
		})
		if st.Bytes != tc.bytes {
			t.Fatal(tc, st)
		}
	}
	// Full-word endpoints, zero rows, duplicate columns and groups.
	a := []int64{-1 << 63, 1<<63 - 1, -1, 1, -128, 128, 0, 127, 127, 0, 0, 0}
	spaceCheck(t, a, 4, 3, []int{0, 1, 0, 1}, 2, SpaceOptions{WorkWidth: 1})
	spaceCheck(t, a, 4, 3, nil, 1, SpaceOptions{})
}

func TestSpaceTop(t *testing.T) {
	a := append([]int64{80, -1, -128, -128, 1, 80},
		slices.Repeat([]int64{20000000000, 5000000000, 200000000}, 5)...)
	labels := []int{0, 0, 1, 1, 1, 1, 1}
	for r := 0; r <= 3; r++ {
		_, st := spaceCheck(t, a, 7, 3, labels, 2, SpaceOptions{PayloadOnly: true, Top: r})
		if st.LowerBytes > 113 || st.Bytes < 113 || r != 1 && st.Bytes != 113 ||
			(st.Bytes-113)*uint64(r)*21 > 113*16 {
			t.Fatal(r, st)
		}
	}
}

func TestSpaceTopGap(t *testing.T) {
	// The best single frequent choice misses the virtual zero. Unlike
	// the 113-byte example above, repacking does not close this gap.
	a := append([]int64{0, 1, 127, -128, 127, 127},
		slices.Repeat([]int64{128, 0, 3000000000}, 4)...)
	for r, want := range []uint64{99, 109, 99} {
		_, st := spaceCheck(t, a, 6, 3, []int{0, 0, 1, 1, 1, 1}, 2,
			SpaceOptions{PayloadOnly: true, Top: r})
		if st.LowerBytes != 99 || st.Bytes != want {
			t.Fatal(r, st)
		}
	}
}

func TestSpaceErrors(t *testing.T) {
	for _, opt := range []SpaceOptions{{Top: -1}, {WorkWidth: -1}, {WorkWidth: maxElements + 1}} {
		if _, _, err := CompileSpace([]int64{1}, 1, 1, nil, 1, opt); err != ErrShape {
			t.Fatal(opt, err)
		}
	}
	if _, _, err := CompileSpace([]int64{1, 2}, 2, 1, []int{0, 0}, 2, SpaceOptions{}); err != ErrShape {
		t.Fatal("missing group", err)
	}
	if _, _, err := CompileSpace(make([]int64, 513), 1, 513, nil, 0, SpaceOptions{}); err != ErrSpaceLimit {
		t.Fatal("column limit", err)
	}
	a := slices.Repeat([]int64{4, 4}, 8)
	labels := []int{0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7}
	if _, _, err := CompileSpace(a, 16, 1, labels, 8, SpaceOptions{}); err != ErrSpaceLimit {
		t.Fatal("branch limit", err)
	}
	spaceCheck(t, a, 16, 1, labels, 8, SpaceOptions{Top: 1})
}
