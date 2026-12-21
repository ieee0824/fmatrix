package main

import (
	"flag"
	fm "fmatrix"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
)

var width = flag.Int("width", 32, "initial dictionary width")
var span = flag.Int("span", 128, "columns sharing an assignment")
var vocab = flag.Int("vocab", 16, "number of templates per span")

func (p problem) compressed(l []method, rng *rand.Rand) []method {
	m, k := p.m, p.k
	if *span <= 0 || *vocab <= 0 {
		panic("bad span/vocabulary")
	}
	templates := make([]float32, *vocab*k)
	for i := range templates {
		templates[i] = rng.Float32()*2 - 1
	}
	for i := 0; i < m; i++ {
		for start := 0; start < k; start += *span {
			id := rng.IntN(*vocab)
			s := []float32{-8, -4, -2, -1, -.5, -.25, -.125, 8, 4, 2, 1, .5, .25, .125}[rng.IntN(14)]
			for j := start; j < min(k, start+*span); j++ {
				v := templates[id*k+j]
				switch p.kind {
				case "repeat":
				case "gain":
					v *= s
				case "noisy":
					v *= s
					if rng.IntN(100) == 0 {
						v += .001
					}
				case "unique":
					continue
				case "walsh":
					v = float32(1 - 2*(bits.OnesCount(uint(i&j))%2))
				default:
					panic("unknown input")
				}
				p.a[i*k+j] = v
			}
		}
	}
	return p.dictionaries(l)
}

func (p problem) dictionaries(l []method) []method {
	m, k, n := p.m, p.k, p.n
	for _, op := range []struct {
		name string
		fn   func([]float32, int, int, int) *fm.Dictionary
	}{
		{"literal", fm.Literal}, {"scaled", fm.Scaled}, {"joined", fm.Compress}, {"patch", fm.Patch}, {"literal-span", fm.Literal}, {"scaled-span", fm.Scaled},
	} {
		w := *width
		if op.name == "patch" || op.name == "literal-span" || op.name == "scaled-span" {
			w = *span
		}
		build := func() *fm.Dictionary { return op.fn(p.a, m, k, w) }
		d := build()
		if op.name == "patch" {
			if pair, ok := d.PackPatch16(p.b, n); ok {
				fmt.Fprintf(os.Stderr, " patch16-combined[%dB A+B]", pair.Bytes())
				var work fm.DictionaryWorkspace
				l = append(l, method{"patch16-combined", func() { work.MulPatch16(p.c, pair) }, 1},
					method{"patch16-combined-cold", func() {
						q, ok := build().PackPatch16(p.b, n)
						if !ok {
							panic("inconsistent patch packing")
						}
						work.MulPatch16(p.c, q)
					}, 1})
			}
		}
		if op.name == "joined" {
			var work fm.DictionaryWorkspace
			l = append(l, method{"bounded", func() { work.Mul(p.c, d, p.b, n) }, 1})
			if small, ok := d.PackRow16(); ok {
				fmt.Fprintf(os.Stderr, " row16[%dB]", small.Bytes())
				l = append(l, method{"row16", func() { work.MulRow16(p.c, small, p.b, n) }, 1}, method{"row16-cold", func() {
					q, yes := build().PackRow16()
					if !yes {
						panic("inconsistent Row16 packing")
					}
					work.MulRow16(p.c, q, p.b, n)
				}, 1})
			}
		}
		fmt.Fprintf(os.Stderr, " %s[%dB,%dg,%dr]", op.name, d.Bytes(), d.Groups(), d.Rows())
		l = append(l, method{op.name, func() { d.Mul(p.c, p.b, n) }, 1}, method{op.name + "-cold", func() { build().Mul(p.c, p.b, n) }, 1})
	}
	return l
}

func (p problem) axes(list []method) []method {
	build := func() *fm.ScaledBytes {
		pair, ok := fm.PackScaledBytes(p.a, p.b, p.m, p.k, p.n)
		if !ok {
			panic("axes input should fit signed bytes")
		}
		return pair
	}
	pair := build()
	fmt.Fprintf(os.Stderr, " scaled8[%dB]", pair.Bytes())
	return append(list, method{"scaled8", func() { pair.Mul(p.c) }, 1}, method{"scaled8-cold", func() { build().Mul(p.c) }, 1})
}

