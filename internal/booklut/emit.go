package booklut

import (
	"encoding/binary"
	"math/bits"
	"slices"
)

type operation struct {
	x, y uint16
	sub  bool
}

type block struct {
	begin, end int
	priority   int
}

type root struct {
	key   uint16
	id    uint16
	block byte
}

// The program is rebuilt solely from projected nonzero classes. A compact
// attempt can change node order when the ordinary allocation is too large.
type emitter struct {
	op          [maxOps]operation
	words       [4096]uint32
	count, slot [maxNodes]uint16
	root        [capacity]root
	blocks      [cols]block
	widths      [cols]byte
	// For w=8 the largest skewed tree uses sum(domain[1:9])+7+15 cells.
	ref                                 [5000]uint16
	keys                                [capacity]uint16
	cursor, ops, nroots, nblocks, terms int
	compact                             bool
}

func (e *emitter) reset(compact bool) {
	e.ops, e.nroots, e.nblocks, e.terms = 0, 0, 0, 0
	e.compact = compact
	clear(e.count[:])
}

func split(q, b int) (int, int) {
	x := (q + b/2) / b
	return x, q - x*b
}

func pairedOrder(q, b int) int {
	x, y := split(q, b)
	if y < 0 {
		return x*(2*b) - 2*y + 1
	}
	return x*(2*b) + 2*y
}

func (win *window) keys(size int, dst *[capacity]uint16) int {
	n := 0
	for j, word := range win.set[start[size]:start[size+1]] {
		for ; word != 0; word &= word - 1 {
			dst[n] = uint16(64*j + bits.TrailingZeros64(word) + 1)
			n++
		}
	}
	return n
}

// Each child key set is exactly the signed projection of the parent set:
// no child needed by a selected root can be missing.
func (w *Workspace) tree(order *[128]byte, i, size int) int {
	e := &w.gen
	base := e.cursor
	e.cursor += domain[size] + 1
	if size == 1 {
		e.ref[base+1] = uint16(order[i])
		return base
	}
	left := int(w.win[i].part[size].cut)
	a := w.tree(order, i, left)
	b := w.tree(order, i+left, size-left)
	radix := 2*domain[size-left] + 1
	n := w.win[i].keys(size, &e.keys)
	if e.compact {
		slices.SortFunc(e.keys[:n], func(x, y uint16) int {
			return pairedOrder(int(x), radix) - pairedOrder(int(y), radix)
		})
	}
	for _, key := range e.keys[:n] {
		x, y := split(int(key), radix)
		at := base + int(key)
		if x == 0 {
			e.ref[at] = e.ref[b+y]
			continue
		}
		if y == 0 {
			e.ref[at] = e.ref[a+x]
			continue
		}
		sub := y < 0
		if sub {
			y = -y
		}
		p, r := e.ref[a+x], e.ref[b+y]
		e.ref[at] = uint16(cols + e.ops)
		e.op[e.ops] = operation{p, r, sub}
		e.ops++
		e.count[p]++
		e.count[r]++
	}
	return base
}

func (w *Workspace) graph(order *[128]byte, roots int, compact bool) bool {
	e := &w.gen
	e.reset(compact)
	for i := 0; i < cols; {
		size := int(w.choice[i][roots])
		if size < 1 {
			return false
		}
		part := &w.win[i].part[size]
		begin := e.ops
		e.cursor = 0
		base := w.tree(order, i, size)
		if e.ops-begin != int(part.adds) {
			return false
		}
		n := w.win[i].keys(size, &e.keys)
		for _, key := range e.keys[:n] {
			node := e.ref[base+int(key)]
			e.root[e.nroots] = root{key, node, byte(e.nblocks)}
			e.count[node]++
			e.nroots++
		}
		e.terms += int(part.terms)
		e.widths[e.nblocks] = byte(size)
		e.blocks[e.nblocks] = block{begin, e.ops, 0}
		e.nblocks++
		roots -= n
		i += size
	}
	return roots == 0
}

type available struct {
	data   [8]uint64
	active uint64
}

func (s *available) put(v uint16) {
	word := v >> 6
	s.data[word] |= uint64(1) << (v & 63)
	s.active |= uint64(1) << word
}
func (s *available) pop() uint16 {
	j := bits.TrailingZeros64(s.active)
	k := bits.TrailingZeros64(s.data[j])
	s.data[j] &= s.data[j] - 1
	if s.data[j] == 0 {
		s.active &= ^(uint64(1) << j)
	}
	return uint16(64*j + k)
}

func command(a, b uint16, sub bool, z uint16) uint32 {
	u := uint32(a) | uint32(b)<<9 | uint32(z)<<23
	if sub {
		u |= 1 << 19
	}
	return u
}

