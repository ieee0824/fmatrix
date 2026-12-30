package main

import (
	"math"
	"math/bits"
	"testing"
)

// Rows are scanned once. A fresh dictionary maps (old ID, full word)
// to an exact class ID at the current row. A negative box skips the row.
func denseIDs(columns [][]uint64, boxes []int, l int) []int {
	n := len(columns)
	ids := make([]int, l*n)
	for i, b := range boxes {
		if b < 0 {
			continue
		}
		f := make(map[[2]uint64]int)
		for j, col := range columns {
			off := b*n + j
			key := [2]uint64{uint64(ids[off]), col[i]}
			if _, ok := f[key]; !ok {
				f[key] = len(f)
			}
			ids[off] = f[key]
		}
	}
	return ids
}

func TestDenseBoxIDs(t *testing.T) {
	const high = uint64(1) << 63
	cols := [][]uint64{
		{0, 1, high, 4}, {0, 1, high, 4}, {0, 2, high, 3},
		{high, 1, 0, 4}, {0, ^uint64(0), high, 4},
	}
	for code := range 256 { // each of the four rows: absent or in one of three boxes
		boxes := make([]int, 4)
		for i := range boxes {
			boxes[i] = (code>>(2*i))&3 - 1
		}
		id := denseIDs(cols, boxes, 3)
		if len(id) != 3*len(cols) {
			t.Fatal("incorrect ID table size")
		}
		for i, x := range cols {
			for j, y := range cols[:i] {
				mask, got := 0, 0
				for r, b := range boxes {
					if b >= 0 && x[r] != y[r] {
						mask |= 1 << b
					}
				}
				for b := range 3 {
					if id[b*len(cols)+i] != id[b*len(cols)+j] {
						got |= 1 << b
					}
				}
				if got != mask {
					t.Fatalf("lost difference: positions=%v, pair=%d,%d", boxes, i, j)
				}
			}
		}
	}
}

func densePow(a, k int) int64 {
	z := int64(1)
	for range k {
		z *= int64(a)
	}
	return z
}

// Enumerate one complete allocation, then convolve independent copies.
// All counts and cross-products here are below 2^48.
func TestDensePlacementTail(t *testing.T) {
	cases := 0
	for l := 2; l <= 5; l++ {
		for j := 1; j <= 5; j++ {
			one := make([]int64, j+1)
			for code := range int(densePow(l, j)) {
				mask, z := uint(0), code
				for range j {
					mask |= 1 << (z % l)
					z /= l
				}
				one[j-bits.OnesCount(mask)]++
			}
			hist := []int64{1}
			for b := 1; b <= 3; b++ {
				n := b * j
				next := make([]int64, n+1)
				for i, x := range hist {
					for k, y := range one {
						next[i+k] += x * y
					}
				}
				hist = next
				choose := int64(1)
				tail := densePow(l, n)
				for q := 1; q <= n; q++ {
					tail -= hist[q-1]
					choose = choose * int64(n-q+1) / int64(q)
					limit := choose * densePow(j-1, q) * densePow(l, n-q)
					if tail < 0 || tail > limit {
						t.Fatalf("L=%d J=%d B=%d q=%d: %d > %d", l, j, b, q, tail, limit)
					}
					cases++
				}
			}
		}
	}
	if cases != 360 {
		t.Fatal(cases)
	}
}

