//go:build darwin || linux

package main

import (
	"encoding/csv"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"fmatrix/internal/tritcarry"
)

const routingSeed = 2026122948

var routingShapes = [...][2]int{
	{80, 128}, {240, 128}, {80, 512}, {90, 512}, {100, 512}, {110, 512}, {720, 512},
	{80, 2048}, {240, 2048}, {1920, 2048}, {80, 8192}, {80, 65408},
}
var routingBands = []string{"rspread", "rcluster", "rshuffle", "rhard", "rquarter", "rnearly", "ronly", "rnone", "riid05", "riid10", "riid20"}

func routingBand(b string) bool { return slices.Contains(routingBands, b) }
func routingMethods(s shape) []string {
	spec := "tile8"
	if s.n == 1 {
		spec = "vec8"
		if s.k == 128 {
			spec = "pinned"
		}
	}
	return []string{"auto", "alias", "look30", "look40", "linear", "scan64", "indexedall", "indexed", "copyindex", "indexlookup", "repair", "orient", "signedcsr", "b16", "b48", "nine18", "nine36", "row8", "dense", spec}
}

func fillRouting(x *input, seed uint64) {
	y := *x
	if strings.HasPrefix(x.band, "riid") {
		y.band = x.band[1:]
		fillRescue(&y, seed)
		return
	}
	if x.band == "rnone" {
		return
	}
	y.band = "lin206"
	fillLinear(&y, seed)
	groups := x.m / 10
	g := rand.New(rand.NewPCG(seed^0x28ff0578, uint64(x.m)<<32|uint64(x.k)))
	for j := range groups {
		fail := j%2 == 1
		switch x.band {
		case "ronly":
			fail = false
		case "rquarter":
			fail = j%4 != 0
		case "rnearly":
			fail = j == groups/2
		}
		if !fail {
			continue
		}
		if x.band == "rhard" {
			for i := range x.a[j*10*x.k : (j+1)*10*x.k] {
				x.a[j*10*x.k+i] = int8(g.IntN(3)) - 1
			}
		}
		// The last odd code in an eligible group is +64. Force -64.
		for h, v := range [5]int8{1, 0, -1, 1, -1} {
			x.a[(10*j+2*h+2)*x.k-1] = v
		}
	}
	if x.band == "rcluster" || x.band == "rshuffle" {
		// These are permutations of the very same rows as rspread.
		src := slices.Clone(x.a)
		perm := g.Perm(groups)
		step := 10 * x.k
		for i := range groups {
			j := perm[i]
			if x.band == "rcluster" {
				j = i/2 + i%2*((groups+1)/2)
			}
			copy(x.a[j*step:(j+1)*step], src[i*step:(i+1)*step])
		}
	}
}

func routingEngine(x *input, name string, earlier map[string]*engine) *engine {
	if name == "copyindex" || name == "indexlookup" {
		e := *earlier["indexed"]
		e.name = name
		if name == "indexlookup" {
			e.run = e.asLookup
			e.batch = e.repeat
		}
		return &e
	}
	base := earlier["look40"]
	e := &engine{name: name, c: base.c}
	scan := func() tritcarry.Linear28 { return checked(base.views.lookup.ScanLinear28()) }
	switch name {
	case "scan64":
		p := scan()
		e.pack = func() { base.pack(); p = scan() }
		e.left = int64(p.Bytes())
		e.run = func(i int) { must(p.Mul(e.c, x.right(i), x.n)) }
	case "indexed", "indexedall":
		makePlan := func() tritcarry.Route28 { v := scan(); return checked(v.Route(name == "indexed")) }
		p := makePlan()
		e.pack = func() { base.pack(); p = makePlan() }
		e.left = int64(p.Bytes())
		e.run = func(i int) { must(p.Mul(e.c, x.right(i), x.n)) }
		e.asLookup = func(i int) { must(p.MulLookup(e.c, x.right(i), x.n)) }
	default:
		panic("unknown routing engine")
	}
	e.batch = e.repeat
	return e
}

// Independent reference order. Record scalar and SIMD scan lengths at
// the first veto in each group. The SIMD path reads a whole 64-byte chunk.
func routingProfile(w io.Writer) {
	out := csv.NewWriter(w)
	must(out.Write(strings.Fields("case band m k n seed sha256 groups eligible status nnz exceptions oriented changed runs scanned vector_B payload_B linear_B indexedall_B indexed_B repair_B orient_B csr_B used original_reads indexedall_reads indexed_reads lookup_reads")))
	d := strconv.Itoa
	reads := func(g int) int { return g/4 + g%4 }
	for _, s := range cases("routing") {
		x := makeInput(s, routingSeed)
		a := linearAssessment(x)
		nnz, ex := 0, 0
		for j := range a.groups {
			for parity := range 2 {
				for col := range x.k {
					var w [5]int8
					for i := range w {
						w[i] = x.a[(10*j+2*i+parity)*x.k+col]
						if w[i] != 0 {
							nnz++
						}
					}
					if !linearSafe(w) {
						ex++
					}
				}
			}
		}
		flags := make([]byte, a.groups)
		vec, scalar, run, old := 0, 0, 0, 0
		for j := range a.groups {
			part := *x
			part.m = 10
			part.a = x.a[10*j*x.k : 10*(j+1)*x.k]
			u := linearAssessment(&part)
			flags[j] = byte('0' + u.eligible)
			if j != 0 && flags[j] != flags[j-1] {
				old += reads(run)
				run = 0
			}
			run++
			scalar += u.scanned
			vec += (u.scanned + 63) / 64 * 64
		}
		old += reads(run)
		p := checked(tritcarry.PackColumns(x.a, x.m, x.k, tritcarry.Lookup28, false))
		l := checked(p.ScanLinear28())
		f := checked(l.Route(false))
		r := checked(l.Route(true))
		h := checked(p.CheckRepair28(repairCap(x)))
		o := checked(tritcarry.PackOrient28(x.a, x.m, x.k))
		c := packSignedCSR(x.a, x.m, x.k)
		oriented, _, changed := o.Blocks()
		u, e, g := r.Routed()
		v, b, t := f.Routed()
		if e != a.eligible || g != a.groups || v != e || b != e || t != g || scalar != a.scanned || reads(u)+reads(g-u) != reads(g) || u > e || e-u > 3 {
			panic("routing schedule " + s.id())
		}
		must(out.Write([]string{s.id(), s.band, d(s.m), d(s.k), d(s.n), d(routingSeed), x.digest, d(g), d(e), string(flags), d(nnz), d(ex), d(oriented), d(changed), d(a.runs), d(scalar), d(vec), d(p.Bytes()), d(l.Bytes()), d(f.Bytes()), d(r.Bytes()), d(h.Bytes()), d(o.Bytes()), d(c.bytes()), d(u), d(old), d(reads(e) + reads(g-e)), d(reads(u) + reads(g-u)), d(reads(g))}))
	}
	out.Flush()
	must(out.Error())
}