// Each child belongs to one block. At the last use a slot becomes available
// before the result is written. The tie-break is the lowest free slot.
func (e *emitter) allocate(limit int) (int, int, bool) {
	high, n := cols, 0
	var free available
	copy(e.slot[:cols+e.ops], e.count[:cols+e.ops])
	for i := range e.nblocks {
		b := &e.blocks[i]
		net, peak := 0, 0
		for _, op := range e.op[b.begin:b.end] {
			net++
			e.slot[op.x]--
			if e.slot[op.x] == 0 {
				net--
			}
			e.slot[op.y]--
			if e.slot[op.y] == 0 {
				net--
			}
			peak = max(peak, net)
		}
		b.priority = peak
		if net > 0 {
			b.priority = 2*maxOps + net - peak
		}
	}
	slices.SortStableFunc(e.blocks[:e.nblocks], func(a, b block) int { return a.priority - b.priority })
	for i := range cols {
		if e.count[i] == 0 {
			free.put(uint16(i))
		}
		e.slot[i] = uint16(i)
	}
	for _, b := range e.blocks[:e.nblocks] {
		for i := b.begin; i < b.end; i++ {
			op := e.op[i]
			x, y := op.x, op.y
			a, v := e.slot[x], e.slot[y]
			if e.compact && high == limit && free.active == 0 && !op.sub &&
				e.count[x] == 2 && e.count[y] == 2 && i+1 < b.end && e.op[i+1] == (operation{x, y, true}) {
				if n+3 > len(e.words) {
					return 0, 0, false
				}
				e.words[n] = command(a, v, false, v)
				e.words[n+1] = command(a, a, false, a)
				e.words[n+2] = command(a, v, true, a)
				n += 3
				e.slot[cols+i], e.slot[cols+i+1] = v, a
				e.count[x], e.count[y] = 0, 0
				i++
				continue
			}
			e.count[x]--
			e.count[y]--
			if e.count[x] == 0 {
				free.put(a)
			}
			if e.count[y] == 0 {
				free.put(v)
			}
			if free.active == 0 {
				if high >= limit {
					return 0, 0, false
				}
				free.put(uint16(high))
				high++
			}
			dest := free.pop()
			if n >= len(e.words) {
				return 0, 0, false
			}
			e.words[n] = command(a, v, op.sub, dest)
			n++
			e.slot[cols+i] = dest
		}
	}
	return high, n, true
}

// The old Python single-column fallback emits natural column order. Its
// layout also chooses that order when every signed row is already ordered.
func ascending(a []int8, order *[128]byte) bool {
	for len(a) > 0 {
		last := -1
		for _, j := range order {
			if a[j] != 0 {
				if int(j) < last {
					return false
				}
				last = int(j)
			}
		}
		a = a[cols:]
	}
	return true
}

func (e *emitter) pack(a []int8, order [128]byte, peak, n int) Plan {
	h := e.nblocks
	if h == cols && ascending(a, &order) {
		for j := range order {
			order[j] = byte(j)
		}
		// The order is natural now; singleton slot j is its source column.
		for i := range e.nroots {
			e.root[i].block = byte(e.root[i].id)
		}
		slices.SortFunc(e.root[:e.nroots], func(a, b root) int { return int(a.block) - int(b.block) })
	}
	var first [cols]int
	total := 0
	for i, size := range e.widths[:h] {
		first[i] = total
		total += domain[size]
	}
	shift := uint(0)
	cells := 1 << bits.Len(uint(max(1, 2*e.nroots-1)))
	if total <= max(256, cells) {
		cells = total
	} else {
		shift = uint(32 - bits.TrailingZeros(uint(cells)))
	}
	head := (132 + h + 1) &^ 1
	hints := make([]byte, head+2*cells)
	hints[0], hints[1] = byte(h), byte(shift)
	binary.LittleEndian.PutUint16(hints[2:], uint16(cells))
	copy(hints[4:132], order[:])
	copy(hints[132:], e.widths[:h])
	entries := hints[head:]
	for _, r := range e.root[:e.nroots] {
		at := first[r.block] + int(r.key) - 1
		if shift != 0 {
			q := uint32(r.block)<<12 | uint32(r.key)
			at = int((q * 0x9e3779b1) >> shift)
			for binary.LittleEndian.Uint16(entries[2*at:]) != 0 {
				at = (at + 1) & (cells - 1)
			}
		}
		binary.LittleEndian.PutUint16(entries[2*at:], e.slot[r.id]+1)
	}
	program := make([]byte, 4*n)
	for j, v := range e.words[:n] {
		binary.LittleEndian.PutUint32(program[4*j:], v)
	}
	return Plan{Slots: peak, Terms: e.terms, Size: 4*n + 2*(e.terms+len(a)/cols), Commands: n,
		Widths: hints[132 : 132+h : 132+h], Program: program, Hints: hints}
}

// If a dictionary momentarily exceeds the table limit, first try paired
// in-place writes, then the next surviving root count, up to eight attempts.
func (w *Workspace) physical(a []int8, order [128]byte, limit int) (Plan, bool) {
	retries := 0
	for roots := limit; roots >= 0; roots-- {
		if w.choice[0][roots] == 0 {
			continue
		}
		for trial := 0; trial < 2; trial++ {
			w.stats.Attempts++
			if !w.graph(&order, roots, trial != 0) {
				return Plan{}, false
			}
			peak, n, ok := w.gen.allocate(limit)
			if ok {
				return w.gen.pack(a, order, peak, n), true
			}
		}
		retries++
		w.stats.Retries++
		if retries == 1 {
			// The initial certificate concerns only the best symbolic
			// partition. Restore every runner-up before trying another.
			w.partition(limit, nil)
		}
		if retries == 8 {
			break
		}
	}
	w.stats.Fallbacks++
	e := &w.gen
	e.reset(false)
	e.nblocks = cols
	for j, v := range order {
		e.widths[j] = 1
		e.slot[v] = uint16(v)
		f := w.win[j].part[1].terms
		if f != 0 {
			e.root[e.nroots] = root{1, uint16(v), v}
			e.nroots++
			e.terms += int(f)
		}
	}
	for j := range order {
		order[j] = byte(j)
	}
	return e.pack(a, order, cols, 0), true
}
