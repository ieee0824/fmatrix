// Command centercheck compares a direct product, joint projections and
// a sparse correction. Use -json for inputs and dense answers.
//
// Small independent reference. Labels are bit masks, not ranks. All scalar
// arithmetic, including differences and accumulation, uses Go int64 wrap.
// Enumeration can be exponential: run this on small test plans only.
package main

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"os"
)

type Example struct {
	Name       string
	Rows, Cols []uint64
	P, Q       uint64
	F, Input   []int64
}

func pop(x uint64) int { return bits.OnesCount64(x) }

func example(name string, x, y []uint64, p, q uint64, h int) Example {
	e := Example{name, x, y, p, q, make([]int64, h+1), make([]int64, len(y))}
	a, b := int64(1), int64(1)
	for j := range e.F {
		e.F[j] = a + b
		a, b = 3*a, 2*b
	}
	for j := range e.Input {
		e.Input[j] = int64((uint64(1) << 63) + uint64(j)*0x9e3779b97f4a7c15)
	}
	return e
}

func Generate() []Example {
	const hi uint64 = 1 << 63
	odd := Example{"duplicates", []uint64{hi | 9, 2, 0, hi | 1, 2, hi, 5, 0},
		[]uint64{9, hi | 2, hi, 0, hi | 2, 1}, hi | 4, 11,
		[]int64{-1 << 63, 1<<63 - 1, -7, 0}, []int64{-3, 7, 1<<63 - 1, 1, -7, -1 << 63}}
	out := []Example{
		odd,
		example("empty-rows", nil, []uint64{hi, hi, 0}, 3, 9, 0),
		example("empty-cols", []uint64{hi, 1, 1}, nil, 1, 2, 0),
		example("negative-index", []uint64{0, 0}, []uint64{0}, 3, 3, 0),
		example("past-profile", []uint64{1}, []uint64{2}, 2, 1, 0),
		example("shared-bit-63", []uint64{hi, 1, 0, hi | 1}, []uint64{hi | 1, hi, 0}, hi, 0, 2),
		// Huge individual downsets, but the common downset has only 65 leaves.
		example("one-dense-label", []uint64{^uint64(0)}, ball(0), 0, 0, 1),
	}
	const p uint64 = 0xffffffff
	x, y := ball(p), ball(^p)
	out = append(out,
		example("ball-origin", x, y, 0, 0, 2),
		example("ball-common", x, y, p, p, 2),
		example("ball-split", x, y, p, ^p, 2),
		example("ball-split-padded", x, y, p, ^p, 33))
	x, y = make([]uint64, 256), make([]uint64, 256)
	for i := range x {
		x[i], y[i] = uint64((13*i+9)%256), uint64((181*i+87)%256)
	}
	out = append(out, example("cube-permuted", x, y, 0, 0, 8))
	// Full left/right masks are absent, with different missing labels.
	x, y = []uint64{11, 7, 0, 9, 1, 7, 13, 12}, []uint64{0, 10, 4, 1, 2, 14, 0, 6, 8}
	for p := uint64(0); p < 16; p++ {
		for q := uint64(0); q < 16; q++ {
			e := example(fmt.Sprintf("thin-%x-%x", p, q), x, y, p, q, 3)
			e.F = []int64{-1 << 63, -1, 1<<63 - 1, 37}
			out = append(out, e)
		}
	}
	return out
}

func ball(center uint64) []uint64 {
	x := make([]uint64, 65)
	for i := 0; i < 64; i++ {
		x[i] = center ^ (uint64(1) << ((13*i + 7) % 64))
	}
	x[64] = center
	return x
}

// Dense oracle. Only actual intersections need to be in the supplied profile.
func Dense(e Example) []int64 {
	if len(e.Input) != len(e.Cols) {
		panic("input length")
	}
	out := make([]int64, len(e.Rows))
	for i, x := range e.Rows {
		for j, y := range e.Cols {
			out[i] += e.F[pop(x&y)] * e.Input[j]
		}
	}
	return out
}

type key struct {
	mask uint64
	bias int
}

func labels(x []uint64, p, q uint64) []key {
	t := make([]key, len(x))
	for i, m := range x {
		t[i] = key{m ^ p, pop(m & q)}
	}
	return t
}

