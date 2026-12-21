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
	m, k, n := p.m, p.k, p.n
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
