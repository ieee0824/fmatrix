//go:build !armprobe || recutprobe

package indexpanel

import "math/bits"

// A byte names a physical slot. gen[slot] is its current logical name,
// increasing at every substitution. The rows remain sorted by logical
// name. Only the final rows and the three-byte program survive packing.
//
// The high word counts co-occurrences on rows still above the target
// width. The low word counts ALL co-occurrences. When width is zero
// both agree. A rule always applies to all rows containing both inputs.
const recutActive = uint64(1) << 32

type recutScores struct {
	n     [256]uint64
	pick  byte
	dirty bool
}

type recutLearner struct {
	gen                 [256]uint16
	use                 [256]int
	at                  []int
	words               int
	occ                 []uint64
	table               []recutScores
	rows                []byte
	width, floor, limit int
	one                 bool
}

// Store each unordered pair on the lower physical index only. Order
// comparisons, including ties across rows, use logical names instead.
func (d *recutLearner) change(a, b byte, delta uint64) {
	if a > b {
		a, b = b, a
	}
	line := &d.table[a]
	line.n[b] += delta
	if b == line.pick || line.n[b] >= line.n[line.pick] {
		line.dirty = true
	}
}

func (d *recutLearner) better(x, y, a, b byte) bool {
	lo, hi := d.gen[x], d.gen[y]
	if lo > hi {
		lo, hi = hi, lo
	}
	l, h := d.gen[a], d.gen[b]
	if l > h {
		l, h = h, l
	}
	return lo < l || lo == l && hi < h
}

func (d *recutLearner) next() (a, b byte, score uint64) {
	for i := range d.table {
		line := &d.table[i]
		if line.dirty {
			line.pick = 0
			for j := i + 1; j < 256; j++ {
				n := line.n[j]
				if n > line.n[line.pick] || n != 0 && n == line.n[line.pick] && d.gen[j] < d.gen[line.pick] {
					line.pick = byte(j)
				}
			}
			line.dirty = false
		}
		v := line.n[line.pick]
		if v > score || v != 0 && v == score && d.better(byte(i), line.pick, a, b) {
			a, b, score = byte(i), line.pick, v
		}
	}
	if d.gen[a] > d.gen[b] {
		a, b = b, a
	}
	return
}

func (d *recutLearner) init() int {
	d.words = (len(d.at) + 63) / 64
	d.occ = make([]uint64, 256*d.words)
	d.table = make([]recutScores, 256)
	for j := range d.gen {
		d.gen[j] = uint16(j)
	}
	excess := 0
	for i, off := range d.at {
		n := int(d.rows[off] & 127)
		line := d.rows[off+1 : off+1+n]
		unit := uint64(1)
		if n > d.width {
			unit += recutActive
			excess += n - d.width
		}
		for j, x := range line {
			d.use[x]++
			d.occ[int(x)*d.words+i/64] |= 1 << (i & 63)
			for _, y := range line[:j] {
				d.change(x, y, unit)
			}
		}
	}
	return excess
}

// Allocate only a genuinely free slot or one whose last use is this very
// rule. A static program never reclaims an input and never pairs outputs.
func (d *recutLearner) place(a, b byte, hits int) (byte, bool) {
	for j, n := range d.use {
		if d.width != 0 && (j == 0 || j == 128) {
			continue
		}
		if n == 0 || !d.one && (byte(j) == a || byte(j) == b) && n == hits {
			return byte(j), true
		}
	}
	return 0, false
}

func (d *recutLearner) rewrite(off int, a, b, dst byte) {
	n := int(d.rows[off] & 127)
	line := d.rows[off+1 : off+1+n]
	was, now := uint64(1), uint64(1)
	if n > d.width {
		was += recutActive
	}
	if n-1 > d.width {
		now += recutActive
	}
	d.change(a, b, -was)
	keep := line[:0]
	for _, x := range line {
		if x == a || x == b {
			continue
		}
		// A static result has no score, not even with other results.
		if !d.one || d.gen[x] < 256 {
			d.change(a, x, -was)
			d.change(b, x, -was)
			if was != now {
				for _, y := range keep {
					if !d.one || d.gen[y] < 256 {
						d.change(x, y, now-was)
					}
				}
			}
			if !d.one {
				d.change(x, dst, now)
			}
		}
		keep = append(keep, x)
	}
	line[len(keep)] = dst
	d.rows[off]--
}

func (d *recutLearner) apply(a, b, dst byte, hits, step int) {
	left, right, out := int(a)*d.words, int(b)*d.words, int(dst)*d.words
	for w := range d.words {
		h := d.occ[left+w] & d.occ[right+w]
		d.occ[left+w] &^= h
		d.occ[right+w] &^= h
		d.occ[out+w] |= h
		for h != 0 {
			i := w*64 + bits.TrailingZeros64(h)
			d.rewrite(d.at[i], a, b, dst)
			h &= h - 1
		}
	}
	if !d.one {
		d.use[a] -= hits
		d.use[b] -= hits
	}
	d.use[dst] = hits
	d.gen[dst] = uint16(256 + step)
	// If dst used to be a victim, a tie in another bucket can change
	// even when all co-occurrence counts in that bucket were preserved.
	for i := 0; i < int(dst); i++ {
		if d.table[i].n[dst] != 0 {
			d.table[i].dirty = true
		}
	}
}

// A later pair can cover no more active rows than the current best:
// choose one current constituent from each of its two disjoint children.
// Their co-occurrence can only shrink, and rows never grow.
func (d *recutLearner) learn() ([]byte, bool) {
	if d.limit == 0 {
		return nil, true
	}
	excess := d.init()
	var program []byte
	for step := 0; step < d.limit && excess > 0; step++ {
		a, b, v := d.next()
		active, hits := int(v>>32), int(uint32(v))
		if active == 0 || hits < d.floor || d.width > 0 && int64(excess) > int64(d.limit-step)*int64(active) {
			break
		}
		dst, ok := d.place(a, b, hits)
		if !ok {
			break
		}
		d.apply(a, b, dst, hits, step)
		program = append(program, dst, a, b)
		excess -= active
	}
	return program, d.width == 0 || excess == 0
}
