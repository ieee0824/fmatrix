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

const patchSeed = 2026122954

var patchRates = []int{5, 10, 12, 14, 16, 18, 20, 25, 30}
var patchBands = []string{"p05", "p10", "p12", "p14", "p16", "p18", "p20", "p25", "p30", "ptwo", "pfour", "pmix"}

func patchBand(b string) bool { return slices.Contains(patchBands, b) }

func fillPatch(x *input, seed uint64) {
	ix := slices.Index(patchBands, x.band)
	if ix < 0 {
		panic("missing patch family")
	}
	g := rand.New(rand.NewPCG(seed^0xdc583a21, uint64(x.m)<<32|uint64(x.k)))
	clear(x.a)
	if ix < len(patchRates) {
		for j := range x.a {
			p, s := g.Uint32N(100), g.Uint32()
			if p < uint32(patchRates[ix]) {
				x.a[j] = 1 - 2*int8(s&1)
			}
		}
		return
	}
	// One exception per 128 codes. Hold all positions, including the
	// nonzeros inside each word, fixed. Only one sign per event changes.
	for row := 0; row < x.m; row += 10 {
		for side := range 2 {
			for block := 0; block < x.k; block += 128 {
				col := block + int(g.Uint32N(128))
				z := int8(1 - 2*int32(g.Uint32()&1))
				wide := g.Uint32()&1 != 0
				word := [5]int8{1, -1, -1, 0, -1}
				if x.band == "pfour" || x.band == "pmix" && wide {
					word[2] = 1
				}
				for j, v := range word {
					x.a[(row+side+2*j)*x.k+col] = v * z
				}
			}
		}
	}
}

func patchMethods(s shape) []string {
	names := rescueMethods(s)
	return []string{"auto", "alias", "look30", "look40", "repair", "fastrepair", "delayed", "pairfix", "copypairfix", "scan64", "b16", "b48", "nine18", "nine36", "row8", "dense", names[len(names)-1], "signedcsr"}
}

func patchEngine(x *input, name string, earlier map[string]*engine) *engine {
	if name == "copypairfix" {
		e := *earlier["pairfix"]
		e.name = name
		return &e
	}
	base := earlier["look40"]
	v := checked(base.views.lookup.ScanRepair28(repairCap(x)))
	e := &engine{name: name, c: base.c, left: int64(v.Bytes())}
	e.pack = func() { base.pack(); v = checked(base.views.lookup.ScanRepair28(repairCap(x))) }
	switch name {
	case "fastrepair":
		e.run = func(i int) { must(v.Mul(e.c, x.right(i), x.n)) }
	case "delayed":
		e.run = func(i int) { must(v.MulDelayed(e.c, x.right(i), x.n)) }
	case "pairfix":
		e.run = func(i int) { must(v.MulPair(e.c, x.right(i), x.n)) }
	default:
		panic("unknown correction plan")
	}
	e.batch = e.repeat
	return e
}

func patchProfile(w io.Writer) {
	out := csv.NewWriter(w)
	must(out.Write([]string{"case", "band", "m", "k", "n", "seed", "sha256", "groups", "eligible", "nnz", "exceptions", "common", "rare", "events", "fallback", "payload_B", "linear_B", "repair_B", "csr_B"}))
	d := strconv.Itoa
	for _, s := range cases("patch") {
		x := makeInput(s, patchSeed)
		nnz, ex, rare := 0, 0, 0
		for r := 0; r < x.m; r += 10 {
			for side := range 2 {
				for col := range x.k {
					var t [5]int8
					for j := range 5 {
						t[j] = x.a[(r+side+2*j)*x.k+col]
						if t[j] != 0 {
							nnz++
						}
					}
					if !linearSafe(t) {
						ex++
						p := int(t[0] - 3*t[1] + 9*t[2] + 28*t[3] + 84*t[4])
						if p < 0 {
							p = -p
						}
						if p == 71 || p == 99 || p == 117 {
							rare++
						}
					}
				}
			}
		}
		base := checked(tritcarry.PackColumns(x.a, x.m, x.k, tritcarry.Lookup28, false))
		l := checked(base.ScanLinear28())
		q := checked(base.ScanRepair28(repairCap(x)))
		orig := checked(base.CheckRepair28(repairCap(x)))
		good, total := l.Blocks()
		n, fallback := q.Events()
		cnt, old := orig.Events()
		csr := packSignedCSR(x.a, x.m, x.k)
		if cnt != n || fallback != old || orig.Bytes() != q.Bytes() || total != x.m/10 ||
			fallback != (4*ex > repairCap(x)) || (!fallback && ex != n) || (fallback && n != 0) ||
			csr.bytes() != 2*nnz+4*(2*x.m+1) {
			panic("invalid patch census")
		}
		must(out.Write([]string{s.id(), s.band, d(s.m), d(s.k), d(s.n), d(patchSeed), x.digest,
			d(total), d(good), d(nnz), d(ex), d(ex - rare), d(rare), d(n), strconv.FormatBool(fallback),
			d(base.Bytes()), d(l.Bytes()), d(q.Bytes()), d(csr.bytes())}))
	}
	out.Flush()
	must(out.Error())
}