// Identical preprocessed UCI data for bit planes, byte dots, dictionaries
// and the standard dense controls. Cold variants include all packing.
func (p problem) chess(list []method) []method {
	list = p.axes(list)
	for _, variant := range []struct {
		name string
		pack func([]float32, []float32, int, int, int) (*fm.Signs, bool)
	}{{"ternary", fm.PackTernary}, {"signs", fm.PackSigns}} {
		build := func() *fm.Signs {
			s, ok := variant.pack(p.a, p.b, p.m, p.k, p.n)
			if !ok {
				panic("invalid chess operands")
			}
			return s
		}
		packed := build()
		fmt.Fprintf(os.Stderr, " %s[%dB]", variant.name, packed.Bytes())
		list = append(list, method{variant.name, func() { packed.Mul(p.c) }, 1}, method{variant.name + "-cold", func() { build().Mul(p.c) }, 1})
	}
	d := fm.Compress(p.a, p.m, p.k, *width)
	if q, ok := d.PackRow16(); ok {
		var workspace fm.DictionaryWorkspace
		fmt.Fprintf(os.Stderr, " row16[%dB A only]", q.Bytes())
		list = append(list, method{"row16", func() { workspace.MulRow16(p.c, q, p.b, p.n) }, 1},
			method{"joined", func() { d.Mul(p.c, p.b, p.n) }, 1})
	}
	return list
}

func (p problem) images(list []method) []method {
	build := func() *fm.AffineBytes {
		pair, ok := fm.PackAffineBytes(p.a, p.b, p.m, p.k, p.n)
		if !ok {
			panic("bad image operands")
		}
		return pair
	}
	pair := build()
	fmt.Fprintf(os.Stderr, " affine8[%dB]", pair.Bytes())
	list = append(list, method{"affine8", func() { pair.Mul(p.c) }, 1}, method{"affine8-cold", func() { build().Mul(p.c) }, 1})
	packedPairs := func() *fm.PairedBytes {
		t, ok := fm.PackPairedBytes(p.a, p.b, p.m, p.k, p.n, true)
		if !ok {
			panic("bad image pair input")
		}
		return t
	}
	bp := packedPairs()
	fmt.Fprintf(os.Stderr, " pair8[%dB; shared=%d]", bp.Bytes(), bp.Shared())
	list = append(list, method{"pair8", func() { bp.Mul(p.c) }, 1},
		method{"pair8-full", func() { bp.MulFull(p.c) }, 1},
		method{"pair8-cold", func() { packedPairs().Mul(p.c) }, 1})

	buildMatched := func() *fm.PairedBytes {
		t, ok := fm.PackMatchedBytes(p.a, p.b, p.m, p.k, p.n, true)
		if !ok {
			panic("bad matched image input")
		}
		return t
	}
	match := buildMatched()
	updates, _ := match.Updates()
	fmt.Fprintf(os.Stderr, " pair8-match[%dB, order=%dB, updates=%d, depth=%d]", match.Bytes(), match.OrderBytes(), updates, match.WireDepth())
	list = append(list, method{"pair8-match", func() { match.Mul(p.c) }, 1}, method{"pair8-match-cold", func() { buildMatched().Mul(p.c) }, 1})
	type byteProduct interface {
		Mul([]float32)
		Bytes() int
	}
	for _, name := range []string{"csr8", "tile8", "tile8-16", "tile8-64", "tile8-128", "tile8-separate"} {
		makePair := func() byteProduct {
			if name == "csr8" {
				t, ok := fm.PackCSRBytes(p.a, p.b, p.m, p.k, p.n)
				if !ok {
					panic("bad image input")
				}
				return t
			}
			d := 32
			switch name {
			case "tile8-16":
				d = 16
			case "tile8-64":
				d = 64
			case "tile8-128":
				d = 128
			}
			t, ok := fm.PackTileBytes(p.a, p.b, p.m, p.k, p.n, d, name != "tile8-separate")
			if !ok {
				panic("bad image input")
			}
			return t
		}
		t := makePair()
		fmt.Fprintf(os.Stderr, " %s[%dB]", name, t.Bytes())
		list = append(list, method{name, func() { t.Mul(p.c) }, 1}, method{name + "-cold", func() { makePair().Mul(p.c) }, 1})
	}
	return list
}
