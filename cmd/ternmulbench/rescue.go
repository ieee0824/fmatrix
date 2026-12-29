//go:build darwin || linux

package main

import (
	"encoding/csv"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"

	"fmatrix/internal/tritcarry"
)

const rescueSeed = 2026122946

var rescueShapes = [...][2]int{
	{40, 128}, {240, 128}, {720, 512}, {40, 2048}, {240, 2048}, {1920, 2048},
	{240, 4096}, {80, 8192}, {40, 65408},
}
var rescueBands = []string{"iid05", "iid10", "iid20", "few4", "clash5", "triple15", "triple16", "lastmiss", "iidall"}

func rescueBand(b string) bool { return slices.Contains(rescueBands, b) }
func rescueMethods(s shape) []string {
	spec := "tile8"
	if s.n == 1 {
		spec = "vec8"
		if s.k == 128 {
			spec = "pinned"
		}
	}
	return []string{"auto", "alias", "look30", "look40", "linear", "repair", "orient", "copyorient", "orientlookup", "signedcsr", "b16", "b48", "nine18", "nine36", "row8", "dense", spec}
}

func rescueAlphabet(band string) [][5]int8 {
	// All five columns block every signed permutation. All sixteen
	// signed sparse classes block even if we ignore global sign.
	if band == "few4" || band == "clash5" {
		a := [][5]int8{{-1, -1, -1, -1, 1}, {1, 1, 1, -1, 1}, {1, -1, -1, 1, 1}, {-1, 1, -1, 1, 1}, {-1, -1, 1, 1, 1}}
		if band == "few4" {
			a = a[:4]
		}
		return a
	}
	var a [][5]int8
	for _, s := range [][3]int{{0, 1, 2}, {0, 1, 3}, {0, 1, 4}, {2, 3, 4}} {
		for h := range 4 {
			var w [5]int8
			w[s[0]], w[s[1]], w[s[2]] = 1, int8(1-2*(h&1)), int8(1-2*(h>>1))
			a = append(a, w)
		}
	}
	if band == "triple15" {
		a = a[:15]
	} else if band != "triple16" {
		panic("unknown rescue alphabet")
	}
	return a
}

func fillRescue(x *input, seed uint64) {
	if x.band == "iidall" {
		return
	}
	if x.band == "lastmiss" {
		y := *x
		y.band = "linlast"
		fillLinear(&y, seed)
		return
	}
	g := rand.New(rand.NewPCG(seed^0x4d517de5, uint64(x.m)<<32|uint64(x.k)))
	if density := map[string]int{"iid05": 1, "iid10": 2, "iid20": 4}[x.band]; density != 0 {
		// Coupled support and signs: the 5% support is a subset of the
		// 10% support, which is a subset of the 20% support.
		for i := range x.a {
			u := g.IntN(40)
			x.a[i] = 0
			if u < 2*density {
				x.a[i] = int8(2*(u&1) - 1)
			}
		}
		return
	}
	alphabet := rescueAlphabet(x.band)
	for i := range x.m / 10 {
		for parity := range 2 {
			perm := g.Perm(5)
			signs := g.IntN(32)
			for col := range x.k {
				ix := col
				if ix >= len(alphabet) {
					ix = g.IntN(len(alphabet))
				}
				for j, v := range alphabet[ix] {
					if signs>>j&1 != 0 {
						v = -v
					}
					x.a[(i*10+2*perm[j]+parity)*x.k+col] = v
				}
			}
		}
	}
}

// Each extra exception event consumes one uint32. Use at most 1/16
// as many bytes as the two interleaved streams; no partial repair.
func repairCap(x *input) int { return (x.m / 10) * 2 * x.k / 16 }

func rescueEngine(x *input, name string, earlier map[string]*engine) *engine {
	if name == "copyorient" || name == "orientlookup" {
		e := *earlier["orient"]
		e.name = name
		if name == "orientlookup" {
			e.run = e.asLookup
			e.batch = e.repeat
		}
		return &e
	}
	base := earlier["look40"]
	e := &engine{name: name, c: base.c}
	switch name {
	case "repair":
		var p tritcarry.Repair28
		e.pack = func() { base.pack(); p = checked(base.views.lookup.CheckRepair28(repairCap(x))) }
		p = checked(base.views.lookup.CheckRepair28(repairCap(x)))
		e.left = int64(p.Bytes())
		e.run = func(i int) { must(p.Mul(e.c, x.right(i), x.n)) }
	case "orient":
		var p *tritcarry.Orient28
		e.pack = func() { p = checked(tritcarry.PackOrient28(x.a, x.m, x.k)) }
		e.pack()
		e.asLookup = func(i int) { must(p.MulLookup(e.c, x.right(i), x.n)) }
		e.left = int64(p.Bytes())
		e.run = func(i int) { must(p.Mul(e.c, x.right(i), x.n)) }
	case "signedcsr":
		var p signedCSR
		e.pack = func() { p = packSignedCSR(x.a, x.m, x.k) }
		e.pack()
		e.left = int64(p.bytes())
		e.run = func(i int) { p.mul(e.c, x.right(i), x.n) }
	default:
		panic("unknown rescue engine")
	}
	e.batch = e.repeat
	return e
}

func rescueProfile(w io.Writer) {
	out := csv.NewWriter(w)
	must(out.Write([]string{"case", "band", "m", "k", "n", "seed", "sha256", "groups", "eligible", "oriented", "changed", "nnz", "exceptions", "events", "fallback", "payload_B", "linear_B", "repair_B", "orient_B", "csr_B"}))
	d := strconv.Itoa
	for _, s := range cases("rescue") {
		x := makeInput(s, rescueSeed)
		a := linearAssessment(x)
		nnz, ex := 0, 0
		for i := range x.m / 10 {
			for parity := range 2 {
				for col := range x.k {
					var t [5]int8
					for j := range t {
						t[j] = x.a[(10*i+parity+2*j)*x.k+col]
						if t[j] != 0 {
							nnz++
						}
					}
					if !linearSafe(t) {
						ex++
					}
				}
			}
		}
		b := checked(tritcarry.PackColumns(x.a, x.m, x.k, tritcarry.Lookup28, false))
		p := checked(b.CheckLinear28())
		r := checked(b.CheckRepair28(repairCap(x)))
		o := checked(tritcarry.PackOrient28(x.a, x.m, x.k))
		c := packSignedCSR(x.a, x.m, x.k)
		good, all, changed := o.Blocks()
		events, lookup := r.Events()
		if g, h := p.Blocks(); g != a.eligible || h != a.groups || good < g || all != h || c.bytes() != 2*nnz+4*(2*x.m+1) ||
			lookup != (4*ex > repairCap(x)) || (!lookup && events != ex) || (lookup && events != 0) {
			panic("bad rescue profile " + s.id())
		}
		must(out.Write([]string{s.id(), s.band, d(s.m), d(s.k), d(s.n), d(rescueSeed), x.digest, d(a.groups), d(a.eligible), d(good), d(changed), d(nnz), d(ex), d(events), strconv.FormatBool(lookup), d(b.Bytes()), d(p.Bytes()), d(r.Bytes()), d(o.Bytes()), d(c.bytes())}))
	}
	out.Flush()
	must(out.Error())
}
