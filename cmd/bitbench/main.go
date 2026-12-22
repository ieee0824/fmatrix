// Command bitbench compares packed integer products on one CPU thread.
package main

import (
	"flag"
	"fmatrix/internal/single"
	"fmatrix/lowbit"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type trial struct {
	m, k, n, w, x, count int
	states               int
	index                map[string]indexSize
	a, b                 []int8
	c                    []int32
	want                 []int32
	names                []string
	methods              []single.Method
	info                 map[string]size
}

type size struct {
	left, right, scratch int64
}

func makeTrial(spec string, w, x, count int, names []string, seed uint64) *trial {
	return inputTrial(spec, w, x, count, names, seed, "uniform")
}

func inputTrial(spec string, w, x, count int, names []string, seed uint64, distribution string) *trial {
	fields := strings.Split(spec, "x")
	if len(fields) != 3 || count < 1 || count > 256 || !slices.Contains([]int{1, 2, 4, 8}, w) || !slices.Contains([]int{1, 2, 4, 8}, x) {
		panic("need MxKxN, valid widths and 1..256 right operands")
	}
	var dims [3]int
	for j, v := range fields {
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 || n > 1<<17 {
			panic("invalid dimension")
		}
		dims[j] = n
	}
	m, k, n := dims[0], dims[1], dims[2]
	if int64(m)*int64(k) > 1<<27 || (int64(m)+int64(k))*int64(n)*int64(count) > 1<<25 || k > (1<<24)>>uint(w+x-2) {
		panic("fixture too large or outside exact FP32 dot bound")
	}
	rng := rand.New(rand.NewPCG(seed, 0x72362))
	draw := func(n, w int) []int8 {
		v := make([]int8, n)
		for i := range v {
			v[i] = int8(int(rng.Uint32()>>uint(32-w)) - (1 << (w - 1)))
		}
		return v
	}
	p := &trial{m: m, k: k, n: n, w: w, x: x, count: count, names: names, info: make(map[string]size),
		a: draw(m*k, w), b: draw(k*n*count, x), c: make([]int32, m*n), want: make([]int32, m*n*count)}
	for i := 1; i < count; i++ {
		if slices.Equal(p.rhs(i-1), p.rhs(i)) {
			panic("duplicate right input")
		}
	}
	p.distribute(distribution, seed)
	p.reference()
	return p
}

func (p *trial) rhs(i int) []int8     { return p.b[i*p.k*p.n : (i+1)*p.k*p.n] }
func (p *trial) result(i int) []int32 { return p.want[i*p.m*p.n : (i+1)*p.m*p.n] }

// The bound in makeTrial guarantees exact FP32 products and partial
// sums in any order, in addition to exactness of this int64 oracle.
func (p *trial) reference() {
	for q := range p.count {
		b, c := p.rhs(q), p.result(q)
		acc := make([]int64, p.n)
		for i := range p.m {
			clear(acc)
			for h, v := range p.a[i*p.k : (i+1)*p.k] {
				for j, x := range b[h*p.n : (h+1)*p.n] {
					acc[j] += int64(v) * int64(x)
				}
			}
			for j, v := range acc {
				c[i*p.n+j] = int32(v)
			}
		}
	}
}

func (p *trial) wantMethod(name string) bool { return slices.Contains(p.names, name) }

func (p *trial) integer(name string, s size, run func(int) error) {
	if !p.wantMethod(name) {
		return
	}
	for i := range p.count {
		for j := range p.c {
			p.c[j] = math.MinInt32
		}
		if err := run(i); err != nil {
			panic(err)
		}
		if !slices.Equal(p.c, p.result(i)) {
			panic(fmt.Sprintf("%s differs on right %d", name, i))
		}
	}
	cycle := func() {
		for i := range p.count {
			if err := run(i); err != nil {
				panic(err)
			}
		}
	}
	p.methods = append(p.methods, single.Method{Name: name, Run: cycle})
	p.info[name] = s
}

func floats(x []int8) []float32 {
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = float32(v)
	}
	return y
}

var alternateBLAS func(c, a, b, tmp []float32, m, k, n, count, flags, panelRows int) func(int)

