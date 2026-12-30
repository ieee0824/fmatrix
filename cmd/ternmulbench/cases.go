package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
)

// A single measurement unit calls the same prepared left on four
// successive signed-byte right matrices. These inputs never alias.
const rights = 4

type shape struct {
	band    string
	m, k, n int
}

func (s shape) id() string { return fmt.Sprintf("%s-%dx%dx%d", s.band, s.m, s.k, s.n) }

// The exploratory and confirmation sets have different shapes and seeds.
func cases(set string) []shape {
	var out []shape
	add := func(band string, m, k int, cols ...int) {
		for _, n := range cols {
			out = append(out, shape{band, m, k, n})
		}
	}
	switch set {
	case "patch":
		for _, d := range rescueShapes {
			for _, b := range patchBands {
				add(b, d[0], d[1], 1, 2)
			}
		}
	case "classify":
		for _, d := range routingShapes {
			for _, b := range routingBands {
				add(b, d[0], d[1], 1)
			}
		}
	case "routing":
		for _, d := range routingShapes {
			for _, b := range routingBands {
				add(b, d[0], d[1], 1, 2)
			}
		}
	case "rescue":
		for _, d := range rescueShapes {
			for _, b := range rescueBands {
				add(b, d[0], d[1], 1, 2)
			}
		}
	case "linear":
		for _, dims := range linearShapes {
			for _, band := range linearBands(dims[0]) {
				add(band, dims[0], dims[1], 1, 2)
			}
		}
	case "together", "together4":
		cols := []int{1, 2}
		if set == "together4" {
			cols = []int{4}
		}
		for _, k := range []int{128, 512, 2048, 8192, 65408} {
			for h := 1; h <= 17; h++ {
				add(set, h, k, cols...)
			}
			if k == 2048 || k == 8192 {
				for r := range 18 {
					add(set, 36+r, k, cols...)
				}
			}
		}
		for _, r := range []int{0, 3, 4, 5, 7, 8, 9, 11, 12, 13, 16, 17} {
			add(set, 144+r, 65408, cols...)
		}
		for _, r := range []int{0, 4, 5, 8, 9, 12, 13, 16, 17} {
			add(set, 720+r, 2048, cols...)
		}
	case "fringe", "fringe4":
		cols := []int{1, 2}
		if set == "fringe4" {
			cols = []int{4}
		}
		for _, k := range []int{128, 256, 2048, 8192, 65408} {
			for h := 1; h <= 4; h++ {
				add(set, h, k, cols...)
			}
			if k == 65408 {
				continue
			}
			for r := range 18 {
				add(set, 36+r, k, cols...)
			}
		}
		for r := range 18 {
			add(set, 720+r, 2048, cols...)
		}
		for _, r := range []int{0, 1, 2, 3, 4, 7, 9, 16, 17} {
			add(set, 144+r, 65408, cols...)
		}
	case "edgerule", "edgerule4":
		cols := []int{1, 2}
		if set == "edgerule4" {
			cols = []int{4}
		}
		for _, base := range [][2]int{
			{36, 384}, {54, 2048}, {90, 896}, {90, 1152},
			{126, 8192}, {432, 2048}, {900, 512}, {1440, 2048},
		} {
			for r := range 18 {
				add(set, base[0]+r, base[1], cols...)
			}
		}
	case "cover", "cover4":
		cols := []int{1, 2}
		if set == "cover4" {
			cols = []int{4}
		}
		for r := range 18 {
			for _, k := range []int{128, 1024} {
				add(set, 72+r, k, cols...)
			}
			for _, k := range []int{128, 4096} {
				add(set, 720+r, k, cols...)
			}
		}
		for _, m := range []int{18, 19, 21, 25, 35, 36, 37, 51, 53, 61, 62, 63, 64, 65, 67} {
			add(set, m, 1024, cols...)
		}
		for _, m := range []int{35, 37, 79, 239, 721} {
			add(set, m, 65408, cols...)
		}
	case "nine", "nine4":
		cols := []int{1, 2}
		if set == "nine4" {
			cols = []int{4}
		}
		// 720 is divisible by 10, 16, 18, 30, 36, 40 and 48.
		for _, k := range []int{128, 256, 384, 512, 768, 1024, 1152, 1536, 1664, 2048, 4096, 8192, 12288, 24576, 65408} {
			add(set, 720, k, cols...)
		}
		for _, m := range []int{18, 19, 35, 36, 37, 70, 144, 180, 238, 240, 509, 719, 721, 1440, 2040, 2880, 4096} {
			for _, k := range []int{128, 1024, 4096} {
				add(set, m, k, cols...)
			}
		}
		// Bracket each static instruction crossover for the four-column pair.
		for _, q := range [][2]int{{144, 1664}, {288, 5120}, {432, 17536}} {
			add(set, q[0], q[1]-128, cols...)
			add(set, q[0], q[1], cols...)
		}
		for _, q := range [][2]int{{36, 65408}, {240, 65408}, {720, 6400}} {
			add(set, q[0], q[1], cols...)
		}
	case "radix":
		for _, s := range cases("strips") {
			add(set, s.m, s.k, s.n)
		}
		for _, m := range []int{238, 239, 241} {
			for _, k := range []int{128, 1024, 12288} {
				add(set, m, k, 1, 2)
			}
		}
		for _, m := range []int{509, 2040, 4096, 4800} {
			for _, k := range []int{128, 384, 1024, 4096} {
				if m == 4800 && k == 128 { // balanced is limited to 4096 rows.
					add(set, 3840, k, 1, 2)
					continue
				}
				add(set, m, k, 1, 2)
			}
		}
		add(set, 240, 384, 1, 2)
		for _, k := range []int{128, 1024, 12288, 65408} {
			add(set, 70, k, 1, 2)
		}
	case "radwide":
		for _, s := range cases("wing") {
			add(set, s.m, s.k, s.n)
		}
		for _, m := range []int{19, 39, 78, 509} {
			for _, k := range []int{128, 1024} {
				add(set, m, k, 4, 6, 8)
			}
		}
		for _, k := range []int{128, 256, 384, 1024, 4096, 12288, 24576, 65408} {
			add(set, 240, k, 4, 6, 8)
		}
	case "sum2":
		for _, m := range []int{23, 80, 509, 2040, 4096, 4097, 16320} {
			for _, k := range []int{128, 256, 257, 384, 416, 509, 1024, 1025, 4096, 4127} {
				add(set, m, k, 2)
			}
		}
		for _, m := range []int{2032, 2048, 2056} {
			add(set, m, 384, 2)
		}
	case "strips":
		for _, m := range []int{10, 16, 20, 30, 40, 48, 80, 240, 480, 960, 4080} {
			add(set, m, 128, 1, 2)
		}
		for _, m := range []int{80, 480, 1200} {
			for _, k := range []int{256, 1024, 4096} {
				add(set, m, k, 1, 2)
			}
		}
		for _, k := range []int{256, 32768, 65408} {
			add(set, 240, k, 1, 2)
		}
		for k := 1024; k <= 24576; k += 1024 {
			add(set, 240, k, 1, 2)
		}
		for _, m := range []int{16320, 65280, 131040} {
			add(set, m, 1024, 1, 2)
		}
	case "stripedge":
		for _, m := range []int{38, 39, 40, 41, 78, 79, 80, 81, 238, 239, 240, 241} {
			for _, k := range []int{128, 1024, 12288} {
				add(set, m, k, 1, 2)
			}
		}
	case "wing":
		for _, m := range []int{10, 20, 40, 80, 160, 320, 480, 2040, 4080} {
			add(set, m, 128, 4, 6, 8)
		}
		for _, m := range []int{20, 80, 320, 2040, 4080} {
			for _, k := range []int{384, 1024, 4096} {
				add(set, m, k, 4, 6, 8)
			}
		}
		for _, m := range []int{16320, 65520, 131040} {
			add(set, m, 1024, 4, 6, 8)
		}
		for _, m := range []int{20, 80} {
			add(set, m, 65408, 4, 6, 8)
		}
	case "wingtail":
		for _, m := range []int{18, 19, 78, 79, 80, 81, 508, 509} {
			for _, k := range []int{128, 1024} {
				add(set, m, k, 4, 6, 8)
			}
		}
	case "carry":
		for _, m := range []int{9, 10, 11, 16, 19, 20, 21, 30, 40, 80, 160, 320, 509, 510, 512, 1020, 1024, 1530, 1536, 2040, 2048, 3070, 3072, 4090, 4096} {
			add(set, m, 128, 1, 2, 4)
		}
	case "carrylong":
		for _, m := range []int{30, 80, 509, 2040, 4090} {
			for _, k := range []int{256, 384, 1024, 4096} {
				add(set, m, k, 1, 2, 4)
			}
		}
		for _, m := range []int{16380, 65530, 131070} {
			add(set, m, 1024, 1, 2, 4)
		}
		for _, m := range []int{20, 80} {
			add(set, m, 65408, 1, 2, 4)
		}
	case "duets":
		for _, m := range []int{4, 7, 8, 9, 15, 16, 17, 24, 31, 32, 64, 127, 128, 256, 509, 512, 768, 1024, 1536, 2048, 3072, 4096} {
			add(set, m, 128, 1, 2)
		}
	case "spans":
		for _, m := range []int{16, 64, 128, 509, 512, 2048, 4096} {
			for _, k := range []int{32, 64, 96, 128, 256, 384, 416, 512, 1024, 2048} {
				add(set, m, k, 4)
			}
		}
		for _, m := range []int{8192, 16384, 32768, 65536, 131072} {
			add(set, m, 1024, 4)
		}
	case "edge3":
		for _, m := range []int{8, 64, 509} {
			for _, k := range []int{1, 2, 3, 4, 5, 6, 7, 8, 11, 15, 16, 17, 23, 24, 31, 32, 33, 47, 48, 63, 64, 65, 79, 80, 95, 96, 97, 111, 112, 127} {
				add(set, m, k, 3)
			}
		}
	case "lanes":
		for _, m := range []int{1, 2, 3, 4, 6, 7, 8, 9, 12, 15, 16, 17, 20, 24, 31, 32, 33, 64, 127, 128, 256, 509, 1024, 4096} {
			add("lanes", m, 128, 1, 2, 3, 4)
		}
	case "tails":
		for _, m := range []int{8, 64, 509} {
			for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 11, 15, 16, 23, 24, 31, 32, 47, 48, 63, 64, 79, 80, 95, 96, 111, 112, 127} {
				add("tails", m, k, 1, 2, 3, 4)
			}
		}
	case "streaming":
		for _, m := range []int{2048, 8192, 16384, 32768, 65536, 131072} {
			add("streaming", m, 1024, 1, 4)
		}
	case "pilot":
		for _, m := range []int{7, 8, 9, 128, 509, 4096} {
			add("inner", m, 128, 1, 2, 3, 4)
		}
		for _, k := range []int{1, 3, 64, 96, 127, 129, 255, 256, 257, 320, 1024} {
			add("partial", 509, k, 1, 2, 4)
		}
		for _, n := range []int{5, 6, 7, 8, 9, 10, 16} {
			add("right", 512, 128, n)
		}
		add("stream", 8192, 1024, 1, 4)
	case "check":
		for _, m := range []int{1, 6, 7, 8, 9, 17, 257, 4097} {
			for _, k := range []int{1, 3, 5, 96, 127, 128, 129, 256, 257} {
				add("check", m, k, 1, 2, 3, 4, 5, 6, 8, 9, 16)
			}
		}
	case "confirm":
		for _, m := range []int{15, 16, 17, 384, 1025, 4095, 4097, 16384} {
			add("inner", m, 128, 1, 2, 3, 4)
		}
		for _, k := range []int{2, 7, 31, 63, 95, 112, 125, 130, 190, 253, 258, 321, 1025} {
			add("partial", 523, k, 1, 2, 4)
		}
		for _, m := range []int{248, 2051} {
			add("right", m, 128, 5, 6, 7, 8, 9, 10, 15, 16)
		}
		for _, p := range [][2]int{{384, 384}, {1024, 640}, {4096, 768}, {8192, 1536}, {16384, 2048}} {
			add("stream", p[0], p[1], 1, 4)
		}
		for _, n := range []int{1, 4} {
			add("rect", 320, 96, n)
			add("rect", 96, 320, n)
			add("rect", 4352, 96, n)
		}
	default:
		panic("unknown set")
	}
	return out
}

