// Command simulcheck compares one batch of six independent ternary
// products under several exact input representations.
package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"slices"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Prepared operands for every method. Timed methods access only their
// own representation. The first operand is fixed across the four batches.
type operand struct {
	raw, contiguous six
	signs           [count][]signs
	fp              [count][]float32
	words           [count / 3][]int64
}

func prepare(a six, right bool, n int) *operand {
	if n < 65 || n > 128 {
		panic("unsupported side")
	}
	o := &operand{raw: a, contiguous: a}
	for j, v := range a {
		if len(v) != n*n {
			panic("shape")
		}
		o.fp[j] = make([]float32, len(v))
		for i, x := range v {
			if x < -1 || x > 1 {
				panic("non-ternary")
			}
			o.fp[j][i] = float32(x)
		}
		if right {
			o.contiguous[j] = transpose(v, n)
		}
		o.signs[j] = split(o.contiguous[j], n)
	}
	base := int64(512)
	if n == 128 {
		base = 513
	}
	for i := range o.words {
		group := o.contiguous[3*i : 3*i+3]
		o.words[i] = pack(group[0], group[1], group[2], base)
	}
	return o
}

type answers [count][]int32

func outputs(n int) (y answers) {
	for i := range y {
		y[i] = make([]int32, n*n)
	}
	return
}

func reference(a, b six, n int) answers {
	y := outputs(n)
	for v := range y {
		for i := range n {
			for k := range n {
				x := int32(a[v][i*n+k])
				for j := range n {
					y[v][i*n+j] += x * int32(b[v][k*n+j])
				}
			}
		}
	}
	return y
}

func methods(n int) []single.Method {
	r := rand.New(rand.NewPCG(553, uint64(n)))
	draw := func() (raw six) {
		for h := range raw {
			raw[h] = make([]int8, n*n)
			for i := range raw[h] {
				raw[h][i] = int8(r.IntN(3)) - 1
			}
		}
		return
	}
	a := prepare(draw(), false, n)
	var b [benchpair.Changes]*operand
	var pan [benchpair.Changes][count / 2]panInput
	var want [benchpair.Changes]answers
	for j := range b {
		b[j] = prepare(draw(), true, n)
		want[j] = reference(a.raw, b[j].raw, n)
		for h := range pan[j] {
			pan[j][h] = preparePan(a.raw[2*h], b[j].raw[2*h], a.raw[2*h+1], b[j].contiguous[2*h+1], n)
		}
	}
	y := outputs(n)
	var out []single.Method
	add := func(name string, f func(int)) {
		for j := range b {
			for h := range y {
				for i, x := range want[j][h] {
					y[h][i] = ^x
				}
			}
			f(j)
			for h := range y {
				if !slices.Equal(y[h], want[j][h]) {
					panic(fmt.Sprintf("%s n=%d batch %d result %d", name, n, j, h))
				}
			}
		}
		out = append(out, single.Method{Name: name, Run: func() {
			for j := range benchpair.Changes {
				f(j)
			}
		}})
	}
	add("dense", func(j int) {
		for h := range count {
			plain(y[h], a.raw[h], b[j].contiguous[h], n)
		}
	})
	work := make([]int32, 2*n)
	add("pan", func(j int) {
		for h := range pan[j] {
			pan[j][h].mul(y[2*h], y[2*h+1], work, n)
		}
	})
	add("radix", func(j int) {
		for h := range a.words {
			radix3(y[3*h], y[3*h+1], y[3*h+2], a.words[h], b[j].words[h], n)
		}
	})
	add("bits", func(j int) {
		for h := range count {
			binaryDot(y[h], a.signs[h], b[j].signs[h], n)
		}
	})
	if single.SGEMM != nil {
		tmp := make([]float32, n*n)
		add("blas32", func(j int) {
			for h := range count {
				single.SGEMM(tmp, a.fp[h], b[j].fp[h], n, n, n, n)
				for i, v := range tmp {
					y[h][i] = int32(v)
				}
			}
		})
	}
	return out
}

func main() {
	cmd := benchpair.Register(flag.CommandLine, 55301)
	flag.Parse()
	if flag.NArg() != 0 {
		panic("unexpected arguments")
	}
	var jobs []benchpair.Job
	for _, n := range []int{96, 128} {
		jobs = append(jobs, benchpair.Job{
			Name: fmt.Sprintf("six-%d", n), Group: "ternary", M: n, K: n, N: n,
			Methods: func() []single.Method { return methods(n) },
		})
	}
	cmd.Execute(jobs, "radix")
}
