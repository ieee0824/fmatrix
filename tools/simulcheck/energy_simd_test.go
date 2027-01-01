//go:build goexperiment.simd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func TestEnergySplit(t *testing.T) {
	const limit = 1<<24 - 512
	g := rand.New(rand.NewPCG(578, 4))
	for b := 65; b <= 255; b += 2 {
		for _, n := range []int{1, 2, 63, 64, 65, 127, 256, 513, 1536, 2048} {
			lo, mid, hi := make([]float32, n), make([]float32, n), make([]float32, n)
			var want int64
			original := make([]int, n)
			for j := range hi {
				z := g.IntN(2*limit+1) - limit
				switch j % 6 {
				case 0:
					z = limit - j
				case 1:
					z = -limit + j
				case 2:
					z = (b / 2) * (b + 1)
				case 3:
					z = -(b / 2) * (b + 1)
				case 4:
					z = 8454401
				}
				original[j] = z
				hi[j] = float32(z)
			}
			value, _ := splitEnergy(lo, mid, hi, b)
			for j, z := range original {
				x := centeredOdd(z, b)
				p := (z - x) / b
				y := centeredOdd(p, b)
				if lo[j] != float32(x) || mid[j] != float32(y) || hi[j] != float32((p-y)/b) {
					t.Fatal(b, n, j, z, x, y, lo[j], mid[j], hi[j])
				}
				want += int64(x*x + y*y)
			}
			if value != want {
				t.Fatal(n, b, value, want)
			}
		}
	}
	// A non-centered but exact expansion must be fixed before validation.
	l, m, h := []float32{129}, []float32{0}, []float32{1}
	value := centerRow(l, m, h, 255)
	if value != 126*126+1 || l[0] != -126 || m[0] != 1 || h[0] != 1 {
		t.Fatal(value, l, m, h)
	}
}

func TestEnergyDotExtrema(t *testing.T) {
	for _, n := range []int{1, 13, 16, 17, 511, 512, 513, 1007, 2048, 16383, 524800} {
		a, b := make([]int32, n), make([]int32, n)
		for i := range a {
			a[i] = 4096
			b[i] = 3072
		}
		for _, sign := range []int32{1, -1} {
			for i := range b {
				b[i] = sign * 3072
			}
			if got := gramDot(a, b); got != int64(n)*4096*3072*int64(sign) {
				t.Fatal(n, got)
			}
		}
	}
}

func TestCheckRowSplit(t *testing.T) {
	// Check the exact congruence and the four-unit slack directly. The
	// auxiliary sum can combine rows using unrelated main radices.
	const limit = (1 << 24) - 512
	rng := rand.New(rand.NewPCG(578, 1024))
	for _, spec := range [][2]int{{3, 5}, {4, 4}, {6, 3}} {
		m, g := spec[0], spec[1]
		for _, n := range []int{1, 63, 64, 65, 511, 1027} {
			src, lo, mid, hi := make([]float32, n), make([]float32, n), make([]float32, n), make([]float32, n)
			observed, want := make([]float32, n), make([]float32, n)
			for start := 65; start <= 255; start += 2 {
				clear(observed)
				clear(want)
				scale := 1
				for i := range g {
					b := 65 + (start-65+2*i)%192
					for j := range src {
						z := rng.IntN(2*limit+1) - limit
						switch j % 5 {
						case 0:
							z = limit - j
						case 1:
							z = -limit + j
						case 2:
							z = oddSign(j%3-1) * (b * b / 2)
						}
						src[j] = float32(z)
					}
					splitCheckRow(lo, mid, hi, src, observed, b, scale, m*scale)
					for j, z := range src {
						x, y, h := int(lo[j]), int(mid[j]), int(hi[j])
						if oddAbs(x) > b/2+4 || oddAbs(y) > b/2+4 || x+b*(y+b*h) != int(z) {
							t.Fatal(spec, n, b, j, z, x, y, h)
						}
						want[j] += float32(scale * (x + m*y))
						if observed[j] != want[j] {
							t.Fatal(spec, n, b, j, observed[j], want[j])
						}
					}
					scale *= m * m
				}
				if !sameCheckRow(want, observed) {
					t.Fatal("false alarm")
				}
				at := rng.IntN(n)
				observed[at]++
				if sameCheckRow(want, observed) {
					t.Fatal("missed discrepancy", spec, n, at)
				}
			}
		}
	}
}

func energyCheck(t *testing.T, r *rowData, p *energyPlan, w *rowWork, j int, rep energyRepair) (energyStats, int) {
	t.Helper()
	got := p.run(r, w, j, rep, true)
	var required, initial int64
	failures := 0
	ref := r.want[j]
	for i, x := range ref {
		if w.dst[i] != float32(x) {
			t.Fatalf("product j=%d idx=%d got=%g want=%d", j, i, w.dst[i], x)
		}
	}
	size := p.h * r.n
	for i := range size {
		x, y := int(ref[i]), 0
		if i+size < len(ref) {
			y = int(ref[i+size])
		}
		b := p.base[i/r.n]
		l := centeredOdd(x, b)
		m := centeredOdd(y+(x-l)/b, b)
		if l != x || m != y {
			failures++
		}
		required += int64(x*x + y*y)
		initial += int64(l*l + m*m)
	}
	if required != got.expected || initial != got.initial || (required == initial) != (failures == 0) ||
		got.changed > failures || (!got.restart && got.changed != failures) || (got.missing != 0) != got.restart {
		t.Fatal("oracle", j, required, initial, failures, got)
	}
	return got, failures
}

func TestEnergyProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	// Complete setup GC before reading process-wide allocation counts.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	if len(energyCases()) != 18 {
		t.Fatal("count")
	}
	for _, c := range []rectCase{
		{"tiny", 1, 1, 1, 1}, {"odd", 7, 23, 131, 2}, {"edge", 3, 128, 1024, 3}, {"invisible", 3, 510, 17, 4},
		{"tail", 17, 512, 65, 5}, {"extreme", 5, 1024, 7, 6}, {"sample", 21, 768, 193, 7}, {"wide", 9, 288, 3072, 8},
		{"last", 2, 2047, 67, 9},
	} {
		r := drawRows(c)
		switch c.name {
		case "edge", "invisible":
			clear(r.a)
			for k := range c.k {
				r.a[k] = 1
				if c.name == "edge" && k < 126 {
					r.a[c.k+k] = 1
				}
			}
			for _, b := range r.b {
				clear(b)
				for k := range c.k {
					b[k*c.n+c.n-1] = 1
				}
			}
			r.reference()
		case "extreme":
			for i := range r.a {
				r.a[i] = 1 - 2*int8(i/r.k%2)
			}
			for _, b := range r.b {
				for i := range b {
					b[i] = 1 - 2*int8(i%r.n%2)
				}
			}
			r.reference()
		}
		w, p := r.tripleWork(), r.energyPlan()
		scratch, rep := p.setupScratch(), p.scratchRepair()
		p.prepareLeft(r, w, scratch)
		for j := range r.b {
			p.prepareRight(r, w, scratch, j)
			st, bad := energyCheck(t, r, p, w, j, rep)
			if c.name == "edge" && (st.expected-st.initial != 2 || st.restart || st.changed != 1 || st.probes != 1) {
				t.Fatal(c, st, bad)
			}
			if c.name == "invisible" && (!st.restart || st.changed != 0 || st.probes != 0 || bad != 1) {
				t.Fatal(c, st, bad)
			}
		}
		methods := makeEnergy(r)
		runtime.GC()
		for _, method := range methods {
			if n := testing.AllocsPerRun(1, method.Run); n != 0 {
				t.Fatal(c, method.Name, "allocations", n)
			}
		}
	}
}

func checkRowOracle(t *testing.T, r *rowData, w *rowWork, p *checkRows, j int) checkStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	st := p.run(r, w, j)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatalf("checkrow j=%d idx=%d got=%g want=%d", j, i, w.dst[i], x)
		}
	}
	if st.fallback != p.fallback {
		t.Fatal(st, p.fallback)
	}
	return st
}

func TestCheckRowSIMD(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{
		{"three", 15, 512, 65, 101}, {"four", 17, 768, 131, 102}, {"six", 16, 1024, 257, 103},
		{"partial", 7, 1399, 68, 104}, {"fallback", 17, 2047, 63, 105}, {"alternating", 25, 512, 127, 106},
	} {
		r := drawRows(c)
		h := (c.m + 2) / 3
		for i := range r.a {
			row, col := i/c.k, i%c.k
			width := (c.k + 1) / 2
			if c.name == "partial" {
				width = c.k / 3
			}
			if c.name == "fallback" || row >= 2*h || col < width {
				r.a[i] = 1 - 2*int8(row%2)
			} else {
				r.a[i] = 0
			}
		}
		for _, b := range r.b {
			for i := range b {
				col := i % c.n
				b[i] = 1 - 2*int8(col%2)
				if c.name == "alternating" && col%7 != 0 {
					b[i] = 0
				}
			}
		}
		r.reference()
		p, w := r.checkRows(), r.tripleWork()
		for j := range r.b {
			st := checkRowOracle(t, r, w, p, j)
			if (c.name == "fallback") != st.fallback {
				t.Fatal(c, st)
			}
			if !st.fallback && (st.changed == 0 || st.suspect == 0) {
				t.Fatal(c, st)
			}
		}
	}
}

func TestEnergyStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_ENERGY") != "1" || single.BLASSequence == nil {
		t.Skip("opt-in Accelerate input audit")
	}
	defer single.Start()()
	fmt.Println("energy-work,case,seed,m,k,n,right,min_base,max_base,macs,pair_macs,gram_macs,trace_terms,expected,initial,erroneous,probes,repaired,rounds,missing,restart,mod,packets,checkmacs,checkfallback,checksuspect,checkchanged,checkdots")
	for _, c := range energyCases() {
		r := drawRows(c)
		p, w, check := r.energyPlan(), r.tripleWork(), r.checkRows()
		scratch, rep := p.setupScratch(), p.scratchRepair()
		p.prepareLeft(r, w, scratch)
		low, high := 255, 0
		for _, b := range p.base {
			low, high = min(low, b), max(high, b)
		}
		for j := range r.b {
			p.prepareRight(r, w, scratch, j)
			st, bad := energyCheck(t, r, p, w, j, rep)
			cs := checkRowOracle(t, r, w, check, j)
			rows := check.height + check.packets
			if cs.fallback {
				rows = (r.m + 1) / 2
			}
			fmt.Printf("energy-work,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%t,%d,%d,%d\n",
				c.name, c.seed, c.m, c.k, c.n, j, low, high, int64(p.h)*int64(c.k*c.n), int64((c.m+1)/2)*int64(c.k*c.n),
				int64(c.k*c.k)*int64(2*p.h+c.n), len(p.gramA), st.expected, st.initial, bad, st.probes, st.changed, st.rounds, st.missing, st.restart,
				check.mod, check.packets, int64(rows)*int64(c.k*c.n), cs.fallback, cs.suspect, cs.changed, cs.dots)
		}
	}
}
