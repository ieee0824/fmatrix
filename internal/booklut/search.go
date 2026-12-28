// Package booklut searches the original-order ternary interval dictionaries.
// It produces a small column description and a right-hand addition program.
// It never materializes the row stream used by the matrix multiplication.
package booklut

import (
	"encoding/binary"
	"errors"
	"math/bits"
)

const (
	cols     = 128
	width    = 8
	capacity = 512
	maxOps   = capacity * (width - 1)
	maxNodes = cols + maxOps
)

var (
	errInput = errors.New("booklut: invalid shape, column permutation or ternary input")
	errPlan  = errors.New("booklut: inconsistent dictionary")
	domain   = [9]int{0, 1, 4, 13, 40, 121, 364, 1093, 3280}
	// Number of 64-bit words preceding each width. Key q is bit q-1.
	start = [10]int{0, 0, 1, 2, 3, 4, 6, 12, 30, 82}
)

// Plan.Program is physical, little-endian. Slots counts logical entries.
// Size includes the program and the derived row data, but excludes the hints.
type Plan struct {
	Dual                         bool
	Slots, Terms, Size, Commands int
	Widths, Program, Hints       []byte
}

// AsDual changes physical selectors only. The widths and hints are shared.
func (p Plan) AsDual() (Plan, error) {
	if p.Dual || p.Slots < cols || p.Slots > 256 || len(p.Program)%4 != 0 ||
		len(p.Program)/4 != p.Commands || p.Size < len(p.Program)+2*p.Terms ||
		(p.Size-len(p.Program))%2 != 0 {
		return Plan{}, errPlan
	}
	raw := make([]byte, len(p.Program))
	for i := 0; i < len(raw); i += 4 {
		word := binary.LittleEndian.Uint32(p.Program[i:])
		x, y, sub, z := word&511, (word>>9)&511, (word>>19)&1, word>>23
		if word&0x740000 != 0 || int(max(x, y, z)) >= p.Slots {
			return Plan{}, errPlan
		}
		binary.LittleEndian.PutUint32(raw[i:], 2*x|(2*y+sub)<<9|2*z<<23)
	}
	p.Dual = true
	p.Size -= (p.Size - len(p.Program) - 2*p.Terms) / 2
	p.Program = raw
	return p, nil
}

// Stats records operations, not timings. Digits counts the input elements
// read to form all the windows, excluding optional column distance finding.
type Stats struct {
	Digits, WindowKeys, Projections, Intervals       int
	Dominated, Infeasible, Candidates, Frontier      int
	Attempts, Retries, Fallbacks                     int
	Scalar, Passes, Unconstrained, Exact, Restricted int
}

type interval struct {
	roots, terms, adds uint16
	cut                byte // left width of the cheapest tree
	dominated          bool
}

type window struct {
	set  [82]uint64
	part [9]interval
}

// Workspace may be reused for any number of serial searches. Returned plans
// do not alias the workspace.
type Workspace struct {
	win      [cols]window
	frontier [9]front
	choice   [cols][capacity + 1]byte
	gen      emitter
	stats    Stats
}

func distIndex(x, y int) int {
	if x > y {
		x, y = y, x
	}
	return y*(y-1)/2 + x
}

// Order consumes booksearch's triangular table of the minimum Hamming
// distance to a column and its negation. The first column is always 0.
func Order(dist *[8128]uint16) [128]byte {
	var order [128]byte
	var taken [128]bool
	taken[0] = true
	for i := 1; i < cols; i++ {
		best, pick := 65536, 0
		prev := int(order[i-1])
		for j := 1; j < cols; j++ {
			if !taken[j] {
				d := int(dist[distIndex(prev, j)])
				if d < best {
					best, pick = d, j
				}
			}
		}
		taken[pick] = true
		order[i] = byte(pick)
	}
	return order
}

func dimensions(a []int8, m, limit int) bool {
	return m >= 1 && m <= 4096 && len(a) == cols*m && (limit == 256 || limit == 512)
}

// A column is two bitsets (nonzero, negative). Membership disagreements
// never cancel. A global sign flip swaps the two types of common support.
func distances(a []int8, m int, dist *[8128]uint16) {
	n := (m + 63) / 64
	masks := make([]uint64, 2*n*cols)
	for i, x := range a {
		if x == 0 {
			continue
		}
		row := i / cols
		at := 2*n*(i%cols) + row/64
		mask := uint64(1) << (row & 63)
		masks[at] |= mask
		if x < 0 {
			masks[at+n] |= mask
		}
	}
	for y := 1; y < cols; y++ {
		v := masks[2*n*y : 2*n*(y+1)]
		for x := 0; x < y; x++ {
			u := masks[2*n*x : 2*n*(x+1)]
			diff, common, opp := 0, 0, 0
			for t := range n {
				both := u[t] & v[t]
				diff += bits.OnesCount64(u[t] ^ v[t])
				common += bits.OnesCount64(both)
				opp += bits.OnesCount64(both & (u[t+n] ^ v[t+n]))
			}
			dist[distIndex(x, y)] = uint16(diff + min(opp, common-opp))
		}
	}
}

