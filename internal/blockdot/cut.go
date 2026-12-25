//go:build armprobe || chainbench

package blockdot

import "math"

// Cut4 shares equal nonempty sets of positions inside common column
// intervals. Each (row, nonzero coefficient) has a list of references.
// Empty rows have one zero-length header and generate an output too.
type Cut4 struct {
	m, k                  int
	size, positions, refs []uint16
	headers               []uint32 // row end, 23-bit reference count, signed byte
}

const cutLast = uint32(1) << 31

func (p *Cut4) Bytes() int {
	return 4*len(p.headers) + 2*(len(p.size)+len(p.positions)+len(p.refs))
}

func (p *Cut4) WorkLen4() int { return 2 * len(p.size) }

// Group IDs are consecutive in each row, in order of first occurrence.
// Transpose only the occupied positions, not a dense matrix of groups.
func cutColumns(src []int8, m, k int) (ptr, ids []int, headers []uint32) {
	ptr = make([]int, k+1)
	var seen, which [256]int
	g := 0
	for i := 0; i < m; i++ {
		before := g
		for j, v := range src[i*k : (i+1)*k] {
			if v == 0 {
				continue
			}
			ptr[j+1]++
			if seen[uint8(v)] != i+1 {
				seen[uint8(v)] = i + 1
				g++
			}
		}
		if g == before {
			g++
		}
	}
	for j := 1; j <= k; j++ {
		ptr[j] += ptr[j-1]
	}
	ids = make([]int, ptr[k])
	headers = make([]uint32, g)
	g = 0
	// Write backwards into each column's range. The decremented ends
	// become starts, so no cursor array is necessary.
	clear(seen[:])
	for i := 0; i < m; i++ {
		before := g
		for j, v := range src[i*k : (i+1)*k] {
			if v == 0 {
				continue
			}
			b := uint8(v)
			if seen[b] != i+1 {
				seen[b] = i + 1
				which[b] = g
				headers[g] = uint32(b)
				g++
			}
			ptr[j+1]--
			ids[ptr[j+1]] = which[b]
		}
		if g == before {
			g++
		}
		headers[g-1] |= cutLast
	}
	copy(ptr, ptr[1:])
	ptr[k] = len(ids)
	return
}

type cutNode struct {
	parent, child int
	column, terms int
	slot          int // one-based global reference
}

// One node per distinct nonempty prefix. Every extension appends a
// strictly increasing column, so the last child of a node suffices
// to find all extensions by this column. No hash equality is used.
func cutPaths(pool []cutNode, path, active, ptr, ids []int, start, end int) []int {
	n := 0
	pool[0] = cutNode{}
	active = active[:0]
	for j := start; j < end; j++ {
		for _, g := range ids[ptr[j]:ptr[j+1]] {
			from := path[g]
			if from == 0 {
				active = append(active, g)
			}
			to := pool[from].child
			if to == 0 || pool[to].column != j {
				n++
				to = n
				pool[to] = cutNode{parent: from, column: j, terms: pool[from].terms + 1}
				pool[from].child = to
			}
			path[g] = to
		}
	}

	return active
}

func (p *Cut4) encode(ptr, ids, ends []int) bool {
	peak, start := 0, 0
	for _, end := range ends {
		peak = max(peak, ptr[end]-ptr[start])
		start = end
	}
	if peak >= math.MaxInt/40 {
		return false
	}
	pool := make([]cutNode, peak+1)
	path := make([]int, len(p.headers))
	active := make([]int, 0, min(peak, len(p.headers)))
	cursor := make([]int, len(p.headers))
	var d, terms, refs int
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			if 4*len(p.headers) > math.MaxInt-2*(d+terms+refs) {
				return false
			}
			p.size = make([]uint16, d)
			p.positions = make([]uint16, terms)
			p.refs = make([]uint16, refs)
			total := 0
			for g, h := range p.headers {
				cursor[g] = total
				total += int((h &^ cutLast) >> 8)
			}
			if total != refs {
				panic("blockdot: support counts")
			}
		}
		start, d, terms, refs = 0, 0, 0, 0
		for _, end := range ends {
			active = cutPaths(pool, path, active, ptr, ids, start, end)
			for _, g := range active {
				node := path[g]
				path[g] = 0
				item := &pool[node]
				if item.slot == 0 {
					d++
					if d > 65536 {
						return false
					}
					item.slot = d
					terms += item.terms
					if pass == 1 {
						p.size[d-1] = uint16(item.terms)
						for i, x := terms-1, node; x != 0; i, x = i-1, pool[x].parent {
							p.positions[i] = uint16(pool[x].column)
						}
					}
				}
				refs++
				if pass == 0 {
					p.headers[g] += 1 << 8
				} else {
					p.refs[cursor[g]] = uint16(item.slot - 1)
					cursor[g]++
				}
			}
			start = end
		}
	}
	return true
}

