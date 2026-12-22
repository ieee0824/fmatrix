// Command stridebench varies physical row stride at fixed m,k,n and data.
package main

import (
	"flag"
	"fmatrix/internal/single"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

type scalar interface{ float32 | int8 }
type layout struct {
	kind                           string
	rows, chunk, pad, step, offset int
}
type matrix struct {
	m, k, n           int
	a, x, b, ref, dst []float32
}

func generate(m, k, n int, seed uint64) matrix {
	if m < 1 || k < 1 || n < 1 || m > 8192 || k > 16384 || n > 16 {
		panic("bad shape")
	}
	rng := rand.New(rand.NewPCG(seed, 78))
	a, x, b := make([]float32, m*k), make([]float32, k*n), make([]float32, k*n)
	for i := range a {
		a[i] = float32(rng.IntN(15) - 7)
	}
	for i := range x {
		x[i] = float32(rng.IntN(15) - 7)
		b[i%k*n+i/k] = x[i]
	}
	r := make([]float32, m*n)
	for i := range m {
		for j := range n {
			var total int64
			for t := range k {
				total += int64(a[i*k+t]) * int64(x[j*k+t])
			}
			r[i*n+j] = float32(total)
		}
	}
	return matrix{m, k, n, a, x, b, r, make([]float32, len(r))}
}

// Reuse one backing store and the same base address for all strides
// within each type. Offset is a byte offset from a 16 KiB boundary.
func aligned[T scalar](length, offset int) []T {
	const boundary = 16384
	size := int(unsafe.Sizeof(*new(T)))
	if offset < 0 || offset >= boundary || offset%size != 0 {
		panic("invalid offset")
	}
	v := make([]T, length+2*boundary/size)
	delta := int(-uintptr(unsafe.Pointer(&v[0])) & (boundary - 1))
	start := (delta + offset) / size
	return v[start : start+length]
}

func setup[T scalar](p matrix, a []T, stride int) {
	// Poison the entire reusable buffer, including padding. Results are
	// compared to an independent dot product using unpadded inputs.
	var poison T = 99
	if unsafe.Sizeof(poison) == 4 {
		v := float32(math.NaN())
		poison = T(v)
	}
	for i := range a {
		a[i] = poison
	}
	for i := range p.m {
		row := a[i*stride : i*stride+p.k]
		for t, v := range p.a[i*p.k : (i+1)*p.k] {
			row[t] = T(v)
		}
	}
}

// For every set of 'rows' output rows read 'chunk' consecutive values
// of one row, then advance to the next row. Each dot product always
// accumulates in increasing t order. x is contiguous for every vector.
func strips[T scalar](p matrix, a []T, stride, rows, chunk int) {
	for col := range p.n {
		x := p.x[col*p.k : (col+1)*p.k]
		for i := 0; i < p.m; i += rows {
			var sums [64]float32
			nr := min(rows, p.m-i)
			for start := 0; start < p.k; start += chunk {
				end := min(start+chunk, p.k)
				v := x[start:end]
				for u := 0; u < nr; u++ {
					off := (i + u) * stride
					row := a[off+start : off+end]
					s := sums[u]
					for z, q := range row {
						s += float32(q) * v[z]
					}
					sums[u] = s
				}
			}
			for j := 0; j < nr; j++ {
				p.dst[(i+j)*p.n+col] = sums[j]
			}
		}
	}
}

func (p matrix) check(f single.Method) {
	f.Setup()
	for i := range p.dst {
		p.dst[i] = float32(math.NaN())
	}
	if f.Batch != nil {
		f.Batch(2)
	} else {
		f.Run()
	}
	for i, v := range p.dst {
		if v != p.ref[i] {
			panic(fmt.Sprintf("%s at %d got %g want %g", f.Name, i, v, p.ref[i]))
		}
	}
}

func build[T scalar](p matrix, kind string, offset int, pads []int, streams string, blas, batch bool) ([]single.Method, map[string]layout) {
	var methods []single.Method
	attrs := map[string]layout{}
	size := int(unsafe.Sizeof(*new(T)))
	maxPad := 0
	for _, pad := range pads {
		if pad < 0 || pad > 4096 || pad%size != 0 {
			panic("padding must be an integral number of elements")
		}
		maxPad = max(maxPad, pad)
	}
	a := aligned[T](p.m*(p.k+maxPad/size), offset)
	for _, pad := range pads {
		step := p.k + pad/size
		prep := func() { setup(p, a, step) }
		add := func(kernel string, rows, chunk int, f func()) {
			name := fmt.Sprintf("%s-p%d", kernel, pad)
			methods = append(methods, single.Method{Name: name, Run: f, Setup: prep})
			attrs[name] = layout{kind, rows, chunk, pad, step * size, offset}
		}
		for _, s := range strings.Split(streams, ",") {
			var rows, chunk int
			if s == "none" {
				continue
			}
			if _, err := fmt.Sscanf(s, "%dx%d", &rows, &chunk); err != nil || rows < 1 || rows > 64 || chunk < 1 || chunk > 16384 {
				panic("streams need rows x chunk, rows <= 64")
			}
			add(s, rows, chunk, func() { strips(p, a, step, rows, chunk) })
		}
		if x, ok := any(a).([]float32); ok && blas {
			if single.SGEMM == nil {
				panic("build with -tags accelerate to enable BLAS")
			}
			add("blas", 0, 0, func() { single.SGEMM(p.dst, x, p.b, p.m, p.k, p.n, step) })
			if batch {
				methods[len(methods)-1].Batch = single.BLASBatch(p.dst, x, p.b, p.m, p.k, p.n, step, false)
			}
			if p.n == 1 {
				add("gemv", 0, 0, func() { single.SGEMV(p.dst, x, p.x, p.m, p.k, step) })
				if batch {
					methods[len(methods)-1].Batch = single.BLASBatch(p.dst, x, p.x, p.m, p.k, 1, step, true)
				}
			}
		}
	}
	return methods, attrs
}

func list(s string) []int {
	var a []int
	for _, z := range strings.Split(s, ",") {
		v, err := strconv.Atoi(z)
		if err != nil {
			panic(err)
		}
		a = append(a, v)
	}
	return a
}

func main() {
	m := flag.Int("m", 384, "number of rows")
	ks := flag.String("k", "1280,4096", "dot product lengths")
	ns := flag.String("n", "1,3", "numbers of vectors")
	pads := flag.String("pads", "0,32,128", "extra bytes per row")
	offsets := flag.String("offsets", "0,68", "start bytes from a 16 KiB boundary")
	streams := flag.String("streams", "16x4,16x32", "rows x elements processed before changing row")
	types := flag.String("types", "i8,f32", "i8, f32 or both")
	batch := flag.Bool("cbatch", false, "repeat the same BLAS calls within C instead of across cgo")
	blas := flag.Bool("blas", false, "include Accelerate for FP32")
	pairs := flag.Int("pairs", 6, "number of permutation and reverse pairs")
	target := flag.Duration("target", 8*time.Millisecond, "batch target")
	seed := flag.Uint64("seed", 17, "input seed")
	order := flag.Uint64("order", 274, "order seed")
	flag.Parse()
	defer single.Start()()
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "type", "rows", "chunk", "padding_bytes", "stride_bytes", "offset_bytes", "macs", "cbatch")
	group := *order
	for _, k := range list(*ks) {
		for _, n := range list(*ns) {
			p := generate(*m, k, n, *seed)
			for _, kind := range strings.Split(*types, ",") {
				for _, off := range list(*offsets) {
					var methods []single.Method
					var attrs map[string]layout
					switch kind {
					case "i8":
						methods, attrs = build[int8](p, kind, off, list(*pads), *streams, false, false)
					case "f32":
						methods, attrs = build[float32](p, kind, off, list(*pads), *streams, *blas, *batch)
					default:
						panic("unknown type")
					}
					for _, f := range methods {
						p.check(f)
					}
					key := fmt.Sprintf("%s:%dx%dx%d@%d", kind, p.m, p.k, p.n, off)
					fmt.Fprintln(os.Stderr, key, len(methods), "methods")
					s := single.Schedule{Pairs: *pairs, Target: *target, Seed: group}
					s.Run(methods, func(v single.Sample) {
						l := attrs[v.Method]
						out.Add(v, key, *seed, group, l.kind, l.rows, l.chunk, l.pad, l.step, l.offset, int64(p.m)*int64(k)*int64(n), *batch && l.rows == 0)
					})
					out.Flush()
					group++
				}
			}
		}
	}
}