var layouts = []struct {
	name         string
	flags, panel int
}{
	{"gemm-at", 1, 0}, {"gemm-bt", 2, 0}, {"gemm-tt", 3, 0},
	{"gemv-cols", 4, 0}, {"gemv-bt", 6, 0}, {"gemv-pack", 14, 0}, {"gemv-tpack", 15, 0},
	{"gemm-64", 1, 64}, {"gemm-256", 1, 256}, {"gemm-512", 1, 512},
}

func transposeInputs(x []float32, m, n, panel int) []float32 {
	if panel == 0 {
		panel = m
	}
	y := make([]float32, len(x))
	for off := 0; off < len(x); off += m * n {
		for start := 0; start < m; start += panel {
			h := min(panel, m-start)
			for a := 0; a < h; a += 32 {
				for b := 0; b < n; b += 32 {
					for i := a; i < min(a+32, h); i++ {
						for j := b; j < min(b+32, n); j++ {
							y[off+start*n+j*h+i] = x[off+(start+i)*n+j]
						}
					}
				}
			}
		}
	}
	return y
}

func (p *trial) blas() {
	if single.BLASBatch == nil {
		return
	}
	m, k, n := p.m, p.k, p.n
	a, b, c := floats(p.a), floats(p.b), make([]float32, len(p.c))
	var at, bt, tmp []float32
	add := func(name string, vector bool, flags, panel int) {
		if !p.wantMethod(name) {
			return
		}
		left, right := a, b
		if panel > 0 {
			left = transposeInputs(a, m, k, panel)
		} else if flags&1 != 0 {
			if at == nil {
				at = transposeInputs(a, m, k, 0)
			}
			left = at
		}
		if flags&2 != 0 {
			if bt == nil {
				bt = transposeInputs(b, k, n, 0)
			}
			right = bt
		}
		var scratch []float32
		if flags&8 != 0 {
			if tmp == nil {
				tmp = make([]float32, m)
			}
			scratch = tmp
		}
		batch := func(start, count int) func(int) {
			x := right[start*k*n : (start+count)*k*n]
			if flags == 0 {
				return single.BLASSequence(c, left, x, m, k, n, k, vector, count)
			}
			return alternateBLAS(c, left, x, scratch, m, k, n, count, flags, panel)
		}
		check := func(i int) {
			for j, v := range p.result(i) {
				if c[j] != float32(v) {
					panic("BLAS differs from integer product")
				}
			}
		}
		for i := range p.count {
			for j := range c {
				c[j] = float32(math.NaN())
			}
			batch(i, 1)(1)
			check(i)
		}
		timed := batch(0, p.count)
		timed(2)
		check(p.count - 1)
		p.methods = append(p.methods, single.Method{Name: name, Run: func() { timed(1) }, Batch: timed})
		p.info[name] = size{4 * int64(m*k), 4 * int64(k*n), 4 * int64(len(scratch))}
	}
	add("blas", n == 1, 0, 0)
	add("sgemm", false, 0, 0)
	if alternateBLAS != nil {
		for _, layout := range layouts {
			add(layout.name, false, layout.flags, layout.panel)
		}
	}
}

func (p *trial) pack(w, x int) (*lowbit.Left, []*lowbit.Right) {
	l, err := lowbit.PackLeft(p.a, p.m, p.k, w)
	if err != nil {
		panic(err)
	}
	r := make([]*lowbit.Right, p.count)
	for q := range r {
		r[q], err = lowbit.PackRight(p.rhs(q), p.k, p.n, x)
		if err != nil {
			panic(err)
		}
	}
	return l, r
}

var controls func(*trial, *lowbit.Left, []*lowbit.Right)

