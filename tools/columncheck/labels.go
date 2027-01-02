package main

import (
	"fmt"
	"math/big"

	"fmatrix/internal/tritmeta"
)

// The left endpoints of successive ranges are known without any
// rounding of logarithms. Try the short plan at every alphabet size.
func showLabels() {
	fmt.Println("bytes,first,last,capacity,balanced_states,balanced_reads,short_count,short_last,short_max_reads")
	first := 2
	p := tritmeta.NewPlanner()
	for size := 14; size <= tritmeta.MaxBytes; size++ {
		cap := new(big.Int).Quo(power(big.NewInt(256), size), power(big.NewInt(243), size))
		last := min(int(cap.Int64()), tritmeta.MaxLabels)
		if first > last { // Some lengths add no new alphabet size.
			continue
		}
		normal := tritmeta.New(last)
		if normal.Bytes() != size {
			panic("rank capacity")
		}
		covered, probes, top := 0, 0, 0
		for i := first; i <= last; i++ {
			s := p.Short(i)
			if s == nil {
				continue
			}
			if s.Bytes() != size || i != first+covered {
				panic("short plan gap")
			}
			covered++
			probes = max(probes, s.Probes())
			top = i
		}
		fmt.Printf("%d,%d,%d,%s,%d,%d,%d,%d,%d\n", size, first, last, cap.String(), normal.States(), normal.Probes(), covered, top, probes)
		first = last + 1
	}
}

// Group consecutive heights as long as the best length with and
// without side information stays the same. The rounded column counts
// the heights where discarding the fourth-trit leaf would cost a byte.
func showMaxima() {
	fmt.Println("first_k,last_k,independent_bytes,column_bytes,saved_prefix_bytes,entries,rounded")
	type group struct{ first, last, full, part, rounded int }
	var g group
	emit := func() {
		if g.first != 0 {
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d\n", g.first, g.last, g.full, g.part, g.full-g.part, 5*g.part, g.rounded)
		}
	}
	for k := 512; k <= 3072; k++ {
		n := tritmeta.NewMaximum(k).Bytes()
		full := tritmeta.Prefix(k + 1)
		if g.full != full || g.part != n {
			emit()
			g = group{first: k, full: full, part: n}
		}
		g.last = k
		if tritmeta.Prefix(k+1-10*n/3) > n {
			g.rounded++
		}
	}
	emit()
}
