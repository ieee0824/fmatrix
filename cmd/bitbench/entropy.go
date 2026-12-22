package main

import (
	"fmatrix/lowbit"
	"math"
	"math/bits"
	"math/rand/v2"
	"strings"
)

// Use an independent random stream for the distribution. Two trials
// with the same shapes and seed have exactly the same right matrices.
func (p *trial) distribute(name string, seed uint64) {
	if name == "uniform" {
		return
	}
	if p.w != 4 || p.m%8 != 0 {
		panic("the nonuniform fixtures require complete four-bit strips")
	}
	rng := rand.New(rand.NewPCG(seed, 0x52e81d))
	switch name {
	case "bell", "coupled", "adjacent":
		for i := range p.a {
			p.a[i] = int8(bits.OnesCount32(rng.Uint32()&16383)) - 7
		}
	case "narrow":
		// Keep a small tail with support across all sixteen digits.
		for i := range p.a {
			r := rng.Uint32()
			if r>>26 != 0 {
				p.a[i] = int8(bits.OnesCount8(uint8(r))) - 4
			}
		}
	default:
		panic("unknown distribution " + name)
	}
	if name == "coupled" || name == "adjacent" {
		for i := 0; i < p.m; i += 8 {
			for j := range 4 {
				row := (i + j) * p.k
				for t := range p.k {
					if rng.Uint32()>>29 != 0 {
						p.a[row+4*p.k+t] = p.a[row+t]
					}
				}
			}
			if name == "adjacent" {
				// Identical multisets to coupled. Only change who shares a byte.
				for t := range p.k {
					var raw [8]int8
					for j := range 8 {
						raw[j] = p.a[(i+j)*p.k+t]
					}
					for j, old := range []int{0, 4, 1, 5, 2, 6, 3, 7} {
						p.a[(i+j)*p.k+t] = raw[old]
					}
				}
			}
		}
	}
}

func entropyBits(n []int) float64 {
	total := 0
	for _, c := range n {
		total += c
	}
	var h float64
	for _, c := range n {
		if c != 0 {
			q := float64(c) / float64(total)
			h -= q * math.Log2(q)
		}
	}
	return h
}

type profile struct{ single, pair, mutual float64 }

// Compute empirical entropies independently of the codec's integer model.
// Pair entropy and mutual information are per *two* input elements.
func (p *trial) profile() profile {
	if p.m%8 != 0 || p.k%16 != 0 || p.w != 4 {
		panic("entropy trials use complete four-bit tiles")
	}
	var hi, lo, all [16]int
	var both [256]int
	for i := 0; i < p.m; i += 8 {
		base := i * p.k
		for j := range 4 * p.k {
			a, b := p.a[base+j]+8, p.a[base+4*p.k+j]+8
			hi[a]++
			lo[b]++
			all[a]++
			all[b]++
			both[int(a)*16+int(b)]++
		}
	}
	h := entropyBits(both[:])
	return profile{entropyBits(all[:]), h, entropyBits(hi[:]) + entropyBits(lo[:]) - h}
}

func uses(names []string, prefix string) bool {
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

var goDecode func(*lowbit.EntropyLeft, []int32, *lowbit.Right, []int8) error
var withLanes func(*lowbit.Left, int) (*lowbit.EntropyLeft, error)

func (p *trial) entropy(l *lowbit.Left, r []*lowbit.Right) {
	if !uses(p.names, "ans") {
		return
	}
	if p.w != 4 || p.x != 8 || p.m%8 != 0 || p.k%16 != 0 {
		panic("entropy trials need full four-bit by byte tiles")
	}
	for _, w := range []int{4, 8} {
		key := "ans4"
		if w == 8 {
			key = "ans8"
		}
		if !uses(p.names, key) {
			continue
		}
		base := l
		if w == 8 {
			x, err := lowbit.PackLeft(p.a, p.m, p.k, w)
			if err != nil {
				panic(err)
			}
			base = x
		}
		var e *lowbit.EntropyLeft
		var err error
		if withLanes != nil {
			// Keep the four-state controls comparable with earlier logs.
			e, err = withLanes(base, 4)
		} else {
			e, err = base.Compress()
		}
		if err != nil {
			panic(err)
		}
		p.states = e.States()
		one := e.WorkBytes()
		full := p.m / 8 * one
		panel := min(full, max(1, (32<<10)/one)*one)
		add := func(suffix string, n int) {
			name := key + suffix
			if !p.wantMethod(name) {
				return
			}
			work := make([]int8, n)
			p.integer(name, size{e.Bytes(), r[0].Bytes(), int64(n)}, func(i int) error {
				return e.Mul(p.c, r[i], work)
			})
		}
		add("", panel)
		add("all", full)
		add("strip", one)
		for j, suffix := range []string{"wide", "sixteen"} {
			if withLanes == nil || !p.wantMethod(key+suffix) {
				continue
			}
			wide, err := withLanes(base, 8<<j)
			if err != nil {
				panic(err)
			}
			work := make([]int8, panel)
			p.integer(key+suffix, size{wide.Bytes(), r[0].Bytes(), int64(panel)}, func(i int) error {
				return wide.Mul(p.c, r[i], work)
			})
		}
		if goDecode != nil && p.wantMethod(key+"go") {
			work := make([]int8, panel)
			p.integer(key+"go", size{e.Bytes(), r[0].Bytes(), int64(panel)}, func(i int) error {
				return goDecode(e, p.c, r[i], work)
			})
		}
	}
}
