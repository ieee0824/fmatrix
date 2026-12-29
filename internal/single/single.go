// Package single runs balanced, single-thread matrix timing experiments.
// It leaves raw observations intact. It cannot pin a physical core.
package single

import (
	fm "fmatrix"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
)

// Start must be called from the goroutine that will run all methods.
// Defer the returned release function on that goroutine.
func Start() func() {
	old := runtime.GOMAXPROCS(1)
	runtime.LockOSThread()
	initBLAS()
	return func() {
		checkBLAS()
		runtime.UnlockOSThread()
		runtime.GOMAXPROCS(old)
	}
}

type Method struct {
	Name string
	Run  func()
	// Batch, if provided, performs exactly the given number of calls.
	Batch func(int)
	// Setup may change the layout of a shared operand between batches.
	// It runs outside the timer and before the first reference probe.
	Setup func()
	// Limit batches that allocate. Use zero if no cap is needed.
	Cap int
}

type Schedule struct {
	Pairs  int
	Target time.Duration
	Seed   uint64
	Probe  time.Duration // zero uses a one millisecond reference probe
}

type Sample struct {
	Pair, Pass, Position int
	Method               string
	Reps                 int
	Start                time.Time
	Wall, CPU, Thread    time.Duration
	ProbeReps            int
	Before, After        time.Duration
}

func cpu() time.Duration {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
func measure(f Method, reps int) (time.Time, time.Duration, time.Duration) {
	before := cpu()
	start := time.Now()
	if f.Batch != nil {
		f.Batch(reps)
	} else {
		for range reps {
			f.Run()
		}
	}
	dur := time.Since(start)
	return start, dur, cpu() - before
}
func calibrate(f Method, target time.Duration) int {
	if f.Setup != nil {
		f.Setup()
	}
	cap := f.Cap
	if cap == 0 {
		cap = 1 << 24
	}
	f.Run()
	reps := 1
	for {
		_, d, _ := measure(f, reps)
		if reps >= cap {
			return cap
		}
		if d >= target/8 && d > 0 {
			return max(1, min(cap, int(float64(target)/float64(d)*float64(reps)+0.5)))
		}
		reps = min(reps*4, cap)
	}
}

func probe() func() {
	const d = 96
	a, b, c := make([]float32, d*d), make([]float32, d*d), make([]float32, d*d)
	rng := rand.New(rand.NewPCG(771, 293))
	for i := range a {
		a[i] = rng.Float32()
		b[i] = rng.Float32()
	}
	return func() { fm.Fixed(c, a, b, d, d, d) }
}

// RunMatched adds a second label for one method without recalibrating.
// Its function, batch, input, scratch, and repetition count are shared.
func (s Schedule) RunMatched(methods []Method, anchor string, emit func(Sample)) {
	if anchor == "" || anchor == "duplicate" {
		panic("invalid anchor")
	}
	for i, f := range methods {
		if f.Name == anchor {
			copyOf := f
			copyOf.Name = "duplicate"
			s.run(append(methods[:len(methods):len(methods)], copyOf), i, emit)
			return
		}
	}
	panic("missing anchor")
}

// ReferenceWindow measures only the same fixed dense product used for
// the bracketing probes. Return the raw durations in collection order.
func ReferenceWindow(target time.Duration) (reps int, samples [32]time.Duration) {
	if target <= 0 || runtime.GOMAXPROCS(0) != 1 {
		panic("reference window")
	}
	ref := Method{Name: "probe", Run: probe()}
	reps = calibrate(ref, target)
	for range 10 {
		measure(ref, reps)
	}
	for i := range samples {
		_, samples[i], _ = measure(ref, reps)
	}
	return
}

// Each pair consists of a seeded permutation and its exact reverse.
// The same independent dense probe brackets every timed batch.
// The GC is outside the measurement. Use a repetition cap when preparing
// data. Setup costs belong in a separately named method.
func (s Schedule) Run(methods []Method, emit func(Sample)) { s.run(methods, -1, emit) }

func (s Schedule) run(methods []Method, anchor int, emit func(Sample)) {
	if s.Pairs <= 0 || s.Target <= 0 || s.Probe < 0 || len(methods) == 0 || runtime.GOMAXPROCS(0) != 1 {
		panic("invalid single-thread schedule")
	}
	seen := make(map[string]bool)
	for _, f := range methods {
		if f.Name == "" || seen[f.Name] || f.Cap < 0 {
			panic("invalid or duplicate method name")
		}
		seen[f.Name] = true
	}
	checkBLAS()
	ref := Method{Name: "probe", Run: probe()}
	if s.Probe == 0 {
		s.Probe = time.Millisecond
	}
	count := calibrate(ref, s.Probe)
	for range 10 {
		measure(ref, count)
	}
	reps := make([]int, len(methods))
	for i, f := range methods {
		if anchor >= 0 && i == len(methods)-1 {
			reps[i] = reps[anchor]
		} else {
			reps[i] = calibrate(f, s.Target)
		}
	}
	// Preallocate the observation log so file writes, formatting and GC
	// cannot fall between any two methods in an ordered pass.
	data := make([]Sample, 0, 2*s.Pairs*len(methods))
	rng := rand.New(rand.NewPCG(s.Seed, 0x710c))
	gc := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(gc)
	runtime.GC()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	minHeap := mem.HeapAlloc
	for pair := range s.Pairs {
		order := rng.Perm(len(methods))
		for pass := range 2 {
			for j := range order {
				i := order[j]
				if pass != 0 {
					i = order[len(order)-1-j]
				}
				f := methods[i]
				runtime.ReadMemStats(&mem)
				if mem.HeapAlloc > minHeap+(64<<20) {
					runtime.GC()
					runtime.ReadMemStats(&mem)
					minHeap = mem.HeapAlloc
				}
				if f.Setup != nil {
					f.Setup()
				}
				_, pre, _ := measure(ref, count)
				startCPU := threadCPU()
				t, wall, used := measure(f, reps[i])
				thread := threadCPU() - startCPU
				_, post, _ := measure(ref, count)
				data = append(data, Sample{pair, pass, j, f.Name, reps[i], t, wall, used, thread, count, pre, post})
			}
		}
	}
	checkBLAS()
	for _, v := range data {
		emit(v)
	}
}