func (p *trial) setup() {
	l, r := p.pack(p.w, p.x)
	p.entropy(l, r)
	p.indexes(l, r)
	p.tiles()
	p.integer("prefix", size{l.Bytes(), r[0].Bytes(), 0}, func(i int) error { return l.Mul(p.c, r[i]) })
	if p.wantMethod("right8") {
		plain := make([]*lowbit.Right, p.count)
		for q := range plain {
			z, err := lowbit.PackRight(p.rhs(q), p.k, p.n, 8)
			if err != nil {
				panic(err)
			}
			plain[q] = z
		}
		p.integer("right8", size{l.Bytes(), plain[0].Bytes(), 0}, func(i int) error { return l.Mul(p.c, plain[i]) })
	}
	if p.n == 1 {
		p.integer("fresh", size{l.Bytes(), int64(p.k), 0}, func(i int) error { return l.MulVec(p.c, p.rhs(i)) })
	}
	if p.wantMethod("bytes") {
		a, b := p.pack(8, 8)
		p.integer("bytes", size{a.Bytes(), b[0].Bytes(), 0}, func(i int) error { return a.Mul(p.c, b[i]) })
	}
	if controls != nil {
		controls(p, l, r)
	}
	if p.wantMethod("blas") || p.wantMethod("sgemm") || uses(p.names, "gemv-") || uses(p.names, "gemm-") {
		p.blas()
	}
	for _, name := range p.names {
		if _, ok := p.info[name]; !ok {
			panic("unknown or unavailable method " + name)
		}
	}
}

func main() {
	cases := flag.String("cases", "384x1280x1,384x4096x3", "M x K x N list without spaces")
	names := flag.String("methods", "prefix,bytes", "also right8, fresh for one column, tile/tilebytes with optional -fresh, ans4/ans8 with optional strip/all, blas/sgemm with accelerate, tail/serial/shift/scaled/expand/tilescaled and ans4go/ans8go with benchcontrol")
	wa := flag.Int("left", 4, "left signed width")
	wb := flag.Int("right", 8, "right signed width")
	count := flag.Int("rights", 1, "distinct right operands in a cycle")
	dist := flag.String("dist", "uniform", "left distribution: uniform, bell, narrow, coupled, adjacent")
	seed := flag.Uint64("seed", 45, "input seed")
	order := flag.Uint64("order", 921, "order seed")
	pairs := flag.Int("pairs", 8, "forward/reverse pairs")
	probe := flag.Duration("probe", 6*time.Millisecond, "duration of each reference probe")
	target := flag.Duration("target", 15*time.Millisecond, "target time per batch")
	flag.Parse()
	defer single.Start()()
	columns := []string{"case", "seed", "order_seed", "input_bytes", "scratch_bytes", "retained_bytes", "left_bytes", "right_bytes", "macs", "max_abs", "max_scaled", "rights", "cycles", "left_width", "right_width", "dot_available"}
	selected := strings.Split(*names, ",")
	tiled := uses(selected, "tile")
	if tiled {
		columns = append(columns, "i8mm_available")
	}
	index := uses(selected, "idx")
	entropy := uses(selected, "ans") || index
	if entropy {
		columns = append(columns, "single_bits", "pair_bits", "mutual_bits", "ans_default")
	}
	if index {
		columns = append(columns, "index_bits", "exceptions", "row_order", "local_slots")
	}
	out := single.NewOutput(os.Stdout, columns...)
	for i, spec := range strings.Split(*cases, ",") {
		p := inputTrial(spec, *wa, *wb, *count, selected, *seed, *dist)
		p.setup()
		var prof profile
		if entropy {
			prof = p.profile()
		}
		sch := single.Schedule{Pairs: *pairs, Seed: *order + uint64(i), Probe: *probe, Target: *target}
		key := fmt.Sprintf("%s-w%da%d@%d", spec, p.w, p.x, p.count)
		if *dist != "uniform" {
			key += "-" + *dist
		}
		fmt.Fprintln(os.Stderr, key, len(p.methods), "verified")
		sch.Run(p.methods, func(s single.Sample) {
			u := p.info[s.Method]
			cycles := s.Reps
			s.Reps *= p.count
			fields := []any{key, *seed, sch.Seed, u.left + u.right, u.scratch, u.left + u.right*int64(p.count), u.left, u.right, int64(p.m) * int64(p.k) * int64(p.n), 0, 0, p.count, cycles, p.w, p.x, lowbit.HasDot()}
			if tiled {
				fields = append(fields, lowbit.HasI8MM())
			}
			if entropy {
				fields = append(fields, prof.single, prof.pair, prof.mutual, p.states)
			}
			if index {
				v := p.index[s.Method]
				fields = append(fields, v.bits, v.exceptions, v.order, v.slots)
			}
			out.Add(s, fields...)
		})
		out.Flush()
		runtime.GC()
	}
}
