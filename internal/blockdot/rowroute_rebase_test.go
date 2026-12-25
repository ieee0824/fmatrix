//go:build chainbench || armprobe

package blockdot

import "testing"

// Count only additions/subtractions for restoration, changing coordinates
// and accumulating the slabs. An entire equal-parent run needs one restore.
func rebaseCost(p *CompactRoute4) (runs, ops int) {
	m := p.q.m
	ops = 4 * (len(p.q.desc) - m)
	var old []uint32
	for h := 0; h < len(p.q.desc); h += m {
		tags := p.q.desc[h : h+m]
		if h != 0 && sameRouteParents(old, tags) {
			continue
		}
		runs++
		for _, t := range tags {
			if t>>28 != 0 {
				ops += 4
				if h != 0 {
					ops += 4
				}
			}
		}
		old = tags
	}
	return
}

func TestRowRouteRebaseOverflow(t *testing.T) {
	const m, k, split = 2, 131071, 15 * 8192
	a, b := make([]int8, m*k), make([]int8, 4*k)
	for j := range k {
		a[j], a[k+j] = -128, 127
		if j >= split {
			a[k+j] = -128
		}
		b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, -1, 1
	}
	p, err := PackCompactRoute4(a, m, k, 1, RowRouteBytes)
	if err != nil {
		t.Fatal(err)
	}
	// Both large independent sums fit int32, but their difference
	// in the new tree is +/-4,010,803,200 in lane zero.
	if runs, ops := rebaseCost(p); runs != 2 || ops != 128 || p.Stats().Links != 1 {
		t.Fatal(runs, ops, p.Stats())
	}
	var y [4 * m]int32
	if err := p.MulRebased4(y[:], b); err != nil {
		t.Fatal(err)
	}
	for i := range m {
		for d := range 4 {
			var sum int64
			for j := range k {
				sum += int64(a[i*k+j]) * int64(b[4*j+d])
			}
			if int64(y[i*4+d]) != sum {
				t.Fatal(i, d, y[i*4+d], sum)
			}
		}
	}
}

func TestRowRouteRebaseSameParents(t *testing.T) {
	const m, k = 3, 8192 * 3
	a, b := make([]int8, m*k), make([]int8, k*4)
	for j := range k {
		for i := range m {
			a[i*k+j] = int8(j/8192 + 1)
		}
		for d := range 4 {
			b[4*j+d] = int8(j*7 + d)
		}
	}
	// Payload sizes and signs may change while all parents stay fixed.
	for i := range m {
		a[i*k+8192] = 0
		a[i*k+8192+2] = 0
	}
	p, err := PackCompactRoute4(a, m, k, 2, RowRouteBytes)
	if err != nil {
		t.Fatal(err)
	}
	if runs, ops := rebaseCost(p); runs != 1 || ops != 32 || p.Stats().Links != 6 {
		t.Fatal(runs, ops, p.Stats())
	}
	var y [m * 4]int32
	if err := p.MulRebased4(y[:], b); err != nil {
		t.Fatal(err)
	}
	for d, x := range oracle4(a, b, m, k) {
		if y[d] != x {
			t.Fatal(d, x, y[d])
		}
	}
}
