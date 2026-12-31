package main

import (
	"fmt"
	"math/rand/v2"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// One ordinary matrix product per query, not a batch of six.
type rowData struct {
	m, k, n int
	a       []int8
	b       [benchpair.Changes][]int8
	want    [benchpair.Changes][]int32
}

func drawRows(c rectCase) *rowData {
	if c.m < 1 || c.k < 1 || c.k > 2047 || c.n < 1 {
		panic("invalid single product")
	}
	r := &rowData{m: c.m, k: c.k, n: c.n}
	g := rand.New(rand.NewPCG(c.seed, uint64(c.k)))
	draw := func(size int) []int8 {
		z := make([]int8, size)
		for j := range z {
			z[j] = int8(g.IntN(3)) - 1
		}
		return z
	}
	r.a = draw(r.m * r.k)
	for j := range r.b {
		r.b[j] = draw(r.k * r.n)
	}
	r.reference()
	return r
}

func (r *rowData) reference() {
	for h, b := range r.b {
		w := make([]int32, r.m*r.n)
		for i := range r.m {
			row := w[i*r.n:][:r.n]
			for j := range r.k {
				x := int32(r.a[i*r.k+j])
				for k, v := range b[j*r.n:][:r.n] {
					row[k] += x * int32(v)
				}
			}
		}
		r.want[h] = w
	}
}

func (r *rowData) verify(name string, dst []float32, f func(int)) single.Method {
	for h, w := range r.want {
		for i := range dst {
			dst[i] = 9999
		}
		f(h)
		for i, x := range w {
			if dst[i] != float32(x) {
				panic(fmt.Sprintf("%s batch %d offset %d got %v want %d", name, h, i, dst[i], x))
			}
		}
	}
	return single.Method{Name: name, Run: func() {
		for h := range r.b {
			f(h)
		}
	}}
}

var rowMethods func(*rowData) []single.Method
var rangeMethods func(*rowData) []single.Method

func rangeCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{160, 176, 192, 208, 224} {
			cases = append(cases, rectCase{fmt.Sprintf("range-%d%s", k, tag), 384, k, 384, []uint64{553, 13553, 14553}[i]})
		}
	}
	return cases
}

func rangeJobs() []benchpair.Job {
	if rangeMethods == nil || single.BLASSequence == nil {
		panic("-range needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range rangeCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "range", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return rangeMethods(drawRows(c)) }})
	}
	return jobs
}

var columnMethods func(*rowData) []single.Method

func columnJobs() []benchpair.Job {
	if columnMethods == nil || single.BLASSequence == nil {
		panic("-columns needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{128, 256, 512, 1024} {
			c := rectCase{fmt.Sprintf("columns-%d%s", n, tag), n, n, n, []uint64{19553, 20553, 21553}[i]}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "columns", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return columnMethods(drawRows(c)) }})
		}
	}
	return jobs
}

var crossMethods func(*rowData) []single.Method

func crossJobs() []benchpair.Job {
	if crossMethods == nil || single.SGEMM == nil {
		panic("-cross needs GOEXPERIMENT=simd with -tags accelerate")
	}
	var jobs []benchpair.Job
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{32, 128, 512, 1024} {
			k := max(512, n)
			c := rectCase{fmt.Sprintf("cross-%d%s", n, tag), k, k, n, []uint64{553, 15553, 16553}[i]}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "cross", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return crossMethods(drawRows(c)) }})
		}
	}
	return jobs
}

var sequenceMethods func(*rowData) []single.Method

func sequenceJobs() []benchpair.Job {
	if sequenceMethods == nil || single.BLASSequence == nil {
		panic("-sequence needs GOEXPERIMENT=simd with -tags accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range tripleCases() {
		if c.k != 176 && c.k != 256 && c.k != 272 {
			continue
		}
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "sequence", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return sequenceMethods(drawRows(c)) }})
	}
	return jobs
}

var tileMethods func(*rowData) []single.Method

func tileJobs() []benchpair.Job {
	if tileMethods == nil || single.SGEMM == nil {
		panic("-tile needs GOEXPERIMENT=simd with -tags accelerate")
	}
	var jobs []benchpair.Job
	for i, tag := range []string{"", "-a", "-b"} {
		sizes := []int{512, 1024}
		if i == 0 {
			sizes = []int{256, 384, 512, 1024}
		}
		for _, n := range sizes {
			c := rectCase{fmt.Sprintf("tile-%d%s", n, tag), n, n, n, []uint64{553, 11553, 12553}[i]}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "tile", M: n, K: n, N: n, Methods: func() []single.Method { return tileMethods(drawRows(c)) }})
		}
	}
	return jobs
}

var storageMethods func(*rowData) []single.Method

func storageJobs() []benchpair.Job {
	if storageMethods == nil || single.SGEMM == nil {
		panic("-storage needs GOEXPERIMENT=simd with -tags accelerate")
	}
	var jobs []benchpair.Job
	for i, tag := range []string{"", "-a", "-b"} {
		sizes := []int{128, 256, 512}
		if i == 0 {
			sizes = []int{128, 256, 512, 1024}
		}
		for _, n := range sizes {
			c := rectCase{fmt.Sprintf("store-%d%s", n, tag), n, n, n, []uint64{553, 15553, 16553}[i]}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "storage", M: n, K: n, N: n, Methods: func() []single.Method { return storageMethods(drawRows(c)) }})
		}
	}
	return jobs
}

var tripleMethods func(*rowData) []single.Method

func tripleCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		depths := []int{176, 256, 272}
		if i == 0 {
			depths = []int{128, 176, 192, 256, 272, 288, 320}
		}
		for _, k := range depths {
			out = append(out, rectCase{fmt.Sprintf("panel-%d%s", k, tag), 384, k, 384, []uint64{553, 13553, 14553}[i]})
		}
	}
	return out
}

func tripleJobs() []benchpair.Job {
	if tripleMethods == nil || single.SGEMM == nil {
		panic("-triple needs GOEXPERIMENT=simd with -tags accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range tripleCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "triple", M: c.m, K: c.k, N: c.n,
			Methods: func() []single.Method { return tripleMethods(drawRows(c)) }})
	}
	return jobs
}

func rowJobs() []benchpair.Job {
	if rowMethods == nil || single.SGEMM == nil {
		panic("-rows needs GOEXPERIMENT=simd with -tags accelerate")
	}
	var jobs []benchpair.Job
	for _, s := range []struct {
		tag   string
		seed  uint64
		sizes []int
	}{
		{"", 553, []int{96, 128, 192, 256, 384, 512, 768, 1024}},
		{"-a", 11553, []int{128, 256, 512}},
		{"-b", 12553, []int{128, 256, 512}},
	} {
		for _, n := range s.sizes {
			c := rectCase{fmt.Sprintf("square-%d%s", n, s.tag), n, n, n, s.seed}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: "rows", M: n, K: n, N: n,
				Methods: func() []single.Method { return rowMethods(drawRows(c)) }})
		}
	}
	return jobs
}
