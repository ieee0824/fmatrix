// Command layerprobe checks a fixed-weight operator against an
// independent product on the whole Boolean cube. It collects no timing.
package main

import (
	"encoding/csv"
	"fmatrix/factorgrid"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
)

// For each point the two by two matrix is [1 1; 2 1]. An input
// supported on r-subsets and read out on those subsets therefore
// has entry 2^|X minus Y|. There is no inclusion table in this oracle.
func cube(v []int64) {
	for size := 1; size < len(v); size *= 2 {
		for i := 0; i < len(v); i += 2 * size {
			a, b := v[i:i+size], v[i+size:i+2*size]
			for j, x := range a {
				s := x + b[j]
				a[j], b[j] = s, x+s
			}
		}
	}
}

type sample struct{ k, r int }

func (s sample) run() []string {
	d := make([]int64, s.r+1)
	for j := range d {
		d[j] = 1 << j
	}
	p, err := factorgrid.CompileIntersection(s.k, d)
	if err != nil {
		panic(err)
	}
	n := p.Order()
	in := make([]int64, n)
	ref := make([]int64, 1<<s.k)
	rng := rand.New(rand.NewPCG(uint64(s.k), uint64(s.r)))
	used := 0
	for i := range ref {
		if bits.OnesCount(uint(i)) == s.r {
			v := int64(rng.Uint64())
			ref[i], in[used] = v, v
			used++
		}
	}
	if used != n {
		panic("wrong order")
	}
	cube(ref)
	work := make([]int64, p.WorkLen())
	for i := range work {
		work[i] = int64(rng.Uint64())
	}
	if err := p.Mul(in, in, 1, work); err != nil {
		panic(err)
	}
	var check uint64
	used = 0
	for i, v := range ref {
		if bits.OnesCount(uint(i)) == s.r {
			if in[used] != v {
				panic(fmt.Sprintf("k=%d r=%d rank=%d", s.k, s.r, used))
			}
			used++
			check += uint64(used) * uint64(v)
		}
	}
	st := p.Stats()
	row := []any{s.k, s.r, n, 8 * uint64(n) * uint64(n), p.RetainedBytes(), 8 * p.WorkLen(), 8 * len(ref), st.Multiplies, st.Additions, uint64(s.k) * uint64(len(ref)), used, fmt.Sprintf("%016x", check)}
	out := make([]string, len(row))
	for i, v := range row {
		out[i] = fmt.Sprint(v)
	}
	return out
}

var shapes = []sample{{8, 4}, {12, 6}, {16, 8}, {18, 9}, {20, 2}, {20, 4}, {20, 8}, {20, 10}, {22, 11}, {24, 12}}

func main() {
	w := csv.NewWriter(os.Stdout)
	if err := w.Write([]string{"points", "weight", "order", "dense_B", "plan_B", "work_B", "cube_B", "multiplies", "adds", "cube_adds", "checked", "weighted_sum"}); err != nil {
		panic(err)
	}
	for _, s := range shapes {
		if err := w.Write(s.run()); err != nil {
			panic(err)
		}
		w.Flush()
		if err := w.Error(); err != nil {
			panic(err)
		}
	}
}
