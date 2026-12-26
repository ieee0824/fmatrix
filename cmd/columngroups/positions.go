//go:build !armprobe

package main

import (
	"log"
	"runtime"
	"slices"

	"fmatrix/internal/indexpanel"
)

type positionReport struct {
	indexpanel.Preparation
	LeftB, WorkB int
	HeapB        []uint64 `json:",omitempty"`
}

func inspect(a, b []int8, want []int32, m, k int, heap, spread bool) []positionReport {
	pack := indexpanel.PackPositions
	if spread {
		pack = indexpanel.PackSpread
	}
	d := 0
	for _, v := range a[:k] {
		d += int(v)
	}
	if d < 0 || d > k {
		log.Fatal("degree")
	}
	dst := make([]int32, m*4)
	var out []positionReport
	for dir := range 2 {
		cols := make([]byte, 0, m*d)
		for i := range m {
			row := i
			if dir == 1 {
				row = m - 1 - i
			}
			for j, x := range a[row*k : (row+1)*k] {
				if x == 1 {
					cols = append(cols, byte(j))
				} else if x != 0 {
					log.Fatal("binary")
				}
			}
			if len(cols) != (i+1)*d {
				log.Fatal("not regular")
			}
		}
		p, stats, err := pack(cols, m, k, d)
		if err != nil {
			log.Fatal(err)
		}
		report := positionReport{Preparation: stats, LeftB: p.Bytes(), WorkB: 4 * p.WorkLen4()}
		if heap && dir == 0 {
			// TotalAlloc counts all Go heap bytes allocated during a call,
			// not stack, peak RSS or the steady-state representation.
			var before, after runtime.MemStats
			for range 5 {
				runtime.GC()
				runtime.ReadMemStats(&before)
				q, _, err := pack(cols, m, k, d)
				runtime.ReadMemStats(&after)
				if err != nil || q.Bytes() != report.LeftB {
					log.Fatal("changed allocation run")
				}
				report.HeapB = append(report.HeapB, after.TotalAlloc-before.TotalAlloc)
			}
		}
		clear(cols)
		for i := range m {
			target := i
			if dir == 1 {
				target = m - 1 - i
			}
			for j := range 4 {
				dst[4*i+j] = ^want[4*target+j]
			}
		}
		if err := p.Mul4(dst, b, make([]uint32, p.WorkLen4())); err != nil {
			log.Fatal(err)
		}
		for i := range m {
			target := i
			if dir == 1 {
				target = m - 1 - i
			}
			if !slices.Equal(dst[4*i:4*i+4], want[4*target:4*target+4]) {
				log.Fatalf("mismatch direction %d row %d", dir, i)
			}
		}
		out = append(out, report)
	}
	return out
}
