// Command partbench compares shared and variable interval lengths with
// the same per-strip storage budget and records error independently.
package main

import (
	"fmatrix/blockquant"
	"fmatrix/internal/fixture"
	"fmatrix/lowbit"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

type problem struct {
	label             string
	solver            blockquant.Fit
	m, k, count       int
	w                 []float32
	x                 []int8
	raw               []float64
	norm, expect, out float64
}

func load(spec string, seed uint64, rights int) *problem {
	label, depth, ok := strings.Cut(spec, ":")
	k, err := strconv.Atoi(depth)
	if !ok || err != nil || k < 16 || k%16 != 0 || k > 16384 {
		panic("need source:columns with 16-aligned depth")
	}
	w, m, err := fixture.ScaleMatrix(label, k)
	if err != nil {
		panic(err)
	}
	p := newProblem(label, w, m, k, seed, rights)
	if *useChord {
		p.solver = blockquant.Chord
	}
	return p
}

func newProblem(label string, w []float32, m, k int, seed uint64, count int) *problem {
	if m%8 != 0 || k%16 != 0 || count < 1 || count > 64 || len(w) != m*k {
		panic("bad dimensions")
	}
	r := rand.New(rand.NewPCG(seed, 0x98110))
	p := &problem{solver: blockquant.LeastSquares, label: label, m: m, k: k, count: count, w: w, x: make([]int8, k*count), raw: make([]float64, m*count)}
	for i := range p.x {
		p.x[i] = int8(r.Uint32())
	}
	for i := range m {
		var sum float64
		for j, v := range w[i*k : i*k+k] {
			z := float64(v)
			p.norm += z * z
			sum += z
			for h := range count {
				p.raw[h*m+i] += z * float64(p.x[h*k+j])
			}
		}
		p.expect += 0.25 * sum * sum
	}
	p.expect += 5461.25 * p.norm
	for _, v := range p.raw {
		p.out += v * v
	}
	return p
}

func (p *problem) name() string        { return fmt.Sprintf("%s-%dx%d@%d", p.label, p.m, p.k, p.count) }
func (p *problem) vector(q int) []int8 { return p.x[q*p.k : (q+1)*p.k] }

type candidate struct {
	name               string
	plan               *blockquant.Plan
	target             int
	oracle             []float32
	relW, relY, relRMS float64
	zeros              int
}

func relative(d, s float64) float64 {
	if s == 0 && d == 0 {
		return 0
	}
	return math.Sqrt(d / s)
}

// Use the logical intervals and the original digits, without
// recovering widths from scale signs or reading packed pairs.
func (p *problem) inspect(name string, budget int, l *blockquant.Plan) *candidate {
	m, k := p.m, p.k
	v := &candidate{name: name, target: budget, plan: l, oracle: make([]float32, p.count*m)}
	if len(l.Segments) > budget {
		panic("interval budget exceeded")
	}
	var residual, ones, observed float64
	t := 0
	for i := 0; i < m; i += 8 {
		var sum [8]float64
		dots := make([]float64, 8*p.count)
		for j := 0; j < k; {
			s := l.Segments[t]
			t++
			end := min(j+s.Width, k)
			for r, a := range s.Scale {
				row := (i + r) * k
				for h := j; h < end; h++ {
					d := l.Digits[row+h]
					if d == 0 {
						v.zeros++
					}
					e := float64(a)*float64(d) - float64(p.w[row+h])
					sum[r] += e
					residual += e * e
				}
				for q := range p.count {
					var inner int64
					x := p.vector(q)
					for h := j; h < end; h++ {
						inner += int64(l.Digits[row+h]) * int64(x[h])
					}
					pos := q*m + i + r
					v.oracle[pos] += float32(float32(inner) * a)
					dots[q*8+r] += float64(inner) * float64(a)
				}
			}
			j = end
		}
		for r, s := range sum {
			ones += s * s
			for q := range p.count {
				diff := dots[q*8+r] - p.raw[q*m+i+r]
				observed += diff * diff
			}
		}
	}
	if t != len(l.Segments) || l.SquaredError != residual {
		panic("inconsistent cut")
	}
	v.relW = relative(residual, p.norm)
	v.relY = relative(observed, p.out)
	v.relRMS = relative(5461.25*residual+0.25*ones, p.expect)
	return v
}

func must[T any](v T, e error) T {
	if e != nil {
		panic(e)
	}
	return v
}

func (p *problem) candidates() map[string]*candidate {
	const peak = blockquant.MaxAbs
	fit := p.solver
	strips := p.m / 8
	b := strips * ((p.k + 511) / 512)
	plans := make(map[string]*candidate)
	for _, g := range []int{32, 512} {
		for i, kind := range []blockquant.Fit{peak, fit} {
			name := []string{"peak", "fit"}[i] + strconv.Itoa(g)
			q := must(blockquant.Uniform(p.w, p.m, p.k, g, kind))
			plans[name] = p.inspect(name, strips*((p.k+g-1)/g), q)
			if kind == peak {
				d, s := mustFixture(p.w, p.m, p.k, g)
				if !slices.Equal(d, q.Digits) || !slices.Equal(s, p.scales(q, g)) {
					panic("baseline differs from fixture")
				}
			}
		}
	}
	q := must(blockquant.Partition(p.w, p.m, p.k, 16, b, peak))
	plans["peak"] = p.inspect("peak", b, q)
	budgets := []int{max(strips, b/2), b, b * 2}
	limit := max(budgets[2], plans["peak32"].target)
	analysis := must(blockquant.Analyze(p.w, p.m, p.k, 16, limit, fit))
	for i, name := range []string{"half", "fit", "double"} {
		plans[name] = p.inspect(name, budgets[i], must(analysis.AtMost(budgets[i])))
	}
	for _, rule := range [][2]string{{"match32", "peak32"}, {"match512", "peak512"}, {"tight32", "fit32"}, {"tight512", "fit512"}} {
		baseline := plans[rule[1]]
		q := must(analysis.Within(baseline.plan.SquaredError))
		if len(q.Segments) > baseline.target || q.SquaredError > baseline.plan.SquaredError {
			panic("exceeded error or storage limit")
		}
		plans[rule[0]] = p.inspect(rule[0], baseline.target, q)
	}
	for _, names := range [][2]string{{"fit", "fit512"}, {"peak", "peak512"}, {"fit", "peak"}, {"fit32", "peak32"}, {"fit512", "peak512"}, {"double", "fit"}, {"fit", "half"}} {
		if plans[names[0]].relW > plans[names[1]].relW*(1+1e-12) {
			panic(fmt.Sprintf("expected non-increasing error: %v", names))
		}
	}
	return plans
}

func mustFixture(w []float32, m, k, g int) ([]int8, []float32) {
	d, s, e := fixture.Group4(w, m, k, min(k, g))
	if e != nil {
		panic(e)
	}
	return d, s
}

func (p *problem) scales(q *blockquant.Plan, g int) []float32 {
	ng := (p.k + g - 1) / g
	out := make([]float32, p.m*ng)
	for pos, v := range q.Segments {
		for j, a := range v.Scale {
			out[(pos/ng*8+j)*ng+pos%ng] = a
		}
	}
	return out
}

func (p *problem) uniform(v *candidate, g int) *lowbit.ScaledLeft {
	l := must(lowbit.PackLeft(v.plan.Digits, p.m, p.k, 4))
	s := must(l.WithScales(min(g, p.k), p.scales(v.plan, g)))
	return must(must(s.Balance()).Quad())
}