// The finite check conditions on the good sampling and allocation
// events. The lower bound must survive clamping a large distance and
// adding more mismatching rows. k is the ceiling of K*t.
func TestDenseClampedDistance(t *testing.T) {
	checked := 0
	for _, e := range []int{8, 11, 16} { // eta=1/e
		for _, a := range []int{2, 3, 7, 16} { // K=a/2
			for threshold := 1; threshold <= 80; threshold++ {
				k := (a*threshold + 1) / 2
				for _, inv := range []int{1, 2, 4, 8} { // p=1/inv
					for d := 0; d <= k+3; d++ {
						w := min(d, k)
						lo := max(0, 2*e*w-threshold)
						hi := 2*e*w + threshold
						step := 2 * e * inv
						for j := (lo + step - 1) / step; j <= hi/step; j++ {
							// At most eta/(4K) of j can be lost to collisions.
							// Multiply the lower inequality by 2*a*e.
							if (2*a*e-1)*inv*j < 2*a*(e*w-threshold) {
								t.Fatal("lower", e, a, threshold, inv, d, j)
							}
							if 2*d <= a*threshold && e*inv*j > e*d+threshold {
								t.Fatal("upper", e, a, threshold, inv, d, j)
							}
							checked++
						}
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("empty scalar test")
	}
}

func TestDenseCoordinateCollision(t *testing.T) {
	for _, p := range []int{2, 14, 512} {
		h := bits.Len(uint(p - 1))
		for _, c := range []float64{1.125, 1.5, 2, 4} {
			for i := 0; i <= 320; i++ {
				u := float64(i) / 4
				f := int(math.Floor(c*u)) + 1
				if f == 1 {
					if u >= 1 {
						t.Fatal("zero-distance grouping")
					}
					continue
				}
				scale := int64(1) << bits.Len(uint(16*p*f*(h+2)-1))
				v, k := scale, 0
				for int64(p)*v > scale {
					for range f {
						v -= v / int64(f)
					}
					k++
					if k > h+1 {
						t.Fatal("rounding did not terminate")
					}
				}
				base := 1 - 1/float64(f)
				near := math.Pow(base, math.Floor(u)*float64(k))
				far := math.Pow(base, float64(f*k))
				if near+1e-12 < math.Pow(16*float64(p), -1/c) || far > 1/float64(p)+1e-12 {
					t.Fatal("collision bounds", c, p, u, f, near, far)
				}
			}
		}
	}
}

// Numerical cross-check only. The general construction can upper-round
// its constants conservatively. Do not allocate the nominal box table.
func TestDenseBudget(t *testing.T) {
	const m, n, eta, beta, c = 1024., 1024., 0.125, 0.125, 2.
	x, points, p := 4*m*n, 2*n, eta/(1+eta)
	r := 1 + math.Ceil(math.Log(1/eta)/p)
	stages := 1 + math.Ceil(math.Log(m)/math.Log1p(eta))
	u := 128 * r * stages * points * points * math.Pow(1+math.Ceil(math.Log2(n)), 2)
	ell := math.Ceil(math.Log2(u * x / eta))
	k := c*(1+eta) + 2*eta
	h := math.Ceil(80 * k * ell / (eta * eta))
	j := math.Ceil(3 * k * h)
	lambda := eta / (4 * k)
	b := math.Ceil(ell / (lambda * beta * math.Floor(math.Log2(x))))
	l := math.Ceil(4 * j / lambda * math.Exp2(math.Ceil(beta*math.Ceil(math.Log2(x)))))
	if r != 20 || stages != 60 || ell != 72 || h != 921600 ||
		b != 2095 || l != 17694720000 || b*l != 37070438400000 {
		t.Fatal(r, stages, ell, h, b, l, b*l)
	}
	if b*l < m || beta+1/c >= 1-beta {
		t.Fatal("expected uncompressed fallback with strict asymptotic slack")
	}
	// Every candidate set is generated on the nested subsample for its
	// dyadic level, reusing each level for all thresholds assigned to it.
	for _, h0 := range []int{1, 5, 16, 37, 1025} {
		p, mass := 1., 1.
		for threshold := 1; threshold <= int(m); threshold++ {
			for p*float64(threshold) > float64(h0) {
				p *= 0.5
				mass += p
			}
			if threshold > h0 && 2*p*float64(threshold) <= float64(h0) {
				t.Fatal("too few expected rows")
			}
		}
		if mass >= 2 {
			t.Fatal("dyadic scan budget")
		}
	}
}