func cutShape(src []int8, m, k int) bool {
	return panelShape(m, k) && k <= 65536 && len(src)/k == m && len(src)%k == 0 && len(src) <= math.MaxInt/16
}

// TryCut4 uses fixed-width intervals or optimizes their total storage
// including the product workspace. A nil result requests the caller's
// fallback, in particular when a reference cannot fit in 16 bits.
func TryCut4(src []int8, m, k, limit int, optimize bool) *Cut4 {
	return packCut4(src, m, k, limit, optimize, false)
}

// TryLatticeCut4 uses the same packing and arithmetic as the two
// optimized 256-column plans, restricting the boundary candidates.
func TryLatticeCut4(src []int8, m, k int, ordered bool) *Cut4 {
	if ordered {
		return packOrderedCut4(src, m, k, true, true)
	}
	return packCut4(src, m, k, 256, true, true)
}

func packCut4(src []int8, m, k, limit int, optimize, lattice bool) *Cut4 {
	if !cutShape(src, m, k) || limit < 1 || limit > 256 {
		return nil
	}
	ptr, ids, headers := cutColumns(src, m, k)
	p := &Cut4{m: m, k: k, headers: headers}
	var ends []int
	var cost int64
	if lattice {
		ends, cost = cutLattice(ptr, ids, len(headers), limit)
	} else if optimize {
		ends, cost = cutSearch(ptr, ids, len(headers), limit)
	} else {
		ends = make([]int, 1+(k-1)/limit)
		for i := range ends {
			ends[i] = min(k, (i+1)*limit)
		}
	}
	if !p.encode(ptr, ids, ends) {
		return nil
	}
	if optimize && 2*cost+4*int64(len(headers)) != int64(p.Bytes())+4*int64(p.WorkLen4()) {
		panic("blockdot: wrong support partition")
	}
	return p
}

func (p *Cut4) valid(dst []int32, b []int8, w []uint32) bool {
	return p != nil && p.m > 0 && p.k > 0 && len(dst) == 4*p.m && len(b) == 4*p.k && len(w) >= p.WorkLen4()
}

func (p *Cut4) makeSums(b []int8, w []uint32) {
	at := 0
	for i, n := range p.size {
		var acc [4]int32
		for _, j := range p.positions[at : at+int(n)] {
			flexAdd(&acc, 1, b[4*int(j):])
		}
		at += int(n)
		for c := range 2 {
			w[2*i+c] = uint32(uint16(acc[c])) | uint32(acc[c+2])<<16
		}
	}

}

// MulGo4 stores four signed 16-bit sums per set. At most 256
// contributors per set, including up to 256 copies of -128.
func (p *Cut4) MulGo4(dst []int32, b []int8, w []uint32) error {
	if !p.valid(dst, b, w) {
		return ErrShape
	}
	p.makeSums(b, w)
	at := 0
	var y [4]int32
	at, out := 0, 0
	for _, h := range p.headers {
		n := int((h &^ cutLast) >> 8)
		var acc [4]int32
		for _, ref := range p.refs[at : at+n] {
			for j := range 2 {
				t := w[2*int(ref)+j]
				acc[j] += int32(int16(t))
				acc[j+2] += int32(int16(t >> 16))
			}
		}
		at += n
		for j := range 4 {
			y[j] += acc[j] * int32(int8(h))
		}
		if h&cutLast != 0 {
			copy(dst[out:out+4], y[:])
			out += 4
			y = [4]int32{}
		}
	}
	return nil
}
