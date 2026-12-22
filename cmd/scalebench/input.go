package main

import (
	"fmatrix/internal/fixture"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

type input struct {
	name                        string
	m, k, g, groups, count      int
	a, x                        []int8
	scales, expected            []float32
	expanded                    []float32
	rawRef, weighted, absTerms  []float64
	relativeW, relativeY, zeros float64
}

func load(spec string, seed uint64, count int) *input {
	fields := strings.Split(spec, ":")
	if len(fields) != 3 || count < 1 || count > 16 {
		panic("expected source:columns:group and 1..16 vectors")
	}
	name := fields[0]
	k, e := strconv.Atoi(fields[1])
	group, e2 := strconv.Atoi(fields[2])
	if e != nil || e2 != nil || k <= 0 || group <= 0 || group > k {
		panic("invalid group or dimensions")
	}
	m := 384
	var a []float32
	if name == "mnist" {
		m = 1024
		a, _, e = fixture.MNISTCross(m, k, 1)
		for i := range a {
			a[i] -= 128
		}
	} else {
		a, e = fixture.WeightSample(name, k)
	}
	if e != nil {
		panic(e)
	}
	return makeInput(name, a, m, k, group, seed, count)
}

func makeInput(name string, w []float32, m, k, group int, seed uint64, count int) *input {
	digits, scales, err := fixture.Group4(w, m, k, group)
	if err != nil {
		panic(err)
	}
	if m%8 != 0 || k%16 != 0 || group%16 != 0 || k > 16384 {
		panic("need complete 8x16 tiles, k<=16384")
	}
	rng := rand.New(rand.NewPCG(seed, 0x98110))
	p := &input{name: fmt.Sprintf("%s-%dx%d-g%d@%d", name, m, k, group, count), m: m, k: k, g: group, groups: 1 + (k-1)/group, count: count, a: digits, scales: scales, x: make([]int8, k*count), expanded: make([]float32, m*k), expected: make([]float32, m*count), absTerms: make([]float64, m*count), rawRef: make([]float64, m*count), weighted: make([]float64, m*count)}
	for i := range p.x {
		p.x[i] = int8(rng.Uint32())
	}
	var original, delta, outNorm, outDelta float64
	zeros := 0
	for i := range m {
		for j := range k {
			h := i*k + j
			if p.a[h] == 0 {
				zeros++
			}
			s := scales[i*p.groups+j/p.g]
			p.expanded[h] = float32(p.a[h]) * s
			raw := float64(w[h])
			d := float64(p.a[h])*float64(s) - raw
			original += raw * raw
			delta += d * d
		}
		for v := range count {
			pos := v*m + i
			var oracle float32
			for g := range p.groups {
				var dot int64
				s := p.scales[i*p.groups+g]
				for j := g * group; j < min(k, (g+1)*group); j++ {
					x := p.x[v*k+j]
					value := int64(p.a[i*k+j]) * int64(x)
					dot += value
					p.absTerms[pos] += math.Abs(float64(value) * float64(s))
					p.rawRef[pos] += float64(x) * float64(w[i*k+j])
				}
				p.weighted[pos] += float64(s) * float64(dot)
				oracle += float32(float32(dot) * s)
			}
			p.expected[pos] = oracle
			diff := p.weighted[pos] - p.rawRef[pos]
			outDelta += diff * diff
			outNorm += p.rawRef[pos] * p.rawRef[pos]
		}
	}
	p.zeros = float64(zeros) / float64(m*k)
	if original > 0 {
		p.relativeW = math.Sqrt(delta / original)
	}
	if outNorm > 0 {
		p.relativeY = math.Sqrt(outDelta / outNorm)
	}
	return p
}

func (p *input) vec(i int) []int8 { return p.x[i*p.k : (i+1)*p.k] }
