// Command scalebench compares group-scaled matrix-vector products on
// public matrix slices. Each timing includes application of the scales.
package main

import (
	"flag"
	"fmatrix/internal/single"
	"fmatrix/lowbit"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
)

type storage struct {
	left, right                                 int64
	work, sums, states, bits, exceptions, slots int
	order                                       string
}

type deviation struct {
	abs, scaled float64
	mismatches  int
}

type result struct {
	storage
	deviation
}

type trial struct {
	*input
	names   []string
	methods []single.Method
	info    map[string]result
	dst     []float32
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func (p *trial) wants(name string) bool { return slices.Contains(p.names, name) }

// All packed methods use the same integer dot and the same two FP32
// roundings. SGEMV has pre-rounded input values and its own reduction.
func (p *trial) verify(name string, i int, d *deviation) {
	for j, v := range p.dst {
		h := i*p.m + j
		if math.Float32bits(v) != math.Float32bits(p.expected[h]) {
			d.mismatches++
			if name != "blas" {
				panic(fmt.Sprintf("%s differs at input %d row %d: %.9g != %.9g", name, i, j, v, p.expected[h]))
			}
		}
		dev := math.Abs(float64(v) - p.weighted[h])
		den := p.absTerms[h]
		ratio := 0.0
		if den > 0 {
			ratio = dev / den
		}
		nu := float64(2*p.k+4) / (1 << 24)
		if !(dev <= nu/(1-nu)*den) {
			panic(fmt.Sprintf("%s exceeded error bound (input %d row %d)", name, i, j))
		}
		d.abs = max(d.abs, dev)
		d.scaled = max(d.scaled, ratio)
	}
}

func (p *trial) add(name string, data storage, run func(int) error, batch func(int)) {
	var d deviation
	for q := range p.count {
		for i := range p.dst {
			p.dst[i] = float32(math.NaN())
		}
		if err := run(q); err != nil {
			panic(err)
		}
		p.verify(name, q, &d)
	}
	cycle := func() {
		for i := range p.count {
			if err := run(i); err != nil {
				panic(err)
			}
		}
	}
	if batch != nil {
		for i := range p.dst {
			p.dst[i] = float32(math.NaN())
		}
		batch(2)
		p.verify(name, p.count-1, &deviation{})
		cycle = func() { batch(1) }
	}
	p.methods = append(p.methods, single.Method{Name: name, Run: cycle, Batch: batch})
	p.info[name] = result{data, d}
}

func (p *trial) attach(name string, s *lowbit.ScaledLeft, width int, meta storage) {
	unit, n := s.Workspace()
	if unit > 0 {
		meta.work = min(p.m*p.k*width/8, max(1, (32<<10)/unit)*unit)
	}
	meta.sums = n
	meta.left, meta.right = s.Bytes(), int64(p.k)
	work, sums := make([]int8, meta.work), make([]int32, n)
	p.add(name, meta, func(i int) error {
		return s.MulVec(p.dst, p.vec(i), work, sums)
	}, nil)
}

func (p *trial) pair(name string, s *lowbit.ScaledLeft, meta storage) {
	if p.wants(name) {
		p.attach(name, s, 4, meta)
	}
	variant := "b" + name
	if name == "prefix" {
		variant = "balanced"
	}
	if p.wants(variant) {
		p.attach(variant, must(s.Balance()), 4, meta)
	}
}

func (p *trial) blas() {
	if single.BLASBatch == nil {
		panic("blas requires -tags accelerate on macOS")
	}
	b := make([]float32, len(p.x))
	for i, x := range p.x {
		b[i] = float32(x)
	}
	batch := single.BLASSequence(p.dst, p.expanded, b, p.m, p.k, 1, p.k, true, p.count)
	p.add("blas", storage{left: int64(4 * p.m * p.k), right: int64(4 * p.k)}, func(i int) error {
		single.BLASBatch(p.dst, p.expanded, b[i*p.k:(i+1)*p.k], p.m, p.k, 1, p.k, true)(1)
		return nil
	}, batch)
}

var controls func(*trial, *lowbit.Left, *lowbit.ScaledLeft)

func (data *input) setup(names []string) *trial {
	p := &trial{input: data, names: names, dst: make([]float32, data.m), info: make(map[string]result)}
	l := must(lowbit.PackLeft(p.a, p.m, p.k, 4))
	fixed := must(l.WithScales(p.g, p.scales))
	p.pair("prefix", fixed, storage{})
	if p.wants("quad") || p.wants("bquad") {
		p.pair("quad", must(fixed.Quad()), storage{})
	}
	for _, w := range []int{4, 8} {
		a := l
		if w == 8 {
			if !p.wants("bytes") && !p.wants("ans8") {
				continue
			}
			a = must(lowbit.PackLeft(p.a, p.m, p.k, 8))
			if p.wants("bytes") {
				p.attach("bytes", must(a.WithScales(p.g, p.scales)), w, storage{})
			}
		}
		name := fmt.Sprintf("ans%d", w)
		if p.wants(name) || w == 4 && p.wants("bans4") {
			e := must(a.Compress())
			s := must(e.WithScales(p.g, p.scales))
			meta := storage{states: e.States()}
			if w == 4 {
				p.pair(name, s, meta)
			} else {
				p.attach(name, s, w, meta)
			}
		}
	}
	for _, name := range []string{"idx", "idxrows", "idxword", "idxlocal", "idxshared"} {
		if !p.wants(name) && !p.wants("b"+name) {
			continue
		}
		var idx *lowbit.IndexedLeft
		if name == "idxlocal" {
			idx = must(l.BlockIndex(0))
		} else if name == "idxshared" {
			idx = must(l.SharedIndex(0))
		} else if name == "idxrows" {
			idx = must(l.IndexRows())
		} else {
			idx = must(l.Index(0))
		}
		if name != "idxword" && referenceIndex != nil {
			idx = referenceIndex(idx)
		}
		var order [8]byte
		for j, b := range idx.RowOrder() {
			order[j] = '0' + b
		}
		bits, n := idx.Encoding()
		p.pair(name, must(idx.WithScales(p.g, p.scales)), storage{bits: bits, exceptions: n, slots: idx.LocalTable(), order: string(order[:])})
	}
	if controls != nil {
		controls(p, l, fixed)
	}
	if p.wants("blas") {
		p.blas()
	}
	for _, name := range names {
		if _, ok := p.info[name]; !ok {
			panic("unknown or unavailable method " + name)
		}
	}
	if len(names) != len(p.info) {
		panic("duplicate request")
	}
	return p
}

var referenceIndex func(*lowbit.IndexedLeft) *lowbit.IndexedLeft

func main() {
	cases := flag.String("cases", "head:1280:32,q11:1280:512,down23:4480:4480", "source:columns:group list")
	methods := flag.String("methods", "balanced,prefix,bytes,bidx,bidxrows,bans4,ans8", "also quad/bquad, idx/idxrows/ans4, scaled/scvt/qscaled/split and bquad1/bquad2/balanced32/scaled32 with benchcontrol, blas with accelerate")
	count := flag.Int("rights", 2, "distinct vectors per cycle")
	seed := flag.Uint64("seed", 511, "input seed")
	order := flag.Uint64("order", 939, "order seed")
	pairs := flag.Int("pairs", 8, "forward/reverse pairs")
	probe := flag.Duration("probe", 8*time.Millisecond, "duration of each reference probe")
	target := flag.Duration("target", 16*time.Millisecond, "target time per batch")
	flag.Parse()
	defer single.Start()()
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "input_bytes", "scratch_bytes", "retained_bytes", "left_bytes", "right_bytes", "macs", "max_abs", "max_scaled", "rights", "cycles", "scale_bytes", "packed_work", "sum_work", "states", "index_bits", "exceptions", "row_order", "relative_w", "relative_y", "zero_fraction", "mismatches", "dot_available", "local_slots")
	for j, spec := range strings.Split(*cases, ",") {
		p := load(spec, *seed, *count).setup(strings.Split(*methods, ","))
		sch := single.Schedule{Pairs: *pairs, Seed: *order + uint64(j), Probe: *probe, Target: *target}
		fmt.Fprintln(os.Stderr, p.name, len(p.methods), "verified")
		sch.Run(p.methods, func(s single.Sample) {
			r := p.info[s.Method]
			cycles := s.Reps
			s.Reps *= p.count
			scales := 4 * len(p.scales)
			if s.Method == "blas" {
				scales = 0
			}
			out.Add(s, p.name, *seed, sch.Seed, r.left+r.right, r.work+4*r.sums, r.left+r.right*int64(p.count), r.left, r.right, p.m*p.k, r.abs, r.scaled, p.count, cycles, scales, r.work, 4*r.sums, r.states, r.bits, r.exceptions, r.order, p.relativeW, p.relativeY, p.zeros, r.mismatches, lowbit.HasDot(), r.slots)
		})
		out.Flush()
		runtime.GC()
	}
}
