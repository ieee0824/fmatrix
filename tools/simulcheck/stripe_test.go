package main

import "testing"

// Verify every auxiliary coefficient from uncompressed columns. The
// short last stripe must enter neither the packed row nor the output.
func checkStripePlan(t *testing.T, p *stripePlan, r *rowData, j int) {
	t.Helper()
	if p.width == 0 {
		return
	}
	k, h, pk := r.k, p.h, p.packet
	if p.q+p.h != p.width || p.width*2 > r.n || (p.h+p.q-1)/p.q != pk.count {
		t.Fatal(h, p.q, p.width, pk)
	}
	colTotal := make([]int, p.q)
	for l := range k {
		b := r.b[j][l*r.n:][:r.n]
		row := p.packed[l*p.width:][:p.width]
		for c := range p.q {
			v, w := 0, 1
			for i := c; i < h; i += p.q {
				x, y, z := int(b[i]), int(b[i+h]), int(b[i+2*h])
				if int(row[i]) != x+pk.b*(y+pk.b*z) {
					t.Fatal(l, i, "main")
				}
				v += (y - pk.u*x) * w
				w *= pk.m
			}
			if int(row[h+c]) != v {
				t.Fatal(l, c, v, row[h+c])
			}
			colTotal[c] += oddAbs(v)
		}
	}
	peak := 0
	for _, v := range colTotal {
		peak = max(peak, v)
	}
	if peak != p.peak || peak > 1<<24 || (pk.b/2+4)*(pk.u+1)*((pk.t-1)/(pk.m-1)) > 1<<24 {
		t.Fatal(peak, p)
	}
}

func TestStripePlan(t *testing.T) {
	for _, n := range []int{1, 2, 5, 9, 11, 12, 15, 23, 27, 48, 63, 192, 384, 432, 585, 1536} {
		k := 61
		r := &rowData{m: 1, k: k, n: n}
		r.b[0] = make([]int8, n*k)
		for i := range r.b[0] {
			r.b[0][i] = int8(i%3) - 1
		}
		for _, limit := range []int{4, 12} {
			p := r.stripe(0, limit)
			if (n >= 9 && n%3 == 0) != (p.width != 0) {
				t.Fatal(n, limit, p.width)
			}
			checkStripePlan(t, p, r, 0)
		}
	}
}
