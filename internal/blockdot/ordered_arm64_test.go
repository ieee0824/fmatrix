//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/roworder"
)

func orderTest(t *testing.T, rows [][]uint16, classes int, plan roworder.Plan, guarded bool) {
	t.Helper()
	q := refExample(rows, classes)
	p, err := q.OrderReferences(plan)
	if err != nil || p.left.ids != nil || p.left.ends != nil || p.Bytes() < 4*len(rows)+2*p.reads {
		t.Fatal("order pack", err)
	}
	z, want := scanTerms(rows, classes)
	dst := slices.Clone(want)
	if guarded {
		dst = zipBounded(t, dst)
		z = zipBounded(t, z)
		p.desc = zipBounded(t, p.desc)
		p.data = zipBounded(t, p.data)
	}
	for _, f := range []func([]int32, []int32) error{p.RestoreGo4, p.Restore4} {
		for i := range want {
			dst[i] = ^want[i]
		}
		if f(dst, z) != nil || !slices.Equal(dst, want) {
			t.Fatal("bad restore", classes, p.desc[:min(len(p.desc), 10)])
		}
	}
}

func specified(rows [][]uint16, perm []int, firstOnly bool) roworder.Plan {
	var p roworder.Plan
	var before []uint16
	for j, i := range perm {
		start := j == 0 || !firstOnly && j%4 == 0
		if start {
			before = nil
		}
		a, b := roworder.Changes(before, rows[i])
		p.Reads += int64(a + b)
		p.Visits = append(p.Visits, roworder.Visit{Row: i, Start: start})
		before = rows[i]
	}
	return p
}

func TestOrderedLimits(t *testing.T) {
	for _, n := range []int{0, 1, 126, 127, 128, 255, 256, 32767, 32768, 65534} {
		for _, m := range []int{0, 1, 253, 254, 255, 256, 32768} {
			if n+m > 65536 || n+m == 0 {
				continue
			}
			rows := [][]uint16{scanRange(0, n), scanRange(n, m), nil, {65535}, {65535}}
			orderTest(t, rows, 65536, specified(rows, []int{0, 1, 3, 4, 2}, true), true)
		}
	}
	rows := make([][]uint16, 65536)
	rows[65535] = []uint16{0, 65535}
	orderTest(t, rows, 65536, roworder.Fixed(rows, nil, false), true)
	for _, v := range []roworder.Plan{
		{}, {Visits: []roworder.Visit{{Row: 0}}, Reads: 1}, {Visits: []roworder.Visit{{Row: 1, Start: true}}, Reads: 1},
		{Visits: []roworder.Visit{{Row: 0, Start: true}}, Reads: 0},
	} {
		if _, err := refExample([][]uint16{{0}}, 1).OrderReferences(v); err == nil {
			t.Fatal("accepted bad visit", v)
		}
	}
}

func TestOrderedPermutations(t *testing.T) {
	r := rand.New(rand.NewPCG(812, 449))
	for it := 0; it < 512; it++ {
		rows := make([][]uint16, 2+r.IntN(64))
		n := 1 + r.IntN(100)
		if it%16 == 0 {
			n = 1024
		}
		for i := range rows {
			for j := range n {
				if r.IntN(4) == 0 {
					rows[i] = append(rows[i], uint16(j))
				}
			}
		}
		if len(rows[0]) == 0 {
			rows[0] = []uint16{0}
		}
		orderTest(t, rows, n, specified(rows, r.Perm(len(rows)), false), false)
		q := refExample(rows, n)
		span, err := q.ScanReferences(true)
		if err != nil {
			t.Fatal(err)
		}
		orderTest(t, rows, n, span.OrderPlan(), false)
	}
}

func TestOrderedMultiply(t *testing.T) {
	r := rand.New(rand.NewPCG(3985, 614))
	for s := 0; s < 32; s++ {
		m, k := 11, 4*(s+1)
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range a {
			if s > 0 && r.IntN(3) == 0 {
				a[j] = int8(r.Uint32())
			}
		}
		for j := range b {
			b[j] = int8(r.Uint32())
		}
		q, err := PackFactors4(a, m, k, RightPaired8)
		if err != nil {
			t.Fatal(err)
		}
		rows := q.OrderRows()
		g := roworder.Build(rows)
		plan := g.Optimize(rows, 12, 14)
		p, err := q.OrderReferences(plan.Plan)
		if err != nil {
			t.Fatal(err)
		}
		dst, want := make([]int32, 4*m), make([]int32, 4*m)
		for i := range m {
			for j := range k {
				for d := range 4 {
					want[i*4+d] += int32(a[i*k+j]) * int32(b[j*4+d])
				}
			}
		}
		w := make([]uint32, p.WorkLen4())
		if p.Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
			t.Fatal("full", s)
		}
		if n := testing.AllocsPerRun(5, func() {
			if p.Mul4(dst, b, w) != nil {
				panic("shape")
			}
		}); n != 0 {
			t.Fatal(n)
		}
		z, err := q.Partial4(b, w)
		if err != nil {
			t.Fatal(err)
		}
		for i := range dst {
			dst[i] = ^want[i]
		}
		if p.Restore4(dst, z) != nil || !slices.Equal(dst, want) {
			t.Fatal("parts", s)
		}
		if p.Mul4(dst[:1], b, w) == nil || p.Mul4(dst, b[1:], w) == nil || p.Restore4(dst, z[:0]) == nil && len(z) > 0 {
			t.Fatal("accepted short buffer")
		}
	}
}