// Search finds the 256-slot plan, and the 512-slot plan when limit is 512.
// When limit is 256, element 1 is the zero value.
func Search(a []int8, m, limit int) ([2]Plan, Stats, error) {
	return new(Workspace).Search(a, m, limit)
}

// SearchOrdered accepts an existing permutation. The caller can reuse the
// column distances already computed by the pair dictionary search.
func SearchOrdered(a []int8, m, limit int, order [128]byte) ([2]Plan, Stats, error) {
	return new(Workspace).SearchOrdered(a, m, limit, order)
}

func (w *Workspace) Search(a []int8, m, limit int) ([2]Plan, Stats, error) {
	if !dimensions(a, m, limit) {
		return [2]Plan{}, Stats{}, errInput
	}
	var dist [8128]uint16
	distances(a, m, &dist)
	return w.SearchOrdered(a, m, limit, Order(&dist))
}

func (w *Workspace) SearchOrdered(a []int8, m, limit int, order [128]byte) ([2]Plan, Stats, error) {
	var plans [2]Plan
	if !dimensions(a, m, limit) {
		return plans, Stats{}, errInput
	}
	var seen [cols]bool
	for _, j := range order {
		if int(j) >= cols || seen[j] {
			return plans, Stats{}, errInput
		}
		seen[j] = true
	}
	w.stats = Stats{}
	clear(w.win[:])
	if !w.collect(a, order) {
		return plans, Stats{}, errInput
	}
	w.analyze(limit)
	var initial [cols + 1]path
	w.shortest(weight{den: 1}, limit, &initial)
	for n := 0; n < limit/256; n++ {
		w.selectPath((n+1)*256, &initial)
		p, ok := w.physical(a, order, (n+1)*256)
		if !ok {
			return [2]Plan{}, w.stats, errPlan
		}
		plans[n] = p
	}
	return plans, w.stats, nil
}

// Sliding unsigned base-3 windows. Padding with digit 1 means coefficient
// zero. A zero gap h contributes one term to every width strictly above h.
func (w *Workspace) collect(a []int8, order [128]byte) bool {
	w.stats.Digits = len(a)
	for len(a) != 0 {
		row := a[:cols]
		code, gap := 3280, 8
		for i := cols - 1; i >= 0; i-- {
			x := int(row[order[i]])
			if uint(x+1) > 2 {
				return false
			}
			code = code/3 + (x+1)*2187
			if x != 0 {
				gap = 0
			} else {
				gap++
			}
			if gap >= width {
				continue
			}
			win := &w.win[i]
			win.part[gap+1].terms++
			q := code - 3280
			if q < 0 {
				q = -q
			}
			key := q - 1
			win.set[30+key/64] |= uint64(1) << (key & 63)
		}
		a = a[cols:]
	}
	return true
}

// First and last nonzero digit positions, counted from the right. q is
// strictly positive. The low digit vanishes iff q is divisible by three.
type ends struct{ high, low uint8 }

var extent = func() (v [3281]ends) {
	for q := 1; q < len(v); q++ {
		p := v[(q+1)/3]
		v[q] = ends{p.high + 1, 1}
		if q%3 == 0 {
			v[q].low = p.low + 1
		}
	}
	return
}()

func (w *Workspace) analyze(limit int) {
	for i := cols - 1; i >= 0; i-- {
		win := &w.win[i]
		for size := 2; size <= width; size++ {
			win.part[size].terms += win.part[size-1].terms
		}
		// Dropping the last trit of a positive representative is rounded
		// division by three. This produces exactly the shorter key set.
		var changes [9][9]int16
		for size := width; size >= 1; size-- {
			part := &win.part[size]
			delta := &changes[size]
			for j, word := range win.set[start[size]:start[size+1]] {
				for ; word != 0; word &= word - 1 {
					q := 64*j + bits.TrailingZeros64(word) + 1
					part.roots++
					if q > 1 {
						key := (q+1)/3 - 1
						win.set[start[size-1]+key/64] |= uint64(1) << (key & 63)
					}
					span := extent[q]
					delta[size+1-int(span.high)]++
					delta[size+1-int(span.low)]--
				}
			}
			if size == width {
				w.stats.WindowKeys += int(part.roots)
			}
			if size > 1 {
				w.stats.Projections += int(part.roots)
			}
		}
		for size := 1; size <= min(width, cols-i); size++ {
			part := &win.part[size]
			if int(part.roots) > limit {
				break
			}
			w.stats.Intervals++
			cross := 0
			for cut := 1; cut < size; cut++ {
				cross += int(changes[size][cut])
				left, right := &win.part[cut], &w.win[i+cut].part[size-cut]
				cost := int(left.adds) + int(right.adds) + cross
				if cut == 1 || cost < int(part.adds) {
					part.adds, part.cut = uint16(cost), uint8(cut)
				}
			}
			// If a split uses no more roots and already wins, a plan
			// containing this interval cannot survive the suffix frontier.
			// On a complete tie the earlier cut wins in the original DP.
			for cut := 1; cut < size; cut++ {
				left, right := &win.part[cut], &w.win[i+cut].part[size-cut]
				if left.roots+right.roots <= part.roots && left.price()+right.price() <= part.price() {
					part.dominated = true
					w.stats.Dominated++
					break
				}
			}
		}
	}
}
