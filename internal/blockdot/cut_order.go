//go:build armprobe || chainbench

package blockdot

import "slices"

func cutPermute(ptr, ids []int) ([]int, []int, []int) {
	k := len(ptr) - 1
	order := make([]int, 0, k)
	for j := range k {
		if ptr[j] != ptr[j+1] {
			order = append(order, j)
		}
	}
	post := func(j int) []int { return ids[ptr[j]:ptr[j+1]] }
	slices.SortFunc(order, func(a, b int) int {
		if cmp := slices.Compare(post(a), post(b)); cmp != 0 {
			return cmp
		}
		return a - b
	})
	prefix := make([]int, len(order)+1)
	cols := make([]int, len(ids))
	for i, j := range order {
		prefix[i+1] = prefix[i] + copy(cols[prefix[i]:], post(j))
	}

	return prefix, cols, order
}

// TryOrderedCut4 puts identical column incidences next to each other.
// Reference numbers index the partial sums. All terminal coordinates
// in p.positions point directly into the original right operand.
func TryOrderedCut4(src []int8, m, k int, optimize bool) *Cut4 {
	return packOrderedCut4(src, m, k, optimize, false)
}

func packOrderedCut4(src []int8, m, k int, optimize, lattice bool) *Cut4 {
	if !cutShape(src, m, k) {
		return nil
	}
	ptr, ids, headers := cutColumns(src, m, k)
	prefix, cols, order := cutPermute(ptr, ids)
	post := func(j int) []int { return ids[ptr[j]:ptr[j+1]] }
	var ends []int
	var cost int64
	if lattice {
		ends, cost = cutLattice(prefix, cols, len(headers), 256)
	} else if optimize {
		ends, cost = cutSearch(prefix, cols, len(headers), 256)
	} else {
		// The incidence baseline lists each nonempty original
		// position once, splitting only to keep sums in int16.
		ends = make([]int, 0, len(order))
		for start := 0; start < len(order); {
			end := start + 1
			for end < min(start+256, len(order)) && slices.Equal(post(order[start]), post(order[end])) {
				end++
			}
			ends = append(ends, end)
			start = end
		}
	}
	p := &Cut4{m: m, k: k, headers: headers}
	if !p.encode(prefix, cols, ends) {
		return nil
	}
	if optimize && 2*cost+4*int64(len(headers)) != int64(p.Bytes())+4*int64(p.WorkLen4()) {
		panic("blockdot: wrong ordered partition")
	}
	for i, j := range p.positions {
		p.positions[i] = uint16(order[j])
	}
	return p
}
