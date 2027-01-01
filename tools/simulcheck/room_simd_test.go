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

	"fmatrix/internal/single"
)

func TestRoomProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	var repairs, inside int
	for ix, kn := range [][2]int{{1, 5}, {4, 10}, {17, 45}, {107, 55}, {512, 45}, {513, 95}, {1024, 15}, {2048, 5}} {
		k, n := kn[0], kn[1]
		l := 2 * n / 5
		m := (k*(l+1)+n-l-1)/(n-l) + ix%3
		r := drawParts(rectCase{"canary", m, k, n, uint64(602 + ix)})
		for i := (m - 1) * k; i < m*k; i++ {
			r.a[i] = 1
		}
		for i := range r.b[0] {
			r.b[0][i] = 1
		}
		for i := range r.b[1] {
			r.b[1][i] = int8(1 - 2*(i/n%2))
		}
		r.reference()
		p := r.roomPlan()
		mem := make([]float32, m*n+2)
		mem[0], mem[len(mem)-1] = 31, 51
		w := &rowWork{dst: mem[1 : len(mem)-1 : len(mem)-1], left: make([]float32, m*k), right: make([]float32, k*l)}
		for _, mode := range []roomMode{roomVariable, roomUniform, roomStatic, roomOutside, roomSingle} {
			a, b := w.left, w.right
			if mode <= roomStatic {
				a, b = nil, nil
			}
			for j := range r.b {
				for i := range w.dst {
					w.dst[i] = float32(math.NaN())
				}
				s := p.runRoom(w.dst, a, b, j, mode)
				checkPartOutput(t, r, w, j, "room")
				if mem[0] != 31 || mem[len(mem)-1] != 51 {
					t.Fatal("bounds")
				}
				if k >= 512 && j == 0 && s.groups < n/5 {
					t.Fatal("last row repair", ix, s)
				}
				if mode <= roomStatic {
					inside++
				}
				repairs += s.groups
			}
		}
		if ix == 4 {
			allocs := testing.AllocsPerRun(10, func() { p.runRoom(w.dst, nil, nil, 0, roomVariable) })
			t.Log("Go allocations for the complete operation", allocs)
		}
	}
	t.Log("products without external matrices", inside, "repairs", repairs)
}

func TestRoomStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_ROOM") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("room-work,case,seed,m,k,n,right,method,q,g,macs,calls,peak,input_bytes,output_bytes,extra_input_bytes,mask_bytes,fixed_bytes,groups,repair_macs")
	shapes := map[[3]int]bool{}
	for _, tc := range roomCases() {
		r := drawRows(tc)
		w, p := r.work(r.m), r.roomPlan()
		fixedBytes := unsafe.Sizeof(*p) + unsafe.Sizeof(*p.rule) + unsafe.Sizeof(*p.rescue) + unsafe.Sizeof(tritTable)
		for idx, name := range []string{"room", "uniform", "static", "outside", "single"} {
			mode := roomMode(idx)
			a, b := w.left, w.right
			if mode <= roomStatic {
				a, b = nil, nil
			}
			nmax := p.m
			if mode == roomUniform {
				nmax = p.uniformRows
			}
			for r := p.m; r > 0; {
				height := p.next(r, mode == roomStatic, nmax)
				if mode == roomSingle {
					height = p.m
				}
				shape := [3]int{height, p.k, p.l}
				if !shapes[shape] {
					checkScaledKernel(t, height, p.k, p.l)
					shapes[shape] = true
				}
				r -= height
			}
			for j := range r.b {
				for i := range w.dst {
					w.dst[i] = 9999
				}
				s := p.runRoom(w.dst, a, b, j, mode)
				checkPartOutput(t, r, w, j, name)
				space := 0
				if mode >= roomOutside {
					space = 4 * p.k * (s.peak + p.l)
				}
				fmt.Printf("room-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, p.m, p.k, p.n, j, name, p.rule.v.q, p.rule.v.g,
					int64(p.m)*int64(p.k*p.l), s.calls, s.peak, len(p.left)+len(p.right[j]), 4*len(w.dst), space,
					4*len(p.rule.good), fixedBytes, s.groups, int64(s.groups)*int64(p.k))
			}
		}
		runtime.GC()
	}
}
