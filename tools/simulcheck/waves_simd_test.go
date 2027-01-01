//go:build goexperiment.simd

package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"unsafe"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Exercise beta=1 explicitly. The old contents include finite values
// near the top of the exponent range, both infinities and a NaN.
func checkWaveAddition(t *testing.T, m, k, n int) {
	t.Helper()
	a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
	const peak = 1<<24 - 1
	for i := range a {
		a[i] = float32(1 - 2*(i/k%2))
	}
	for i := range c {
		sign := 1 - 2*(i/n%2)
		switch i % n % 8 {
		case 0, 1, 2:
			c[i] = float32(peak*sign) * scaledUnit
		case 3:
			c[i] = float32(-peak*sign) * scaledUnit
		case 4:
			c[i] = float32(math.Inf(1))
		case 5:
			c[i] = float32(math.Inf(-1))
		case 6:
			c[i] = float32(math.NaN())
		case 7:
			c[i] = float32(-k*sign) * scaledUnit
		}
	}
	for col := range n {
		switch col % 8 {
		case 0:
			b[(k-1)*n+col] = -scaledUnit
		case 1:
			b[col] = scaledUnit
		case 2:
			b[col] = -peak * scaledUnit
		case 3:
			b[(k-1)*n+col] = -scaledUnit
		default:
			for row := range k {
				b[row*n+col] = scaledUnit
			}
		}
	}
	single.SGEMMAdd(c, a, b, m, k, n, k)
	for i, z := range c {
		sign := 1 - 2*(i/n%2)
		ok := false
		switch i % n % 8 {
		case 0:
			ok = z == float32((peak-1)*sign)*scaledUnit
		case 1:
			ok = math.IsInf(float64(z), sign)
		case 2, 7:
			ok = z == 0
		case 3:
			ok = math.IsInf(float64(z), -sign)
		case 4:
			ok = math.IsInf(float64(z), 1)
		case 5:
			ok = math.IsInf(float64(z), -1)
		case 6:
			ok = math.IsNaN(float64(z))
		}
		if !ok {
			t.Fatalf("beta=1 (%d,%d,%d) at %d: %g", m, k, n, i, z)
		}
	}
}

func TestWavesWeight(t *testing.T) {
	r := drawParts(rectCase{"bound", 1, 337, 5, 11001})
	src := storePlain(r.a)
	for start := range r.a {
		sum := 0
		for i, x := range r.a[start:] {
			if x != 0 {
				sum++
			}
			if waveWeight(src, start, i+1) != sum {
				t.Fatal(start, i)
			}
		}
	}
}

func TestWavesProducts(t *testing.T) {
	if single.SGEMMAdd == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	checkWaveAddition(t, 7, 1, 8)
	checkWaveAddition(t, 17, 27, 67)
	var checked, bad, rerun int
	for ix, dims := range [][3]int{{3, 1, 5}, {12, 5, 5}, {7, 31, 15}, {11, 50, 35}, {43, 512, 40}, {26, 1024, 90}, {39, 2047, 10}, {63, 2560, 85}, {78, 3072, 100}} {
		m, k, n := dims[0], dims[1], dims[2]
		r := drawParts(rectCase{"waves-test", m, k, n, uint64(604 + ix)})
		for row := range m {
			if row == 0 || row == m-1 {
				for a := range k {
					r.a[row*k+a] = 1
				}
			}
		}
		for i := range r.b[0] {
			r.b[0][i] = 1
		}
		for i := range r.b[1] {
			r.b[1][i] = int8(1 - 2*(i/n%2))
		}
		// Force a cancellation across calls after a large prefix.
		for i := range r.b[2] {
			if i/n < k/2 {
				r.b[2][i] = -1
			} else {
				r.b[2][i] = 1
			}
		}
		r.reference()
		p := r.wavesPlan()
		mem := make([]float32, m*n+2)
		mem[0], mem[len(mem)-1] = 23, 42
		w := &rowWork{dst: mem[1 : len(mem)-1 : len(mem)-1]}
		for mode := wavesBalanced; mode <= wavesResident; mode++ {
			scratch := make([]float32, p.extra(mode))
			for j := range r.b {
				for i := range w.dst {
					w.dst[i] = float32(math.NaN())
				}
				s := p.runWaves(w.dst, scratch, j, mode)
				checkPartOutput(t, r, w, j, "waves")
				if mem[0] != 23 || mem[len(mem)-1] != 42 || s.support != k {
					t.Fatal("bounds or support")
				}
				if k >= 512 && j == 0 && s.groups < 2*(n/5) {
					t.Fatal("overlap repair", ix, s)
				}
				if mode != wavesResident {
					d, _ := p.capacity(mode)
					if s.calls != (k+d-1)/d {
						t.Fatal("invocations", mode, s)
					}
				}
				if mode <= wavesSmall && len(scratch) != 0 {
					t.Fatal("external scratch")
				}
				bad += s.groups
				checked++
			}
		}
		if n%2 == 0 {
			for j := range r.b {
				fb := wavePairs(w.dst, make([]float32, m*k), make([]float32, k*n), p.left, storeColumns(r.b[j], k, n), m, k, n)
				checkPartOutput(t, r, w, j, "waves pairs")
				if fb {
					rerun++
				}
				if j == 0 && k > 2047 && !fb {
					t.Fatal("missing forced retry")
				}
			}
		}
		if ix == 4 {
			allocs := testing.AllocsPerRun(10, func() { p.runWaves(w.dst, nil, 0, wavesBalanced) })
			t.Log("Go allocations for the complete operation", allocs)
		}
	}
	t.Log("products", checked, "rejected groups", bad, "pair retries", rerun)
}

func TestWavesStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_WAVES") != "1" {
		t.Skip("opt-in study")
	}
	if single.SGEMMAdd == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("waves-work,case,seed,m,k,n,right,method,q,g,macs,calls,peak_depth,peak_rows,cap,certified,peak_support,input_bytes,output_bytes,external_bytes,mask_bytes,fixed_bytes,groups,extra_macs,pair_retry")
	shapes := map[[4]int]bool{}
	audit := func(m, k, n, add int) {
		shape := [4]int{m, k, n, add}
		if shapes[shape] {
			return
		}
		shapes[shape] = true
		if add == 1 {
			checkWaveAddition(t, m, k, n)
		} else {
			checkScaledKernel(t, m, k, n)
		}
	}
	for _, tc := range wavesCases() {
		r := drawParts(tc)
		p := r.wavesPlan()
		w := &rowWork{dst: make([]float32, r.m*r.n)}
		fixed := unsafe.Sizeof(*p) + unsafe.Sizeof(*p.rule) + unsafe.Sizeof(*p.rescue) + unsafe.Sizeof(tritTable) + unsafe.Sizeof(powersWeight)
		if !p.board.optimal() {
			t.Fatal("uncertified target")
		}
		var retries [benchpair.Changes]bool
		a, b := make([]float32, p.m*p.k), make([]float32, p.k*p.n)
		for j, x := range r.b {
			retries[j] = wavePairs(w.dst, a, b, p.left, storeColumns(x, p.k, p.n), p.m, p.k, p.n)
			checkPartOutput(t, r, w, j, "cols5")
		}
		for i, name := range []string{"waves", "aligned", "small", "outside", "single", "resident"} {
			mode := wavesMode(i)
			ext := make([]float32, p.extra(mode))
			if mode == wavesResident {
				for rem := p.m; rem > 0; {
					step := p.residentRows(rem)
					audit(step, p.k, p.l, 0)
					rem -= step
				}
			} else {
				cap, balanced := p.capacity(mode)
				add := 0
				for left := p.k; left > 0; {
					d := waveChunk(left, cap, balanced)
					audit(p.m, d, p.l, add)
					add = 1
					left -= d
				}
			}
			for j := range r.b {
				for i := range w.dst {
					w.dst[i] = 9999
				}
				s := p.runWaves(w.dst, ext, j, mode)
				checkPartOutput(t, r, w, j, name)
				rows, depth := p.m, s.peak
				if mode == wavesResident {
					rows, depth = s.peak, p.k
				}
				fmt.Printf("waves-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d,%d,%d,%d,%t\n",
					tc.name, tc.seed, p.m, p.k, p.n, j, name, p.rule.v.q, p.rule.v.g, int64(p.m)*int64(p.k*p.l), s.calls, depth, rows, p.board.depth(), p.board.optimal(), s.support,
					len(p.left)+len(p.right[j]), len(w.dst)*4, len(ext)*4, len(p.rule.good)*4, fixed, s.groups, int64(s.groups)*int64(p.k), retries[j])
			}
		}
		runtime.GC()
	}
}
