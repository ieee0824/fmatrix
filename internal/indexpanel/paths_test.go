//go:build !armprobe

package indexpanel

import (
	"math/rand"
	"testing"
)

// Independently enumerate all label bits. Among all optima the largest
// first masks and smallest second masks must occur together.
func pathOracle(a []int8, k int, l, r []byte, n, m int) (int, [2][]peelMask) {
	best := 0
	terms := [2][]peelMask{make([]peelMask, n), make([]peelMask, m)}
	for h := range k {
		value, first, last := len(l)*2+1, 0, 0
		for both := 0; both < 1<<(n+m); both++ {
			cost := 0
			for e, i := range l {
				err := int(a[e*k+h]) - (both >> i & 1) - (both >> (n + int(r[e])) & 1)
				if err < 0 {
					err = -err
				}
				cost += err
			}
			if cost < value {
				value, first, last = cost, both, both
			} else if cost == value {
				first |= both
				last &= both
			}
		}
		best += value
		for i := range n {
			if first>>i&1 != 0 {
				terms[0][i].set(h)
			}
		}
		for j := range m {
			if last>>(n+j)&1 != 0 {
				terms[1][j].set(h)
			}
		}
	}
	return best, terms
}

func checkPathCut(t *testing.T, a []int8, k int, l, r []byte, n, m int) int {
	t.Helper()
	want, terms := pathOracle(a, k, l, r, n, m)
	rows, active, err := peelRows(a, len(l), k)
	var g repairGraph
	if err != nil || !g.build(rows, active, l, r) {
		t.Fatal("graph", err)
	}
	for _, limit := range []int{0, max(0, want-1), want} {
		got, ok := g.solve(limit)
		if got > want || (ok && got != want) || (!ok && got <= limit) || ok != (want <= limit) {
			t.Fatal("cut", got, ok, want, limit, l, r, a)
		}
		if !ok {
			continue
		}
		for side, q := range terms {
			for i, term := range q {
				if g.sides[side].terms[i] != term {
					t.Fatal("extremal assignment", side, i, term, g.sides[side].terms[i])
				}
			}
		}
	}
	return want
}

func TestPathExhaustive(t *testing.T) {
	total := 0
	for trial := 0; trial < 6561; trial++ {
		var a []int8
		var left, right []byte
		v := trial
		var seen [2][2]bool
		for label := range 8 {
			for j := 0; j < v%3; j++ {
				x, y := byte(label>>2), byte(label>>1&1)
				seen[0][x], seen[1][y] = true, true
				left = append(left, x)
				right = append(right, y)
				a = append(a, int8(label&1), 0, 0, 0, 0, 0, 0, 0)
			}
			v /= 3
		}
		if len(a) == 0 {
			continue
		}
		n := [2]int{2, 2}
		for side, codes := range [2][]byte{left, right} {
			if !seen[side][0] || !seen[side][1] {
				clear(codes)
				n[side] = 1
			}
		}
		checkPathCut(t, a, 8, left, right, n[0], n[1])
		total++
	}
	if total != 6560 {
		t.Fatal(total)
	}
}

func checkPathProduct(t *testing.T, p *PathPlan, a []int8, k int, seed int64) {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	b := make([]int8, 4*k)
	dst := make([]int32, 4*len(a)/k)
	work := make([]uint32, p.WorkLen4())
	for j := range k {
		b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(rng.Intn(256)-128), int8(rng.Intn(256)-128)
	}
	for range 2 {
		for j := range work {
			work[j] = 0xabcd1234
		}
		for j := range dst {
			dst[j] = 0x12345
		}
		if err := p.Mul4(dst, b, work); err != nil {
			t.Fatal(err)
		}
		for i := range len(a) / k {
			var want [4]int32
			for j, x := range a[i*k : (i+1)*k] {
				if x == 0 {
					continue
				}
				for d := range want {
					want[d] += int32(b[4*j+d])
				}
			}
			for d, v := range want {
				if dst[4*i+d] != v {
					t.Fatal("product", i, d, dst[4*i+d], v)
				}
			}
		}
		for i := range b {
			b[i] = int8(rng.Intn(256) - 128)
		}
	}
	if p.Mul4(dst[:len(dst)-1], b, work) != ErrShape || p.Mul4(dst, b, work[:len(work)-1]) != ErrShape ||
		p.Mul4(dst, b[1:], work) != ErrShape {
		t.Fatal("shape")
	}
	if n := testing.AllocsPerRun(2, func() { _ = p.Mul4(dst, b, work) }); n != 0 {
		t.Fatal("allocations", n)
	}
}

