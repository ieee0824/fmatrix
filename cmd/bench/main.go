// Command bench measures paired, interleaved matrix products.
package main

import (
	"flag"
	fm "fmatrix"
	"fmatrix/internal/fixture"
	"fmt"
	"gonum.org/v1/gonum/blas"
	"gonum.org/v1/gonum/blas/gonum"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"
)

type method struct {
	name string
	run  func()
	reps int
}
type problem struct {
	m, k, n int
	kind    string
	a, b, c []float32
}

func (p problem) dense() []method {
	var list []method
	wrap := func(s string, f func([]float32, []float32, []float32, int, int, int)) {
		list = append(list, method{s, func() { f(p.c, p.a, p.b, p.m, p.k, p.n) }, 1})
	}
	wrap("mul", fm.Mul)
	wrap("fixed", fm.Fixed)
	wrap("packed", fm.Packed)
	wrap("direct", fm.Direct)
	wrap("blocked", fm.Blocked)
	if (p.m|p.k|p.n)&1 == 0 {
		list = append(list, p.strassen())
	}
	wrap("gonum", func(c, a, b []float32, m, k, n int) {
		gonum.Implementation{}.Sgemm(blas.NoTrans, blas.NoTrans, m, n, k, 1, a, k, b, n, 0, c, n)
	})
	if accelerate != nil {
		wrap("accelerate", accelerate)
	}
	return list
}
func (p problem) validate(l []method) {
	m, k, n := p.m, p.k, p.n
	type ref struct {
		pos       int
		sum, norm float64
	}
	var rs []ref
	rng := rand.New(rand.NewPCG(72, 1))
	for t := 0; t < min(4096, m*n); t++ {
		pos := t
		if m*n > 4096 {
			pos = rng.IntN(m * n)
			if t == 0 {
				pos = m*n - 1
			}
		}
		s, d := 0., 0.
		for x := 0; x < k; x++ {
			v := float64(p.a[pos/n*k+x]) * float64(p.b[x*n+pos%n])
			s += v
			d += math.Abs(v)
		}
		rs = append(rs, ref{pos, s, d})
	}
	for _, f := range l {
		for i := range p.c {
			p.c[i] = float32(math.NaN())
		}
		f.run()
		worst := 0.
		for _, r := range rs {
			err := math.Abs(float64(p.c[r.pos])-r.sum) / max(1e-30, r.norm)
			if !(err < 2e-5) {
				panic(fmt.Sprintf("%s index %d got %g want %g", f.name, r.pos, p.c[r.pos], r.sum))
			}
			worst = max(worst, err)
		}
		fmt.Fprintf(os.Stderr, " %s=%.3g", f.name, worst)
	}
	fmt.Fprintln(os.Stderr)
}
func cpu() float64 {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return float64(u.Utime.Nano() + u.Stime.Nano())
}
func measure(f method) (float64, float64) {
	start := cpu()
	t := time.Now()
	for i := 0; i < f.reps; i++ {
		f.run()
	}
	ns := float64(time.Since(t))
	return ns / float64(f.reps), (cpu() - start) / ns
}
func calibrate(f *method, ms float64) {
	f.run()
	for {
		ns, _ := measure(*f)
		if ns*float64(f.reps) >= ms*1e5 {
			f.reps = max(1, int(ms*1e6/ns+0.5))
			return
		}
		f.reps *= 4
	}
}
func main() {
	rounds := flag.Int("rounds", 9, "paired rounds")
	duration := flag.Float64("ms", 4, "target batch ms")
	shapes := flag.String("shapes", "32,63,64,96,127,128,256,512,1024,4x256x256,12x512x128", "MxKxN or square size")
	filter := flag.String("only", "", "comma-separated method names")
	seed := flag.Uint64("seed", 17, "input and order seed")
	kind := flag.String("kind", "random", "input distribution")
	rhs := flag.Int("rhs", 0, "measure a batch sharing A with this many distinct diagonal right operands")
	flag.Parse()
	runtime.GOMAXPROCS(1)
	runtime.LockOSThread()
	initBLAS()
	debug.SetGCPercent(100)
	rng := rand.New(rand.NewPCG(*seed, 42))
	fmt.Println("time,kind,m,k,n,round,order,method,reps,ns,cpu,pre,post")
	const d = 96
	x, y, z := make([]float32, d*d), make([]float32, d*d), make([]float32, d*d)
	for i := range x {
		x[i] = rng.Float32()
		y[i] = rng.Float32()
	}
	probe := method{"probe", func() { fm.Fixed(z, x, y, d, d, d) }, 1}
	calibrate(&probe, 0.6)
	for range 30 {
		measure(probe)
	}
	for _, spec := range strings.Split(*shapes, ",") {
		var m, k, n int
		if _, e := fmt.Sscanf(spec, "%dx%dx%d", &m, &k, &n); e != nil {
			if _, err := fmt.Sscanf(spec, "%d", &m); err != nil {
				panic(err)
			}
			k = m
			n = m
		}
		if min(m, k, n) <= 0 {
			panic("invalid dimensions")
		}
		p := problem{m, k, n, *kind, make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)}
		for _, v := range [][]float32{p.a, p.b} {
			for i := range v {
				v[i] = rng.Float32()*2 - 1
			}
		}
		if *kind == "chess" || *kind == "mnist" || *kind == "mnist-cross" || *kind == "mnist-tail" {
			source := fixture.Chess
			if *kind == "mnist" {
				source = fixture.MNIST
			} else if *kind == "mnist-cross" {
				source = fixture.MNISTCross
			} else if *kind == "mnist-tail" {
				source = fixture.MNISTTail
			}
			var err error
			p.a, p.b, err = source(m, k, n)
			if err != nil {
				panic(err)
			}
		} else if *kind == "axes" {
			p.a, p.b = fixture.Axes(m, k, n, rand.New(rand.NewPCG(*seed, uint64(m*k+n))))
		} else if *kind == "normal" {
			p.a, p.b = fixture.Normal(m, k, n, rand.New(rand.NewPCG(*seed, uint64(m*k+n))))
		} else if *kind == "diagonal" {
			p.a, p.b = fixture.Diagonal(m, k, n, rand.New(rand.NewPCG(*seed, uint64(m*k+n))))
		}
		fmt.Fprintf(os.Stderr, "%s %s", *kind, spec)
		var list []method
		var series batch
		label := *kind
		if *rhs != 0 {
			series = makeBatch(p, *seed, *rhs, *span)
			list = series.methods(*span)
			label = fmt.Sprintf("%s-rhs%d", *kind, *rhs)
		} else {
			list = p.dense()
			if *kind == "chess" {
				list = p.chess(list)
			} else if *kind == "mnist" || *kind == "mnist-cross" || *kind == "mnist-tail" {
				list = p.images(list)
			} else if *kind == "axes" {
				list = p.axes(list)
			} else if *kind == "diagonal" {
				list = p.dictionaries(p.axes(list))
			} else if *kind != "random" && *kind != "normal" {
				list = p.compressed(list, rng)
			}
		}
		if *filter != "" {
			list = slices.DeleteFunc(list, func(f method) bool { return !slices.Contains(strings.Split(*filter, ","), f.name) })
		}
		if len(list) == 0 {
			panic("empty method set")
		}
		if *rhs != 0 {
			series.verify(list, *seed, *span)
		} else {
			p.validate(list)
		}
		runtime.GC()
		for i := range list {
			calibrate(&list[i], *duration)
		}
		for r := 0; r < *rounds; r++ {
			if r%2 == 0 {
				rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
			} else {
				slices.Reverse(list)
			}
			for i, f := range list {
				pre, _ := measure(probe)
				f.run()
				ns, cp := measure(f)
				post, _ := measure(probe)
				fmt.Printf("%s,%s,%d,%d,%d,%d,%d,%s,%d,%.3f,%.5f,%.3f,%.3f\n", time.Now().UTC().Format(time.RFC3339Nano), label, m, k, n, r, i, f.name, f.reps, ns, cp, pre, post)
			}
		}
	}
}
