package main

import (
	"math/rand/v2"
	"strconv"
	"testing"
)

// Expand the short certificate into literal ternary matrices, then
// compute both the raw packed products and the separate answers.
func (r rule) direct(t *testing.T, d input) (tile, [maxEdges]int64) {
	t.Helper()
	a := make([][2]int64, r.k)
	b := make([][maxEdges + 1]int64, r.k)
	pos := int64(0)
	for _, g := range d {
		if g.Size < 0 || pos+g.Size > r.k || max(mag(g.AX), mag(g.AY)) > 1 {
			t.Fatal("invalid block", g)
		}
		for j := int64(0); j < g.Size; j++ {
			a[pos+j] = [2]int64{g.AX, g.AY}
			for i := 0; i <= r.m; i++ {
				if mag(g.B[i]) > g.Size {
					t.Fatal("bad sum", g)
				}
				if j < mag(g.B[i]) {
					b[pos+j][i] = g.B[i] / mag(g.B[i])
				}
			}
		}
		pos += g.Size
	}
	var v tile
	var z [maxEdges]int64
	for j, u := range a {
		for i := 0; i <= r.m; i++ {
			v[i].x += u[0] * b[j][i]
			v[i].y += u[1] * b[j][i]
			if i < r.m {
				z[i] += (u[0] + r.a*u[1]) * (b[j][i] + r.b*b[j][i+1])
			}
		}
	}
	return v, z
}

func TestLiteralWitnesses(t *testing.T) {
	cases := [][4]int64{
		{512, 4, 1, 10000}, {1024, 4, 2048, 46}, {512, 4, 1025, 5},
		{1024, 4, 2049, 45}, {1024, 5, 2058, 21}, {2048, 8, 4140, 8},
		{4096, 3, 8193, 406}, {1152, 4, 2305, 48},
	}
	for _, c := range cases {
		var args []string
		for _, x := range c {
			args = append(args, strconv.FormatInt(x, 10))
		}
		w, err := example(args)
		if err != nil {
			t.Fatal(c, err)
		}
		r := rule{shape{c[0], int(c[1])}, c[2], c[3]}
		x, z := r.direct(t, w[0])
		y, o := r.direct(t, w[1])
		if x == y || z != o {
			t.Fatal(c, w, x, y, z, o)
		}
		w[0] = w[1]
		if r.check(&w) {
			t.Fatal("identical inputs accepted")
		}
		w[0][0].B[0] = w[0][0].Size + 1
		if r.check(&w) {
			t.Fatal("infeasible group accepted")
		}
	}
}

func TestRejectParameters(t *testing.T) {
	for _, args := range [][]string{
		nil, {"1024", "4", "2049", "46"}, {"1024", "0", "1", "4"},
		{"1024", "9", "1", "1"}, {"1", "4", "1", "1"},
		{"1024", "4", "1", "9223372036854775807"}, {"512", "4", "-1", "2"},
	} {
		if _, err := example(args); err == nil {
			t.Fatal("accepted", args)
		}
	}
}

func TestEndpointBox(t *testing.T) {
	random := rand.New(rand.NewPCG(34722, 913))
	for m := 3; m <= maxEdges; m++ {
		for _, k := range lengths {
			r := (shape{k, m}).upper()
			if pow(r.b-1, m) >= r.a*r.a || pow(r.b, m) <= 2*k*(r.a+1) {
				t.Fatal(r)
			}
			for it := range 2048 {
				var x tile
				for i := 0; i <= m; i++ {
					if it < 4 {
						x[i] = cell{k * (1 - 2*int64(it&1)), k * (1 - 2*int64(it>>1))}
					} else {
						x[i] = cell{random.Int64N(2*k+1) - k, random.Int64N(2*k+1) - k}
					}
				}
				if y := r.decode(r.encode(x)); y != x {
					t.Fatal(r, x, y)
				}
			}
		}
	}
}

func TestOneCompleteSearch(t *testing.T) {
	c := (shape{1024, 5}).audit()
	if c != (counts{83830, 52310, 1, 10}) {
		t.Fatal(c)
	}
}