// Project to common coordinates, retaining the full bias. Keep a zero sum
// as a live key. The inverse indices restore physical order and copies.
func fold(x []key, v []int64, mask uint64) ([]key, []int64, []int) {
	var out []key
	var sum []int64
	index := make([]int, len(x))
	ids := make(map[key]int)
	for i, k := range x {
		k.mask &= mask
		j, found := ids[k]
		if !found {
			j = len(out)
			ids[k] = j
			out = append(out, k)
			if v != nil {
				sum = append(sum, v[i])
			}
		} else if v != nil {
			sum[j] += v[i]
		}
		index[i] = j
	}
	return out, sum, index
}

func project(x, y []key, v []int64) ([]key, []key, []int64, []int, uint64) {
	var a, b uint64
	for _, k := range x {
		a |= k.mask
	}
	for _, k := range y {
		b |= k.mask
	}
	r := a & b
	u, _, ix := fold(x, nil, r)
	w, val, _ := fold(y, v, r)
	return u, w, val, ix, r
}

func restore(z []int64, index []int) []int64 {
	out := make([]int64, len(index))
	for i, j := range index {
		out[i] = z[j]
	}
	return out
}

type Stats struct {
	Leaves, PX, PY, LX, LY, Adds, Muls int
}

// Simultaneous projection. P=Q=0 is the ordinary common-subset method.
// The table covers [-64,64]; outside F, fill can be any fixed scalar.
func Center(e Example, fill int64) ([]int64, Stats) {
	var s Stats
	if len(e.Rows) == 0 || len(e.Cols) == 0 {
		return make([]int64, len(e.Rows)), s
	}
	var d [65][129]int64
	for i := range d[0] {
		d[0][i] = fill
		if i >= 64 && i-64 < len(e.F) {
			d[0][i] = e.F[i-64]
		}
	}
	for h := 1; h <= 64; h++ {
		for i := 0; i+h < 129; i++ {
			d[h][i] = d[h-1][i+1] - d[h-1][i]
		}
	}
	c := pop(e.P & e.Q)
	var walk func([]key, []key, []int64, uint64) []int64
	walk = func(rows, cols []key, in []int64, t uint64) []int64 {
		x, y, v, ix, r := project(rows, cols, in)
		s.Adds += len(cols) - len(y)
		if r == 0 {
			s.Leaves++
			s.LX += len(x)
			s.LY += len(y)
			s.Muls += len(x) * len(y)
			s.Adds += len(x) * (len(y) - 1)
			h, neg := pop(t), pop(t&(e.P^e.Q))
			z := make([]int64, len(x))
			for i, a := range x {
				for j, b := range y {
					k := 64 + a.bias + b.bias - c - neg
					if k < 0 || k+h > 128 {
						panic("difference table range")
					}
					w := d[h][k]
					if neg&1 != 0 {
						w = -w
					}
					if j == 0 {
						z[i] = w * v[j]
					} else {
						z[i] += w * v[j]
					}
				}
			}
			return restore(z, ix)
		}
		bit := r & -r
		var tx, ty []key
		var where []int
		var tv []int64
		for i, k := range x {
			x[i].mask &^= bit
			if k.mask&bit != 0 {
				tx = append(tx, x[i])
				where = append(where, i)
			}
		}
		for j, k := range y {
			y[j].mask &^= bit
			if k.mask&bit != 0 {
				ty = append(ty, y[j])
				tv = append(tv, v[j])
			}
		}
		z := walk(x, y, v, t)
		add := walk(tx, ty, tv, t|bit)
		for i, j := range where {
			z[j] += add[i]
		}
		s.PX += len(tx)
		s.PY += len(ty)
		s.Adds += len(tx)
		return restore(z, ix)
	}
	z := walk(labels(e.Rows, e.P, e.Q), labels(e.Cols, e.Q, e.P), e.Input, 0)
	if s.Adds != len(e.Cols)+s.PX+s.PY+s.Muls-s.LX-s.LY {
		panic("addition count")
	}
	return z, s
}

// Strong comparator: first apply a small matrix indexed only by biases.
// Correct one entry per projected pair sharing at least one residual bit.
// No intersection subset is enumerated. Structural counts charge all
// coefficients, including zeros. Preparing coefficients is separate.
type SparseStats struct {
	Hits, Pairs, Adds, Muls int
}

