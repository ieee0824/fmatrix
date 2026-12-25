//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestScanIntrinsic(t *testing.T) {
	cases := [][][]uint16{
		{nil, {1}, {1, 2, 3}, nil, {0, 1, 3, 5}, {1, 2, 3, 4, 5}, {3, 4}, nil},
		{{0, 65535}, {65535}, nil, nil, {1, 2, 3}, {3}, {0, 4, 5, 6}},
		scanExtendedRows(255, 255), scanExtendedRows(256, 7), scanExtendedRows(0, 456),
		scanExtendedRows(512, 319), {scanRange(0, 65534)},
	}
	for i, rows := range cases {
		z, want := scanTerms(rows, 1<<16)
		z = zipBounded(t, z)
		dst := zipBounded(t, make([]int32, len(want)))
		for _, both := range []bool{false, true} {
			p := testScan(t, rows, 1<<16, both)
			p.spans = zipBounded(t, p.spans)
			p.code = zipBounded(t, p.code)
			for j := range dst {
				dst[j] = ^want[j]
			}
			restoreScans4(&dst[0], &z[0], &p.code[0], &p.spans[0], len(p.spans))
			if !slices.Equal(dst, want) {
				t.Fatal("guarded sequence", i, both, dst, want)
			}
		}
	}
}

func TestScanAssemblyMasks(t *testing.T) {
	rng := rand.New(rand.NewPCG(8232, 947))
	nreverse, nwide, segments := 0, 0, 0
	for trial := range 512 {
		m, d := rng.IntN(51)+7, rng.IntN(100)+7
		if trial%8 == 0 {
			d = 1600
		}
		rows := make([][]uint16, m)
		for i := range rows {
			keep := rng.IntN(8)
			for j := range d {
				if rng.IntN(7) < keep {
					rows[i] = append(rows[i], uint16(j))
				}
			}
		}
		p := testScan(t, rows, d, true)
		nreverse += p.Reversed()
		nwide += (len(p.code) - len(rows) - p.Reads()) / 2
		segments += p.Spans()
		z, want := scanTerms(rows, d)
		dst := make([]int32, len(want)+8)
		for j := range dst {
			dst[j] = 42424242
		}
		restoreScans4(&dst[4], &z[0], &p.code[0], &p.spans[0], p.Spans())
		if !slices.Equal(dst[4:len(dst)-4], want) {
			t.Fatal("scan", trial)
		}
		for d := range 4 {
			if dst[d] != 42424242 || dst[len(dst)-1-d] != 42424242 {
				t.Fatal("guard")
			}
		}
	}
	if nreverse == 0 || nwide == 0 || segments <= 512 {
		t.Fatal("coverage")
	}
	t.Log("backward spans, extended row counts, total spans", nreverse, nwide, segments)
}

func guardScan(t *testing.T, q *Factors4, b []int8, dst []int32, w []uint32, expected []int32) {
	t.Helper()
	for _, both := range []bool{false, true} {
		p, err := q.ScanReferences(both)
		if err != nil || p.WorkLen4() != q.WorkLen4() {
			t.Fatal("scan plan", err)
		}
		p.code = zipBounded(t, p.code)
		p.spans = zipBounded(t, p.spans)
		for _, fn := range []func([]int32, []int8, []uint32) error{p.Mul4, p.MulGo4} {
			for i, v := range expected {
				dst[i] = ^v
			}
			for i := range w {
				w[i] = 0x1234fedc
			}
			if err := fn(dst, b, w); err != nil || !slices.Equal(dst, expected) {
				t.Fatal("guarded product", both, err)
			}
			if (len(w) > 0 && fn(dst, b, w[1:]) != ErrShape) || fn(dst[1:], b, w) != ErrShape || fn(dst, b[1:], w) != ErrShape {
				t.Fatal("scan shape")
			}
			if testing.AllocsPerRun(3, func() { _ = fn(dst, b, w) }) != 0 {
				t.Fatal("scan product allocated")
			}
		}
	}
}