func TestPathLabels(t *testing.T) {
	rng := rand.New(rand.NewSource(202612282725))
	for trial := range 330 {
		m, k := 4+rng.Intn(17), 8*(1+rng.Intn(16))
		n, h := 1+rng.Intn(4), 1+rng.Intn(4)
		l, r := make([]byte, m), make([]byte, m)
		a := make([]int8, m*k)
		for i := range m {
			l[i], r[i] = byte(rng.Intn(n)), byte(rng.Intn(h))
			if i < n {
				l[i] = byte(i)
			}
			if i < h {
				r[i] = byte(i)
			}
		}
		rng.Shuffle(m, func(i, j int) { l[i], l[j] = l[j], l[i] })
		rng.Shuffle(m, func(i, j int) { r[i], r[j] = r[j], r[i] })
		for i := range a {
			a[i] = int8(rng.Intn(2))
		}
		want := checkPathCut(t, a, k, l, r, n, h)
		p, count, err := PackPaths(a, m, k, l, r, want, DuoMode(trial%6))
		if err != nil || p == nil || count != want || p.Corrections() != want {
			t.Fatal("encode", trial, count, want, err)
		}
		clear(l)
		clear(r)
		checkPathProduct(t, p, a, k, int64(trial))
	}
}

func TestPathEndpoints(t *testing.T) {
	if testing.Short() {
		t.Skip("full 16-bit row range")
	}
	const m, k = 65536, 128
	l, r := make([]byte, m), make([]byte, m)
	a := make([]int8, m*k)
	for i := range m {
		l[i], r[i] = byte(i), byte(i>>8)
		if (l[i] == 255) != (r[i] == 255) {
			for j := range k {
				a[i*k+j] = 1
			}
		}
	}
	// Both full masks are selected at row 65535. The all-negative
	// lane hits exactly -32768 before two subtractions per column.
	p, count, err := PackPaths(a, m, k, l, r, 2*k, DuoEarly)
	if err != nil || p == nil || count != 2*k || len(p.fix) != 2*k+1 || p.fix[0] != 0 {
		t.Fatal("double", count, err)
	}
	var events [128]int
	for _, x := range p.fix[1:] {
		if x>>8 != 65535 {
			t.Fatal("last row", x)
		}
		events[x&127]++
	}
	for _, v := range events {
		if v != 2 {
			t.Fatal("last column")
		}
	}
	checkPathProduct(t, p, a, k, 17)
}

func TestPathLimits(t *testing.T) {
	a := make([]int8, 16)
	l := []byte{0, 0}
	for _, c := range [][]byte{nil, {0}, {0, 2}, {1, 1}, {0, 1, 2}} {
		if _, _, err := PackPaths(a, 2, 8, c, l, 0, DuoBase); err != ErrShape {
			t.Fatal("labels", c)
		}
	}
	if _, _, err := PackPaths(a, 2, 8, l, l, -1, DuoBase); err != ErrShape {
		t.Fatal("limit")
	}
	if _, _, err := PackPathTags(a, 2, 8, 0, 7); err != ErrShape {
		t.Fatal("mode")
	}
	p, cost, err := PackPathTags(a, 2, 8, 0, DuoIssue)
	if err != nil || p == nil || cost != 0 || p.Corrections() != 0 || p.Bytes() <= 4 {
		t.Fatal("all zero")
	}
	checkPathProduct(t, p, a, 8, 0)
	a[0] = 1
	if q, b, e := PackPaths(a, 2, 8, l, l, 0, DuoEarly); q != nil || b != 1 || e != nil {
		t.Fatal("bound", q, b, e)
	}
	a[0] = 2
	if _, _, err := PackPathTags(a, 2, 8, 0, DuoBase); err != ErrShape {
		t.Fatal("binary")
	}
	a = make([]int8, 257*24)
	for i := range 257 {
		for j := range 9 {
			a[i*24+8+j] = int8(i >> j & 1)
		}
	}
	if q, b, e := PackPathTags(a, 257, 24, 0, DuoBase); q != nil || b != -1 || e != nil {
		t.Fatal("overflow", q, b, e)
	}
}
