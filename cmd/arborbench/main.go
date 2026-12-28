//go:build darwin || linux

// Command arborbench measures a single-core search over A, with no B or
// answer in the timed region. Run each series in a new process.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"fmatrix/internal/arbor"
)

const maxMethods = 6

var labels = []string{"tree", "positive", "center", "hybrid", "all"}

type problem struct {
	name   string
	m      int
	a      []int8
	want   arbor.Bundle
	reps   [maxMethods]int
	sprout *sproutAnswer
}

func insist(ok bool, s string) {
	if !ok {
		panic(s)
	}
}

func records(path string) [][]string {
	f, e := os.Open(path)
	if e != nil {
		panic(e)
	}
	defer f.Close()
	rows, e := csv.NewReader(f).ReadAll()
	if e != nil {
		panic(e)
	}
	return rows[1:]
}

func inputs() []problem {
	dir := "results/row-order/arbor/"
	cases, recipes := records(dir+"cases.csv"), records(dir+"recipes.csv")
	insist(len(cases) == 42 && len(recipes) == len(cases), "roster")
	out := make([]problem, len(cases))
	for i, v := range cases {
		p := &out[i]
		p.name = v[0]
		m, e := strconv.Atoi(v[1])
		insist(e == nil && m >= 272 && m <= 16384 && v[2] == "128" && recipes[i][0] == p.name, "shape")
		p.m = m
		frame, e := os.ReadFile("build/row-groups-inputs/" + p.name + ".pmm1")
		insist(e == nil && len(frame) >= 64+128*m+512 && fmt.Sprintf("%x", sha256.Sum256(frame[64:64+128*m+512])) == v[7], "input "+p.name)
		p.a = make([]int8, 128*m)
		for j := range p.a {
			p.a[j] = int8(frame[64+j])
		}
		raw, e := hex.DecodeString(recipes[i][1])
		insist(e == nil && len(raw) == arbor.Size*arbor.Choices && fmt.Sprintf("%x", sha256.Sum256(raw)) == v[15], "recipes")
		for j := range p.want {
			copy(p.want[j][:], raw[j*arbor.Size:])
			insist(p.want[j].Valid(128, j), "invalid record")
		}
	}
	return out
}

func cpu() int64 {
	var u syscall.Rusage
	if e := syscall.Getrusage(syscall.RUSAGE_SELF, &u); e != nil {
		panic(e)
	}
	return u.Utime.Nano() + u.Stime.Nano()
}

var sink uint64 = 171

//go:noinline
func control() int64 {
	v := sink
	start := time.Now()
	for range 1 << 20 {
		v += v >> 7
		v ^= v << 3
	}
	sink = v
	return time.Since(start).Nanoseconds()
}

type sample struct {
	before, after, wall, used int64
	allocated                 uint64
}

func (p *problem) run(id, reps int) sample {
	if p.sprout != nil {
		return p.runSprout(id, reps)
	}
	var a, b runtime.MemStats
	var buf [64]arbor.Bundle
	runtime.GC()
	runtime.ReadMemStats(&a)
	before := control()
	var e error
	c := cpu()
	start := time.Now()
	if id == arbor.Choices {
		for j := range reps {
			buf[j], e = arbor.Design(p.a, p.m, 128)
			if e != nil {
				panic(e)
			}
		}
	} else {
		for j := range reps {
			buf[j][id], e = arbor.DesignOne(p.a, p.m, 128, id)
			if e != nil {
				panic(e)
			}
		}
	}
	elapsed := time.Since(start).Nanoseconds()
	used := cpu() - c
	after := control()
	runtime.ReadMemStats(&b)
	insist(b.NumGC == a.NumGC, "unexpected GC")
	for j := range reps {
		if id == arbor.Choices {
			insist(buf[j] == p.want, "joint recipe drift")
		} else {
			insist(buf[j][id] == p.want[id], "single recipe drift")
		}
	}
	return sample{before, after, elapsed, used, b.TotalAlloc - a.TotalAlloc}
}

func (p *problem) warm() {
	for id := range labels {
		q := p.run(id, 1)
		byTime := (8_000_000 + q.used - 1) / max(1, q.used)
		bySize := (24 << 20) / max(1, q.allocated)
		p.reps[id] = int(max(1, min(64, byTime, int64(bySize))))
	}
}

func main() {
	series := flag.Int("series", 0, "positive series number")
	verify := flag.Bool("verify", false, "only check the algorithms against the recipe digests")
	sprout := flag.Bool("sprout", false, "measure centered plans and extended pairs against the frozen outputs")
	flag.Parse()
	if *series < 1 && !*verify {
		flag.Usage()
		os.Exit(2)
	}
	runtime.GOMAXPROCS(1)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	data := inputs()
	if *sprout {
		bindSprout(data)
	}
	methods := len(labels)
	debug.SetGCPercent(-1)
	for i := range data {
		data[i].warm()
	}
	if *verify {
		fmt.Println("verified", len(data)*methods, "recipe searches")
		return
	}
	w := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(w, "series,round,reverse,order,case,m,method,reps,wall_ns,cpu_ns,control_before_ns,control_after_ns,allocated_B,go,os,arch")
	for turn := range 4 {
		for j := range len(data) {
			i := (11*j + 5*turn + 13*(*series-1)) % len(data)
			p := &data[i]
			for dir := range 2 {
				first := (turn + i + *series) & 1
				reverse := dir ^ first
				for k := range methods {
					step := k
					if reverse != 0 {
						step = methods - k - 1
					}
					id := (step + i + turn + 2*(*series-1)) % methods
					n := p.reps[id]
					x := p.run(id, n)
					fmt.Fprintf(w, "%d,%d,%d,%d,%s,%d,%s,%d,%d,%d,%d,%d,%d,%s,%s,%s\n",
						*series, turn+1, reverse, k+1, p.name, p.m, labels[id], n, x.wall, x.used, x.before, x.after, x.allocated,
						runtime.Version(), runtime.GOOS, runtime.GOARCH)
				}
			}
			if e := w.Flush(); e != nil {
				panic(e)
			}
		}
	}
}
