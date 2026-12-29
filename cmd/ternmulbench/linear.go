//go:build darwin || linux

package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"

	"fmatrix/internal/tritcarry"
)

const linearSeed = 2026122923

// Each shape occurs with the same four right matrices across all families.
// All M are divisible by 10, so a run has no separate tail calculation.
var linearShapes = [...][2]int{
	{10, 128}, {40, 128}, {240, 128}, {80, 512}, {720, 512}, {40, 2048},
	{240, 2048}, {80, 8192}, {40, 65408}, {1920, 2048},
}

func linearBands(m int) []string {
	bands := []string{"lin2", "lin206", "linlast", "linrandom", "lin10"}
	if m >= 80 {
		bands = append(bands, "linspread", "lincluster")
	}
	return bands
}

func linearBand(b string) bool { return slices.Contains(linearBands(80), b) }

func linearMethods(s shape) []string {
	ctrl := "tile8"
	if s.n == 1 {
		ctrl = "vec8"
		if s.k == 128 {
			ctrl = "pinned"
		}
	}
	return []string{"auto", "alias", "look30", "look40", "sh40", "linear", "copylinear", "splitlookup", "b16", "b48", "nine18", "nine36", "row8", "dense", ctrl}
}

// Compute the integer image of the original trits, without consulting
// the decoder, the low-byte exception list, or any packed bytes.
func linearSafe(t [5]int8) bool {
	for _, row := range [5][5]int{
		{1, -3, 9, 28, 84}, {3, -9, 27, 84, -4}, {9, -27, 81, -4, -12},
		{27, -81, -13, -12, -36}, {82, 10, -30, -8, -24},
	} {
		y := 0
		for i, v := range t {
			y += row[i] * int(v)
		}
		if y < -128 || y > 127 {
			return false
		}
	}
	return true
}

func linearWords() [][5]int8 {
	var alphabet [][5]int8
	for q := range 243 {
		x := q
		var w [5]int8
		for i := range w {
			w[i] = int8(x%3) - 1
			x /= 3
		}
		if linearSafe(w) {
			alphabet = append(alphabet, w)
		}
	}
	if len(alphabet) != 206 {
		panic("linear alphabet")
	}
	return alphabet
}

func fillLinear(x *input, seed uint64) {
	if x.band == "linrandom" {
		return
	}
	g := rand.New(rand.NewPCG(seed^0x31824769, uint64(x.m)<<32|uint64(x.k)))
	if x.band == "lin10" {
		for i := range x.a {
			v := g.IntN(20)
			x.a[i] = 0
			if v < 2 {
				x.a[i] = int8(2*v - 1)
			}
		}
		return
	}
	alphabet := linearWords()
	groups := x.m / 10
	for i := range groups {
		dest := i
		if x.band == "lincluster" {
			if groups%2 != 0 {
				panic("need even group count")
			}
			dest = i/2 + (i%2)*(groups/2)
		}
		for col := range x.k {
			for parity := range 2 {
				var t [5]int8
				if x.band == "lin2" {
					u, v := g.IntN(5), g.IntN(4)
					if v >= u {
						v++
					}
					t[u], t[v] = int8(2*g.IntN(2)-1), int8(2*g.IntN(2)-1)
				} else {
					t = alphabet[g.IntN(len(alphabet))]
					if parity == 1 && col == x.k-1 {
						// +64 is accepted. Its opposite misses by exactly one.
						t = [5]int8{-1, 0, 1, -1, 1}
						if x.band == "linlast" || (x.band != "lin206" && i%2 == 1) {
							for j := range t {
								t[j] = -t[j]
							}
						}
					}
				}
				for j, v := range t {
					x.a[(10*dest+2*j+parity)*x.k+col] = v
				}
			}
		}
	}
}

type linearStats struct{ groups, eligible, runs, scanned, mask int }

// Walk the physical order for a scalar prediction of each early exit.
// This reports bytes tested by the algorithm, not memory traffic.
func linearAssessment(x *input) linearStats {
	s := linearStats{groups: x.m / 10}
	prev := false
	for i := range s.groups {
		ok := true
		for p := 0; p < 2*x.k; p++ {
			col, parity := 8*(p/16)+p%8, (p/8)%2
			var t [5]int8
			for j := range t {
				t[j] = x.a[(i*10+2*j+parity)*x.k+col]
			}
			s.scanned++
			if !linearSafe(t) {
				ok = false
				break
			}
		}
		if i == 0 || prev != ok {
			s.runs++
		}
		if ok {
			s.eligible++
		}
		prev = ok
	}
	if s.runs > 1 {
		s.mask = (s.groups + 7) / 8
	}
	return s
}

func linearProfile(w io.Writer) {
	out := csv.NewWriter(w)
	must(out.Write([]string{"case", "band", "m", "k", "n", "seed", "sha256", "groups", "eligible", "runs", "scanned", "payload_B", "mask_B"}))
	d := strconv.Itoa
	for _, s := range cases("linear") {
		x := makeInput(s, linearSeed)
		a := linearAssessment(x)
		p := checked(tritcarry.PackColumns(x.a, x.m, x.k, tritcarry.Lookup28, false))
		plan := checked(p.CheckLinear28())
		if good, all := plan.Blocks(); good != a.eligible || all != a.groups || plan.Bytes() != p.Bytes()+a.mask {
			panic("linear profile mismatch " + s.id())
		}
		must(out.Write([]string{s.id(), s.band, d(s.m), d(s.k), d(s.n), d(linearSeed), x.digest, d(a.groups), d(a.eligible), d(a.runs), d(a.scanned), d(p.Bytes()), d(a.mask)}))
	}
	out.Flush()
	must(out.Error())
}

func linearEngine(x *input, name string, earlier map[string]*engine) *engine {
	if name == "copylinear" || name == "splitlookup" {
		e := *earlier["linear"]
		e.name = name
		if name == "splitlookup" {
			e.run = func(i int) { must(e.linear.MulLookup(e.c, x.right(i), x.n)) }
			e.batch = e.repeat
		}
		return &e
	}
	base := earlier["look40"]
	if base == nil || base.views == nil || name != "linear" {
		panic(fmt.Sprintf("missing linear anchor %s", name))
	}
	e := *base
	e.name = name
	plan := checked(e.views.lookup.CheckLinear28())
	e.linear = &plan
	e.left = int64(plan.Bytes())
	e.pack = func() { base.pack(); plan = checked(e.views.lookup.CheckLinear28()) }
	e.run = func(i int) { must(plan.Mul(e.c, x.right(i), x.n)) }
	e.batch = e.repeat
	return &e
}
