package main

import (
	"math"
	"slices"
	"testing"
)

// These are finite checks on the reduction in ORBIT_SHIFT.md.
// They do not run the asymptotic data structure.
type shiftPartition struct {
	label             []int
	sets, loss, coeff int
}

func shiftParts(n int) []shiftPartition {
	var parts []shiftPartition
	a := make([]int, n)
	var visit func(int, int)
	visit = func(pos, k int) {
		if pos == n {
			freq := make([]int, k)
			for _, v := range a {
				freq[v]++
			}
			parts = append(parts, shiftPartition{slices.Clone(a), k, n - slices.Max(freq), 0})
			return
		}
		for group := 0; group <= k; group++ {
			a[pos] = group
			visit(pos+1, max(k, group+1))
		}
	}
	visit(0, 0)
	slices.SortStableFunc(parts, func(a, b shiftPartition) int { return b.sets - a.sets })
	for i, p := range parts {
		c := p.loss
		for _, q := range parts[:i] {
			ok := true
			for j, v := range q.label {
				for h := 0; h < j; h++ {
					if q.label[h] == v && p.label[j] != p.label[h] {
						ok = false
						break
					}
				}
				if !ok {
					break
				}
			}
			if ok {
				c -= q.coeff
			}
		}
		parts[i].coeff = c
	}
	return parts
}

// Compare the two columns independently to a reference value per
// block. This check does not consult the partial order used above.
func shiftSame(x, y []uint64, rho shiftPartition) bool {
	var mark [8]bool
	var rx, ry [8]uint64
	for j, q := range rho.label {
		if !mark[q] {
			mark[q] = true
			rx[q] = x[j]
			ry[q] = y[j]
		}
		if x[j]-rx[q] != y[j]-ry[q] {
			return false
		}
	}
	return true
}

func TestShiftExpansion(t *testing.T) {
	want := [][4]int{{}, {1, 0, 0, 0}, {2, 1, 0, 1}, {5, 3, 1, 2}, {15, 10, 7, 7},
		{52, 50, 46, 40}, {203, 336, 331, 286}, {877, 2597, 2591, 2261}}
	total := 0
	for n := 1; n <= 7; n++ {
		parts := shiftParts(n)
		total += len(parts)
		got := [4]int{len(parts)}
		sum := 0
		for _, q := range parts {
			sum += q.coeff
			if q.sets < n {
				got[1] += max(-q.coeff, 0)
				got[2] += max(q.coeff, 0)
			}
		}
		if sum != 0 {
			t.Fatal(n, sum)
		}
		for _, p := range parts {
			x, y := make([]uint64, n), make([]uint64, n)
			for j, label := range p.label {
				x[j] = uint64(j)*0xe51b4234888a1ca9 - 1
				y[j] = x[j] + uint64(label)*0x83b10941172355e7
			}
			u, v := 0, 0
			for _, q := range parts {
				if !shiftSame(x, y, q) {
					u += max(-q.coeff, 0)
					v += max(q.coeff, 0)
				}
			}
			if u-v != p.loss || p.loss == 0 && u != 0 {
				t.Fatal(n, p.label, u, v, p.loss)
			}
			if p.loss > 0 {
				got[3] = max(got[3], (u+p.loss-1)/p.loss)
			}
		}
		if got != want[n] {
			t.Fatal(n, got)
		}
	}
	if total != 1155 {
		t.Fatal(total)
	}
}

// Draw an exact integer count of all elementary trials for one
// side, including R-way projection choices and BOTH random colors.
func shiftAgree(mismatches, r int, reverse bool) (int, int) {
	same, total := 0, 0
	ways := 1
	for range mismatches {
		ways *= r
	}
	for draw := range ways {
		match := true
		for i, q := 0, draw; i < mismatches; i, q = i+1, q/r {
			if q%r == 0 {
				match = false
				break
			}
		}
		for colors := range 4 {
			left := colors & 1
			right := colors >> 1
			if match {
				right = left
			}
			if reverse {
				right ^= 1
			}
			if left == right {
				same++
			}
			total++
		}
	}
	return same, total
}

func TestShiftCollision(t *testing.T) {
	for _, r := range []int{2, 3, 5} {
		a := 1 - 1/float64(r)
		for u := range 6 {
			for v := range 5 {
				for h := range 4 {
					p, b := shiftAgree(u, r, false)
					q, c := shiftAgree(v+h, r, true)
					got := (float64(p)/float64(b) + float64(q)/float64(c)) / 2
					want := .5 + (math.Pow(a, float64(u))-math.Pow(a, float64(v+h)))/4
					if math.Abs(got-want) > 1e-12 {
						t.Fatal(r, u, v, h, got, want)
					}
				}
			}
		}
	}
}

// Push each of (1) and (3) to its damaging end point. Prices
// outside the cutoff are rejected even for a collapsed second term.
func TestShiftGap(t *testing.T) {
	for _, xi := range []float64{.5, .25, .1, .05, .01} {
		for _, c := range []float64{1, 2, 7, 40, 286, 2261} {
			for _, scale := range []float64{1, 1.001, 1.7, 3.1, 17} {
				unit := scale * 100 / xi
				r := math.Ceil(4 * c * unit)
				loga := math.Log1p(-1 / r)
				h := math.Floor((1 + xi/2) * unit)
				eta, delta := xi/64, xi/(1000*c)
				k0 := math.Ceil(10 * c / delta)
				high := (c + eta) * unit
				diff := math.Floor((1 + 3*eta) * unit)
				gap := math.Exp(loga*high) * (-math.Expm1(loga * (h - diff))) / 4
				if gap < delta || diff > h || high > k0*unit {
					t.Fatal("near", xi, c, unit)
				}
				if math.Exp(loga*k0*unit)/4 > delta/2 {
					t.Fatal("cutoff", xi, c)
				}
				if ((1-eta)*(1+xi)-2*eta)*unit <= h {
					t.Fatal("far", xi, c)
				}
			}
		}
	}
}

// A bucket may contain both signs of a point on both sides.
// Search only across sides before collapsing original point IDs.
func TestShiftBipartite(t *testing.T) {
	const d = 4
	for mask := range 1 << (d * d) {
		var adj [2 * d]uint16
		for l := range d {
			for r := range d {
				if mask&(1<<(l*d+r)) != 0 {
					adj[l] |= 1 << (d + r)
					adj[d+r] |= 1 << l
				}
			}
		}
		closure := adj
		for i := range closure {
			closure[i] |= 1 << i
		}
		for k := range closure {
			for i := range closure {
				if closure[i]&(1<<k) != 0 {
					closure[i] |= closure[k]
				}
			}
		}
		var used uint16
		tests, accepted := 0, 0
		for root := range closure {
			if used&(1<<root) != 0 {
				continue
			}
			var queue [2 * d]int
			queue[0] = root
			tail := 1
			component := uint16(1) << root
			used |= component
			for head := 0; head < tail; head++ {
				u := queue[head]
				offset := 0
				if u < d {
					offset = d
				}
				for j := range d {
					v := offset + j
					if used&(1<<v) != 0 {
						continue
					}
					tests++
					if adj[u]&(1<<v) == 0 {
						continue
					}
					accepted++
					used |= 1 << v
					component |= 1 << v
					queue[tail] = v
					tail++
				}
			}
			if component != closure[root] {
				t.Fatal(mask, root, component, closure)
			}
		}
		if accepted >= 2*d || tests > d*d {
			t.Fatal(mask, tests, accepted)
		}
	}
}