type input struct {
	shape
	seed   uint64
	a      []int8
	b      []int8
	want   [rights][]int32
	digest string
}

func (x *input) right(i int) []int8 {
	return x.b[i*x.k*x.n : (i+1)*x.k*x.n]
}
func makeInput(s shape, seed uint64) *input {
	x := &input{shape: s, seed: seed, a: make([]int8, s.m*s.k), b: make([]int8, rights*s.k*s.n)}
	// The same left appears in each n sweep. Fresh right matrices use
	// a different stream and include signed extremes even at low k.
	g := rand.New(rand.NewPCG(seed, uint64(s.m)<<32|uint64(s.k)))
	for i := range x.a {
		x.a[i] = int8(g.Uint32N(3)) - 1
	}
	if patchBand(s.band) {
		fillPatch(x, seed)
	}
	if routingBand(s.band) {
		fillRouting(x, seed)
	}
	if rescueBand(s.band) {
		fillRescue(x, seed)
	}
	if linearBand(s.band) {
		fillLinear(x, seed)
	}
	g = rand.New(rand.NewPCG(seed^0x716351, uint64(s.k)<<32|uint64(s.n)))
	for i := range x.b {
		x.b[i] = int8(g.Uint32())
	}
	x.right(0)[0] = -128
	x.right(1)[0] = 127
	h := sha256.New()
	for _, src := range [][]int8{x.a, x.b} {
		var part [8192]byte
		for len(src) > 0 {
			n := min(len(part), len(src))
			for i, v := range src[:n] {
				part[i] = byte(v)
			}
			h.Write(part[:n])
			src = src[n:]
		}
	}
	for i := range rights {
		w := reference(x.a, x.right(i), s)
		x.want[i] = w
		var buf [4]byte
		for _, v := range w {
			binary.LittleEndian.PutUint32(buf[:], uint32(v))
			h.Write(buf[:])
		}
	}
	x.digest = fmt.Sprintf("%x", h.Sum(nil))
	return x
}

// Accumulate an entire output row at a time. Every prefix is at most
// 128*k in magnitude, so a signed int32 is exact throughout this suite.
func reference(a, b []int8, s shape) []int32 {
	c := make([]int32, s.m*s.n)
	for i := range s.m {
		row := c[i*s.n:][:s.n]
		for h, t := range a[i*s.k:][:s.k] {
			r := b[h*s.n:][:s.n]
			for j, v := range r {
				row[j] += int32(t) * int32(v)
			}
		}
	}
	return c
}
