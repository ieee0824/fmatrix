package main

import (
	"fmatrix/internal/depthplan"
	"fmt"
)

// Compare matching dimensions with column-strips.csv. Unavailable
// schedules have zero calls. The right counts are complete rows of B.
func showTurns() {
	fmt.Println("rows,cols,k,words,whole,resident,once,once_bands,minimum,min_bands,reload,sweep,fixed,flex")
	stripGrid(func(m, w, k int, words int64) {
		s := depthplan.Shape{Rows: m, Cols: w, Inner: k, Words: words}
		space := words - int64(m)*int64(w)
		d := int(space / int64(m+w))
		if d < 1 {
			panic("no one-band control")
		}
		whole := 1 + (k-1)/d
		resident := 0
		for rem := m; rem > 0; {
			h := (space + int64(rem-k)*int64(w)) / int64(k+w)
			if h < 1 {
				resident = 0
				break
			}
			rem -= int(h)
			resident++
		}
		once := s.Once(whole)
		calls := 0
		for _, b := range once {
			calls += len(b.Depths)
		}
		n := depthplan.Calls(s.Shortest())
		best := s.FewestBands(n)
		if calls == 0 || calls < n || calls > whole || resident > 0 && calls > resident || depthplan.Retained(once) != int64((len(once)-1)*k) {
			panic("single expansion")
		}
		var a []depthplan.Turn
		var sweep int64
		for i, b := range best {
			z := depthplan.Turn{Rows: b.Rows}
			rem := k
			for j := b.Calls; j > 0; j-- {
				t := 1 + (rem-1)/j
				z.Depths = append(z.Depths, t)
				rem -= t
			}
			if i > 0 {
				prev := a[i-1].Depths
				sweep += int64(min(prev[len(prev)-1], z.Depths[0]))
			}
			a = append(a, z)
		}
		fixed := s.FixedCarry(a)
		flex := s.FlexibleCarry(best, 1)
		f, v := depthplan.Retained(fixed), depthplan.Retained(flex)
		cost := int64(k) * int64(len(a))
		if fixed == nil || flex == nil || f < sweep || v < f || cost-v < int64(k) {
			panic("turn savings")
		}
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			m, w, k, words, whole, resident, calls, len(once), n, len(a), cost, cost-sweep, cost-f, cost-v)
	})
}
