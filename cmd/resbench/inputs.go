package main

import (
	"fmatrix/internal/fixture"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

type problem struct {
	kind    string
	m, k, n int
	a, b, c []float32
	seed    uint64
	windows *fixture.Windows
	bins    *fixture.Windows
	// Small integer fixtures and their transformed terms stay exact.
	integer bool
}

// Matrix methods receive only matrices. The separate event controls
// for CollegeMsg start from streams and are identified as such.
func generate(spec string, seed uint64) problem {
	kind, shape, ok := strings.Cut(spec, ":")
	if !ok {
		panic("use kind:m x k x n without spaces or kind:q")
	}
	dims := strings.Split(shape, "x")
	if len(dims) == 1 {
		dims = []string{shape, shape, shape}
	}
	if len(dims) != 3 {
		panic("need one or three dimensions")
	}
	var d [3]int
	for i, s := range dims {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 || v > 65536 {
			panic("dimension out of range")
		}
		d[i] = v
	}
	m, k, n := d[0], d[1], d[2]
	if int64(m)*int64(k)+int64(k)*int64(n)+int64(m)*int64(n) > 1<<28 {
		panic("fixture too large")
	}
	p := problem{kind: kind, m: m, k: k, n: n, c: make([]float32, m*n), seed: seed, integer: true}
	if suffix, ok := strings.CutPrefix(kind, "bins"); ok {
		p.presence(suffix)
		return p
	}
	if suffix, ok := strings.CutPrefix(kind, "college-"); ok {
		cut, err := strconv.Atoi(suffix)
		if err != nil || m*n > 1<<24 {
			panic("bad event cut or nonexact count bound")
		}
		w, err := fixture.College(m, k, n, cut)
		if err != nil {
			panic(err)
		}
		p.windows = &w
		p.a, p.b = w.Matrices()
		return p
	}
	if kind == "chess" || kind == "mnist" {
		load := fixture.Chess
		if kind == "mnist" {
			load = fixture.MNISTCross
			p.integer = false
		}
		var err error
		p.a, p.b, err = load(m, k, n)
		if err != nil {
			panic(err)
		}
		return p
	}
	p.a, p.b = make([]float32, m*k), make([]float32, k*n)
	rng := rand.New(rand.NewPCG(seed, 0x72))
	if suffix, ok := strings.CutPrefix(kind, "pulse"); ok {
		p.pulse(suffix, rng)
		return p
	}
	if suffix, ok := strings.CutPrefix(kind, "mix"); ok {
		p.mixed(suffix, rng)
		return p
	}
	for side, sz := range []int{m, n} {
		set := func(i, t int, v float32) {
			if side == 0 {
				p.a[i*k+t] = v
			} else {
				p.b[t*n+i] = v
			}
		}
		switch kind {
		case "step", "permuted", "cross", "rows":
			order := make([]int, sz)
			axis := make([]int, k)
			for i := range sz {
				order[i] = i
			}
			for t := range k {
				axis[t] = t
			}
			if kind == "permuted" {
				order = rng.Perm(sz)
			}
			if kind == "cross" || kind == "rows" {
				axis = rng.Perm(k)
			}
			for i, r := range order {
				for t, u := range axis {
					v := float32(1)
					if (u+1)*sz <= (r+1)*k {
						v = 3
					}
					if kind == "rows" && side == 1 {
						v = float32(rng.IntN(9) - 4)
					}
					set(i, t, v)
				}
			}
		case "walk", "floatwalk", "rapid":
			// On average, four independent coordinates per row or column
			// change. Rapid changes about one eighth of all coordinates.
			changes := 4
			if kind == "rapid" {
				changes = max(1, k/8)
			}
			for t := range k {
				var v float32
				for i := range sz {
					if i == 0 || rng.IntN(k) < changes {
						if kind == "floatwalk" {
							p.integer = false
							v = 1 + rng.Float32() // [1,2], so all differences are exact
						} else {
							v = float32(rng.IntN(15) - 7)
						}
					}
					set(i, t, v)
				}
			}
		case "diagonal":
			for t := range k {
				base := float32(rng.IntN(7) + 1)
				for i := range sz {
					v := base
					if i == t {
						v++
					}
					set(i, t, v)
				}
			}
		case "sparse", "dense", "distinct", "random":
			for i := range sz {
				for t := range k {
					var v float32
					switch kind {
					case "sparse":
						if rng.IntN(32) == 0 {
							v = float32(rng.IntN(15) - 7)
						}
					case "dense":
						v = float32(rng.IntN(15) - 7)
					case "distinct":
						p.integer = false
						v = float32(2*i + 1)
						if i == t {
							v += float32(2 * sz)
						}
					case "random":
						p.integer = false
						v = rng.Float32()*2 - 1
					}
					set(i, t, v)
				}
			}
		default:
			panic("unknown input kind " + kind)
		}
	}
	return p
}

type reference struct {
	sum, norm []float64
	events    []float32
}

func (p problem) reference() reference {
	if p.bins != nil {
		return p.binReference()
	}
	if strings.HasPrefix(p.kind, "pulse") {
		return p.pulseReference()
	}
	if p.windows != nil {
		v := make([]float32, len(p.c))
		p.windows.Count(v)
		return reference{events: v}
	}
	// Use the closed form only for validation, without allocating
	// another 16*m*n bytes at the largest step sizes.
	if p.kind == "step" && p.m == p.k && p.k == p.n {
		return reference{}
	}
	r := reference{sum: make([]float64, len(p.c)), norm: make([]float64, len(p.c))}
	for i := 0; i < p.m; i++ {
		sum, norm := r.sum[i*p.n:(i+1)*p.n], r.norm[i*p.n:(i+1)*p.n]
		for t, v := range p.a[i*p.k : (i+1)*p.k] {
			if v == 0 {
				continue
			}
			for j, x := range p.b[t*p.n : (t+1)*p.n] {
				prod := float64(v) * float64(x)
				sum[j] += prod
				norm[j] += math.Abs(prod)
			}
		}
	}
	return r
}

func (p problem) check(ref reference, name string, run func()) (abs, scaled float64) {
	for j := range p.c {
		p.c[j] = float32(math.NaN())
	}
	run()
	for j, x := range p.c {
		var want, norm float64
		if ref.events != nil {
			want = float64(ref.events[j])
			norm = want
		} else if ref.sum == nil {
			h, w := 1+j/p.n, 1+j%p.n
			want = float64(p.k + 2*h + 2*w + 4*min(h, w))
			norm = want
		} else {
			want, norm = ref.sum[j], ref.norm[j]
		}
		d := math.Abs(float64(x) - want)
		if norm == 0 {
			norm = 1
		}
		q := d / norm
		if !(q <= 2e-5) || p.integer && d != 0 {
			panic(fmt.Sprintf("%s/%s at %d: %g, want %g, scaled %.4g", p.kind, name, j, x, want, q))
		}
		abs, scaled = max(abs, d), max(scaled, q)
	}
	return
}
