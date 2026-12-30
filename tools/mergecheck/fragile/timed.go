package main

import (
	"fmt"
	"slices"

	"fmatrix/factorgrid"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

const timedSeed = 4723

// The published flip count is 4,8,8 for r=8,16,32. Include a
// separately named eight-flip case at r=8 to compare a fixed count.
func timedJobs() []benchpair.Job {
	var jobs []benchpair.Job
	for _, r := range []int{8, 16, 32} {
		for _, changes := range []int{0, 4, 8} {
			if changes == 4 && r != 8 {
				continue
			}
			n := r * r
			jobs = append(jobs, benchpair.Job{
				Name: fmt.Sprintf("pooled-%d-flip%d", n, changes), Group: "pooled",
				M: n, K: n, N: n,
				Methods: func() []single.Method { return timedMethods(r, changes) },
			})
		}
	}
	return jobs
}

type timedFixture struct {
	n, r    int
	a       []int64
	b, want [benchpair.Changes][]int64
}

// Replay the published stream to continue drawing right-hand codes,
// keeping A and all local frames fixed. Only the generator and the
// independent output oracle have access to the factors.
func timedInputs(r, changes int) timedFixture {
	x, err := generate(r, true, timedSeed)
	if err != nil {
		panic(err)
	}
	if changes != 0 && changes != 2*r/x.k && changes != 8 {
		panic("unsupported fragile flip count")
	}
	n := x.n
	f := timedFixture{n: n, r: r, a: x.a}
	rng := source(timedSeed)
	for range r {
		rng.frame(r)
	}
	if !slices.Equal(rng.codes(r, x.k, true), x.s) {
		panic("left stream changed")
	}
	for z := range f.b {
		codes := rng.codes(r, x.k, true)
		if z == 0 && !slices.Equal(codes, x.t) {
			panic("right stream changed")
		}
		b := make([]int64, n*n)
		for row := range n {
			j := row / r
			flip := changes != 0 && row%r == 0 && j%(r/changes) == 0
			for l := range n {
				key := l*r + j
				v := x.b[row*n+l]
				if v%x.t[key] != 0 {
					panic("nonintegral right frame")
				}
				v = (v / x.t[key]) * codes[key]
				if flip {
					v = -v
				}
				b[row*n+l] = v
			}
		}
		out := make([]int64, n*n)
		for i := range n {
			for l := range n {
				q, u := i/r, l/r
				j := (q - u + r) % r
				v := x.scale * x.sign[q] * factor(j) * x.s[i*r+j] * codes[l*r+j]
				if changes != 0 {
					for h := 0; h < r; h += r / changes {
						v -= 2 * x.first[(u+h)%r] * factor(h) * x.s[i*r+h] * codes[l*r+h]
					}
				}
				out[i*n+l] = v
			}
		}
		f.b[z], f.want[z] = b, out
	}
	return f
}

// Same i,k,j order as dense, with one caller-owned output.
func timedDense(y, a, b []int64, n int) {
	for i := range n {
		row := y[i*n:][:n]
		for k, x := range a[i*n:][:n] {
			src := b[k*n:][:n]
			if k == 0 {
				for j, v := range src {
					row[j] = x * v
				}
			} else {
				for j, v := range src {
					row[j] += x * v
				}
			}
		}
	}
}

// Flat supports width four, not width n. Both packing the next four
// columns and scattering their outputs are inside every measured call.
func timedFour(n int, mul func(y, x []int64)) func(y, b []int64) {
	x, out := make([]int64, 4*n), make([]int64, 4*n)
	return func(y, b []int64) {
		for j := 0; j < n; j += 4 {
			for i := range n {
				copy(x[4*i:][:4], b[i*n+j:][:4])
			}
			mul(out, x)
			for i := range n {
				copy(y[i*n+j:][:4], out[4*i:][:4])
			}
		}
	}
}

func timedMethods(r, changes int) []single.Method {
	f := timedInputs(r, changes)
	n, a, rhs := f.n, f.a, f.b
	dst, saved := make([]int64, n*n), make([]int64, n*n)
	var methods []single.Method
	add := func(name string, mul func(y, b []int64)) {
		for j, want := range f.want {
			for i, v := range want {
				dst[i] = ^v
			}
			copy(saved, rhs[j])
			mul(dst, rhs[j])
			if !slices.Equal(saved, rhs[j]) {
				panic("fragile method changed its input: " + name)
			}
			if err := compare(name, dst, want, n); err != nil {
				panic(fmt.Errorf("r=%d changes=%d right=%d: %w", r, changes, j, err))
			}
		}
		methods = append(methods, single.Method{Name: name, Run: func() {
			for j := range benchpair.Changes {
				mul(dst, rhs[j])
			}
		}})
	}
	add("dense", func(y, b []int64) { timedDense(y, a, b, n) })
	p, err := factorgrid.CompileMergeFlow(a, n, n, factorgrid.MergeBalanced)
	if err != nil {
		panic(err)
	}
	for _, mode := range []struct {
		name string
		rule factorgrid.MergeFlowMode
	}{
		{"positive", factorgrid.FlowPositive},
		{"ready", factorgrid.FlowReady},
	} {
		w := p.NewWorker()
		add(mode.name, func(y, b []int64) {
			if _, err := w.Mul(y, b, n, mode.rule); err != nil {
				panic(err)
			}
		})
	}
	w := p.NewWorker()
	add("ready4", timedFour(n, func(y, x []int64) {
		if _, err := w.Mul(y, x, 4, factorgrid.FlowReady); err != nil {
			panic(err)
		}
	}))
	flat := p.Flat()
	values := make([]int64, flat.WorkLen(4))
	add("flat", timedFour(n, func(y, x []int64) {
		if err := flat.Mul(y, x, 4, values); err != nil {
			panic(err)
		}
	}))
	for _, name := range []string{"raw", "primitive", "majority", "repliteral", "reptable"} {
		table := timedPrepare(name, a, n, r)
		add(name, table.mul)
	}
	return benchpair.AddExact(methods, f.a, f.b, f.want, n, n, n, true)
}
