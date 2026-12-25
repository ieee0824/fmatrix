package roworder

import "fmatrix/internal/scanbound"

// ARMStart and ARMChange count dynamically executed A32 instructions
// between the row labels of restoreOrdered4, including the store and loop
// test. They do not price prologue, epilogue, wrappers or table generation.
func ARMStart(n int) uint32 {
	if n == 0 {
		return 15
	}
	c := 6 + 9*n
	if n == 1 {
		c++
	}
	if n >= 32768 {
		c += 5
	}
	return uint32(c)
}

func ARMChange(minus, plus int) uint32 {
	c := 15 + 9*(minus+plus)
	if minus > 127 || plus > 255 || minus == 127 && plus >= 254 {
		c += 5
		if plus == 0 {
			c++
		}
	}
	return uint32(c)
}

// Priced compares one-way intervals to a hypothetical free interior
// start on this specific permutation. Plan implements the former.
type Priced struct {
	Plan          Plan
	End, Interior int64
}

func PriceARM(rows [][]uint16, perm []int) Priced {
	if perm == nil {
		perm = make([]int, len(rows))
		for i := range perm {
			perm[i] = i
		}
	}
	if len(perm) != len(rows) || len(rows) > 65536 {
		panic("roworder: invalid permutation length")
	}
	seen := make([]bool, len(rows))
	steps := make([]scanbound.Step, len(rows))
	costs := make([]scanbound.Directed, len(rows))
	for i, v := range perm {
		if seen[v] || len(rows[v]) > 65535 {
			panic("roworder: repeated or oversized row")
		}
		seen[v] = true
		steps[i].Degree = uint16(len(rows[v]))
		costs[i].Start = ARMStart(len(rows[v]))
		if i > 0 {
			a, b := Changes(rows[perm[i-1]], rows[v])
			steps[i].Drop, steps[i].Add = uint16(a), uint16(b)
			costs[i].Forward = ARMChange(a, b)
			costs[i].Backward = ARMChange(b, a)
		}
	}
	p := scanbound.SolveDirected(costs, scanbound.Endpoints)
	r := scanbound.SolveDirected(costs, 0)
	return Priced{visitsFor(steps, perm, p.Spans), p.Cost, r.Cost}
}

// TuneARM tries the original order and the order of a reference-efficient
// plan. In a tie keep contiguous destinations. No timing information is used.
func TuneARM(rows [][]uint16, p Plan) (natural, ordered, selected Priced) {
	natural = PriceARM(rows, nil)
	perm := make([]int, len(p.Visits))
	for i, v := range p.Visits {
		perm[i] = v.Row
	}
	ordered = PriceARM(rows, perm)
	selected = natural
	if ordered.End < natural.End {
		selected = ordered
	}
	return
}
