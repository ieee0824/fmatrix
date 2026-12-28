//go:build darwin || linux

// Command ternbench compares equivalent left-only searches on one OS thread.
// Always verify the generated plans before measuring a series.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"fmatrix/internal/ternplan"
)

type method struct {
	label string
	mode  ternplan.Mode
	limit int
}

var methods = [...]method{
	{"shared", ternplan.Shared, 4096},
	{"separate", ternplan.Separate, 4096},
	{"unfiltered", ternplan.Unscreened, 4096},
	{"shared2", ternplan.Shared, 2048},
	{"small", ternplan.Small, 2048},
	{"pairs2", ternplan.Pairs, 2048},
	{"short2", ternplan.SmallPairs, 2048},
}

type input struct {
	name string
	m    int
	a    []int8
	ref  [len(methods)]ternplan.Candidate
	reps [len(methods)]int
}

func check(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func read(name string) [][]string {
	f, err := os.Open(name)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	data, err := csv.NewReader(f).ReadAll()
	if err != nil {
		panic(err)
	}
	return data[1:]
}
func integer(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return v
}
func hash(x []byte) string { return fmt.Sprintf("%x", sha256.Sum256(x)) }
func equal(a, b ternplan.Candidate) bool {
	return a.Method == b.Method && a.Dual == b.Dual && a.Slots == b.Slots && a.Terms == b.Terms &&
		a.Bytes == b.Bytes && a.Build == b.Build && a.Scan == b.Scan &&
		bytes.Equal(a.Program, b.Program) && bytes.Equal(a.Hints, b.Hints)
}

func inputs() []input {
	var data []input
	var w ternplan.Workspace
	for _, family := range []string{"book", "hold"} {
		base := "results/row-order/" + family + "/"
		plans, picks := read(base+"plans.csv"), read(base+"selected.csv")
		for j, r := range read(base + "cases.csv") {
			m := integer(r[2])
			f, err := os.ReadFile("build/row-groups-inputs/" + r[0] + ".pmm1")
			check(err == nil && hash(f) == r[13] && len(f) == integer(r[12]), r[0])
			p := input{name: r[0], m: m, a: make([]int8, 128*m)}
			for i := range p.a {
				p.a[i] = int8(f[64+i])
			}
			l, err := w.Search(p.a, m, ternplan.Shared)
			if err != nil {
				panic(err)
			}
			for i, q := range l {
				plan := plans[j*20+i+9]
				check(plan[0] == p.name && plan[1] == q.Method.String() && integer(plan[3]) == q.Terms &&
					integer(plan[7]) == q.Bytes && integer(plan[8]) == q.Right() &&
					hash(q.Program) == plan[14] && hash(q.Hints) == plan[15], "program drift "+p.name)
			}
			for i, x := range methods {
				n := l
				if x.mode == ternplan.Pairs || x.mode == ternplan.SmallPairs {
					clear(n[ternplan.LUT2:])
				}
				z, err := n.Best(x.limit, false)
				if err != nil {
					panic(err)
				}
				p.ref[i] = z
				if i < 5 {
					j0 := 12 * j
					if x.limit == 4096 {
						j0 += 6
					}
					r := picks[j0]
					check(r[0] == p.name && integer(r[1]) == x.limit && r[2] == "book" && r[3] == "named" &&
						r[4] == z.Method.String() && integer(r[7]) == z.Instructions(), "choice drift "+p.name)
				}
			}
			data = append(data, p)
		}
	}
	check(len(data) == 56, "cohort")
	return data
}

func cpu() int64 {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic(err)
	}
	return u.Utime.Nano() + u.Stime.Nano()
}

var state uint64 = 171

//go:noinline
func control() int64 {
	v := state
	start := time.Now()
	for range 1 << 20 {
		v += v >> 7
		v ^= v << 3
	}
	state = v
	return time.Since(start).Nanoseconds()
}

type sample struct {
	wall, used, before, after int64
	alloc                     uint64
}

func (p *input) run(w *ternplan.Workspace, id, n int) sample {
	var got [64]ternplan.Candidate
	var a, b runtime.MemStats
	method := methods[id]
	runtime.GC()
	runtime.ReadMemStats(&a)
	before := control()
	cycles := cpu()
	start := time.Now()
	for j := range n {
		opts, err := w.Search(p.a, p.m, method.mode)
		if err != nil {
			panic(err)
		}
		got[j], err = opts.Best(method.limit, false)
		if err != nil {
			panic(err)
		}
	}
	wall := time.Since(start).Nanoseconds()
	used := cpu() - cycles
	after := control()
	runtime.ReadMemStats(&b)
	check(a.NumGC == b.NumGC, "unexpected GC")
	for i := range n {
		check(equal(got[i], p.ref[id]), "selection drift "+p.name)
	}
	return sample{wall, used, before, after, b.TotalAlloc - a.TotalAlloc}
}

func main() {
	series := flag.Int("series", 0, "series number, 1 to 4")
	verify := flag.Bool("verify", false, "check decisions without collecting a series")
	flag.Parse()
	if !*verify && (*series < 1 || *series > 4) {
		flag.Usage()
		os.Exit(2)
	}
	runtime.GOMAXPROCS(1)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	data := inputs()
	var ws ternplan.Workspace
	// Grow reusable state before setting repetitions or timing any panel.
	for i := range data {
		if _, err := ws.Search(data[i].a, data[i].m, ternplan.Shared); err != nil {
			panic(err)
		}
	}
	debug.SetGCPercent(-1)
	for i := range data {
		p := &data[i]
		for j := range methods {
			s := p.run(&ws, j, 1)
			byTime := (8000000 + s.used - 1) / max(1, s.used)
			bySize := (24 << 20) / max(1, s.alloc)
			p.reps[j] = int(max(1, min(64, byTime, int64(bySize))))
		}
	}
	if *verify {
		fmt.Println("verified", len(data)*len(methods), "searches")
		return
	}
	out := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(out, "series,round,reverse,order,case,m,method,reps,wall_ns,cpu_ns,control_before_ns,control_after_ns,allocated_B,go,os,arch")
	for turn := range 4 {
		for j := range data {
			i := (11*j + 5*turn + 13*(*series-1)) % len(data)
			p := &data[i]
			for dir := range 2 {
				rev := dir ^ ((turn + i + *series) & 1)
				for k := range methods {
					step := k
					if rev != 0 {
						step = len(methods) - k - 1
					}
					id := (step + i + turn + 2*(*series-1)) % len(methods)
					n := p.reps[id]
					s := p.run(&ws, id, n)
					fmt.Fprintf(out, "%d,%d,%d,%d,%s,%d,%s,%d,%d,%d,%d,%d,%d,%s,%s,%s\n",
						*series, turn+1, rev, k+1, p.name, p.m, methods[id].label, n, s.wall, s.used, s.before, s.after, s.alloc,
						runtime.Version(), runtime.GOOS, runtime.GOARCH)
				}
			}
			if err := out.Flush(); err != nil {
				panic(err)
			}
		}
	}
}