func Postings(e Example) ([]int64, SparseStats) {
	var s SparseStats
	if len(e.Rows) == 0 || len(e.Cols) == 0 {
		return make([]int64, len(e.Rows)), s
	}
	x, y, v, ix, _ := project(labels(e.Rows, e.P, e.Q), labels(e.Cols, e.Q, e.P), e.Input)
	c := pop(e.P & e.Q)
	f := func(i int) int64 {
		if i < 0 || i >= len(e.F) {
			return 0
		}
		return e.F[i]
	}
	var postings [64][]int
	sum := make(map[int]int64)
	for j, k := range y {
		sum[k.bias] += v[j]
		for m := k.mask; m != 0; m &= m - 1 {
			u := bits.TrailingZeros64(m)
			postings[u] = append(postings[u], j)
		}
	}
	base := make(map[int]int64)
	seen := make([]int, len(y))
	z := make([]int64, len(x))
	for i, a := range x {
		val, ok := base[a.bias]
		if !ok {
			for b, w := range sum {
				val += f(a.bias+b-c) * w
			}
			base[a.bias] = val
		}
		for m := a.mask; m != 0; m &= m - 1 {
			for _, j := range postings[bits.TrailingZeros64(m)] {
				s.Hits++
				if seen[j] == i+1 {
					continue
				}
				seen[j] = i + 1
				s.Pairs++
				b := y[j]
				u := a.mask & b.mask
				start := a.bias + b.bias - c
				k := start + pop(u) - 2*pop(u&(e.P^e.Q))
				val += (e.F[k] - f(start)) * v[j]
			}
		}
		z[i] = val
	}
	s.Adds = len(e.Cols) - len(sum) + len(base)*(len(sum)-1) + s.Pairs
	s.Muls = len(base)*len(sum) + s.Pairs
	return restore(z, ix), s
}

func verify(e Example, want, got []int64) {
	if len(got) != len(want) {
		panic(e.Name + ": output length")
	}
	for i, w := range want {
		if got[i] != w {
			panic(fmt.Sprintf("%s row %d got %d want %d", e.Name, i, got[i], w))
		}
	}
}

type Row struct {
	Example
	Answer []int64
	Tree   Stats
	Sparse SparseStats
}

func generated() []Row {
	var rows []Row
	for _, e := range Generate() {
		want := Dense(e)
		y, t := Center(e, 0)
		verify(e, want, y)
		y, _ = Center(e, -271)
		verify(e, want, y)
		y, s := Postings(e)
		verify(e, want, y)
		switch e.Name {
		case "ball-origin":
			if t.Leaves != 1089 || t.Adds != 3168 || t.Muls != 1089 {
				panic(e.Name)
			}
		case "ball-common":
			if t.Leaves != 65 || t.Adds != 2208 || t.Muls != 132 {
				panic(e.Name)
			}
		case "ball-split", "ball-split-padded":
			if t.Leaves != 65 || t.Adds != 129 || t.Muls != 68 || s.Pairs != 64 || s.Hits != 64 {
				panic(e.Name)
			}
		case "cube-permuted":
			if t.Adds != 2048 || t.Muls != 256 || s.Pairs != 58975 || s.Hits != 131072 {
				panic(e.Name)
			}
		}
		rows = append(rows, Row{e, want, t, s})
	}
	return rows
}

func main() {
	rows := generated()
	if len(os.Args) == 2 && os.Args[1] == "-json" {
		enc := json.NewEncoder(os.Stdout)
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				panic(err)
			}
		}
		return
	}
	fmt.Println("name,m,n,p_hex,q_hex,leaves,px,py,lx,ly,adds,muls,hits,pairs,post_adds,post_muls")
	for _, r := range rows {
		t, s := r.Tree, r.Sparse
		fmt.Printf("%s,%d,%d,%016x,%016x,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			r.Name, len(r.Rows), len(r.Cols), r.P, r.Q, t.Leaves, t.PX, t.PY, t.LX, t.LY, t.Adds, t.Muls,
			s.Hits, s.Pairs, s.Adds, s.Muls)
	}
}
