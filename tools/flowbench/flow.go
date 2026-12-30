package main

import (
	"fmt"
	"slices"

	"fmatrix/factorgrid"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/flowcases"
	"fmatrix/internal/single"
)

// One benchmark repetition consists of four separate width-one calls.
// Compilation, worker allocation and validation belong in Job.Methods.
func flowJobs() []benchpair.Job {
	cases := flowcases.Examples()
	jobs := make([]benchpair.Job, 0, len(cases))
	for _, c := range cases {
		jobs = append(jobs, benchpair.Job{
			Name: c.Name, Group: c.Group, M: c.M, K: c.K, N: c.N,
			Methods: func() []single.Method { return flowMethods(c, true) },
		})
	}
	return jobs
}

type flowQuery struct {
	name        string
	x, original [benchpair.Changes][]int64
	want        [benchpair.Changes][]int64
	out         []int64
}

// Independent, uncompressed dot products using unsigned word arithmetic.
func flowOracle(c flowcases.Case) flowQuery {
	if c.N != 1 || c.M < 1 || c.K < 1 || len(c.A)%c.K != 0 || len(c.A)/c.K != c.M {
		panic("flowbench: invalid scalar case " + c.Name)
	}
	q := flowQuery{name: c.Name, x: c.B, out: make([]int64, c.M)}
	for k, x := range c.B {
		if len(x) != c.K {
			panic("flowbench: invalid right matrix " + c.Name)
		}
		q.original[k] = slices.Clone(x)
		q.want[k] = make([]int64, c.M)
		for i := range c.M {
			var sum uint64
			for j, a := range c.A[i*c.K : (i+1)*c.K] {
				sum += uint64(a) * uint64(x[j])
			}
			q.want[k][i] = int64(sum)
		}
	}
	return q
}

func (q *flowQuery) method(name string, mul func(y, x []int64) error) single.Method {
	// Poison every word, including expected zeros. A second cycle tests
	// the transition from the fourth input back to the first.
	for range 2 {
		for k, want := range q.want {
			for i, v := range want {
				q.out[i] = ^v
			}
			if err := mul(q.out, q.x[k]); err != nil {
				panic(fmt.Errorf("%s/%s right %d: %w", q.name, name, k, err))
			}
			if !slices.Equal(q.out, want) || !slices.Equal(q.x[k], q.original[k]) {
				panic(fmt.Sprintf("%s/%s right %d: wrong product or changed input", q.name, name, k))
			}
		}
	}
	// Reuse the same destination and four input buffers for every method.
	// Do not capture the oracle, hash answers or reset workers in the driver.
	out, rhs := q.out, q.x
	return single.Method{Name: name, Run: func() {
		for k := range benchpair.Changes {
			if err := mul(out, rhs[k]); err != nil {
				panic(err)
			}
		}
	}}
}

func flowMethods(c flowcases.Case, benchmark bool) []single.Method {
	q := flowOracle(c)
	shape := factorgrid.MergeBalanced
	if c.Prefix {
		shape = factorgrid.MergePrefix
	}
	direct, err := factorgrid.CompileMergeDirectFlow(c.A, c.M, c.K, shape)
	if err != nil {
		panic(err)
	}
	// All propagation policies and the flat loop use exactly this graph.
	p := direct.Flow()
	var methods []single.Method
	add := func(name string, mul func(y, x []int64) error) {
		methods = append(methods, q.method(name, mul))
	}
	for _, policy := range [...]struct {
		name string
		mode factorgrid.MergeFlowMode
	}{
		{"positive", factorgrid.FlowPositive},
		{"ready", factorgrid.FlowReady},
		{"guarded", factorgrid.FlowGuarded},
		{"immediate", factorgrid.FlowImmediate},
		{"deferred", factorgrid.FlowDeferred},
		{"credit", factorgrid.FlowCredit},
		{"static", factorgrid.FlowDense},
	} {
		worker := p.NewWorker()
		add(policy.name, func(y, x []int64) error {
			_, err := worker.Mul(y, x, 1, policy.mode)
			return err
		})
	}
	lazy := p.NewLazyWorker()
	add("lazy", func(y, x []int64) error {
		_, err := lazy.Mul(y, x, 1, factorgrid.FlowPositive)
		return err
	})
	memo, err := p.NewLazyMemoWorker(64)
	if err != nil {
		panic(err)
	}
	add("memo", func(y, x []int64) error {
		_, err := memo.Mul(y, x, 1, factorgrid.FlowPositive)
		return err
	})
	worker := direct.NewWorker()
	add("direct", func(y, x []int64) error {
		_, err := worker.Mul(y, x, 1, factorgrid.FlowPositive)
		return err
	})
	flat := p.Flat()
	values := make([]int64, flat.WorkLen(1))
	add("flat", func(y, x []int64) error { return flat.Mul(y, x, 1, values) })
	for _, name := range [...]string{"csc", "cscdiff", "ddc4zero"} {
		control, err := flowcases.Compile(name, c.A, c.M, c.K)
		if err != nil {
			panic(err)
		}
		work := make([]int64, control.WorkLen(1))
		add(name, func(y, x []int64) error { return control.Mul(y, x, 1, work) })
	}
	add("dense", func(y, x []int64) error {
		for i := range c.M {
			var sum int64
			for t, v := range c.A[i*c.K:][:c.K] {
				sum += v * x[t]
			}
			y[i] = sum
		}
		return nil
	})
	if benchmark {
		return benchpair.AddExact(methods, c.A, c.B, q.want, c.M, c.K, 1, true)
	}
	return methods
}
