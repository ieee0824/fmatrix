//go:build !armprobe || compactcutprobe

package indexpanel

import "math/bits"

// Every live unordered pair belongs to its newer logical operand. We
// retain just that bucket's best pair, with a possibly stale upper bound.
// A physical slot can be recycled. oldName protects against accepting an
// equal score for a different operand after a slot has been recycled.
type recutBound struct {
	score   uint64
	oldName uint16
	slot    byte
}

type recutCompact struct {
	recutLearner
	maximum [256]recutBound
	state   []byte   // high bit: root, low seven bits: current length
	long    []uint64 // rows still above the target width
}

// Transpose the initial lists as we scan. Keep neither the 256x256
// pair table nor an array of worst-case-width rows.
func (c *recutCompact) read(a []int8, m, k int, t *cutTree) (int, bool) {
	c.words = (m + 63) / 64
	c.occ = make([]uint64, 257*c.words)
	c.long = c.occ[256*c.words:]
	c.state = make([]byte, m)
	for i := range c.gen {
		c.gen[i] = uint16(i)
	}
	limit := 63 * m
	if t != nil {
		limit = 15 * m
	}
	total, excess := 0, 0
	var y [128]byte
	for i := range m {
		row := a[i*k : (i+1)*k]
		base, mask := i/64, uint64(1)<<(i&63)
		n := 0
		if t == nil {
			for j, v := range row {
				if v == 0 {
					continue
				}
				id := j + 1
				if id == 128 {
					id = 129
				}
				c.use[id]++
				c.occ[id*c.words+base] |= mask
				n++
			}
		} else {
			for j, col := range t.col[:k] {
				y[j] = byte(row[col&127]) ^ (col >> 7)
				if j != 0 && y[j] != y[t.parent[j]] {
					id := j | int(y[t.parent[j]])<<7
					c.use[id]++
					c.occ[id*c.words+base] |= mask
					n++
				}
			}
			c.state[i] = y[0] << 7
		}
		total += n
		if n > 127 || total > limit {
			return 0, false
		}
		c.state[i] |= byte(n)
		if n > c.width {
			c.long[base] |= mask
			excess += n - c.width
		}
	}
	return excess, true
}

// All co-occurrences count for tie breaking, including short rows.
// A variable-length plan has no distinction between the two counts.
func (c *recutCompact) count(a, b int) uint64 {
	l := c.occ[a*c.words : (a+1)*c.words]
	r := c.occ[b*c.words : (b+1)*c.words]
	sum, high := 0, 0
	if c.width == 0 {
		for w, u := range l {
			sum += bits.OnesCount64(u & r[w])
		}
		high = sum
	} else {
		for w, u := range l {
			x := u & r[w]
			sum += bits.OnesCount64(x)
			high += bits.OnesCount64(x & c.long[w])
		}
	}
	return uint64(high)<<32 | uint64(sum)
}

// The newer name is fixed in a bucket. For equal scores choose the
// earliest partner. Only the newly created bucket can ever gain a pair.
func (c *recutCompact) refill(j int) {
	var best recutBound
	for i, n := range c.use {
		if n == 0 || c.gen[i] >= c.gen[j] {
			continue
		}
		if score := c.count(i, j); score > best.score || score == best.score && score != 0 && c.gen[i] < best.oldName {
			best = recutBound{score, c.gen[i], byte(i)}
		}
	}
	c.maximum[j] = best
}

// Refresh only after reaching the top. Surviving occurrences are
// subsets of their previous masks. Active rows can leave but never
// enter. An unchanged leader therefore certifies the whole bucket.
func (c *recutCompact) first() (byte, byte, uint64) {
	for {
		var best recutBound
		var j int
		for i := range c.maximum {
			v := c.maximum[i]
			if c.use[i] == 0 || v.score == 0 {
				continue
			}
			if v.score > best.score || v.score == best.score &&
				(v.oldName < best.oldName || v.oldName == best.oldName && c.gen[i] < c.gen[j]) {
				best, j = v, i
			}
		}
		if best.score == 0 {
			return 0, 0, 0
		}
		i := best.slot
		if c.use[i] > 0 && c.gen[i] == best.oldName && c.count(int(i), j) == best.score {
			return i, byte(j), best.score
		}
		c.refill(j)
	}
}

func (c *recutCompact) merge(a, b, dst byte, hits, step int) {
	left, right, out := int(a)*c.words, int(b)*c.words, int(dst)*c.words
	for w := range c.words {
		common := c.occ[left+w] & c.occ[right+w]
		c.occ[left+w] &^= common
		c.occ[right+w] &^= common
		// A victim with last use here has no other occurrences.
		c.occ[out+w] = common
		for x := common; x != 0; x &= x - 1 {
			i := 64*w + bits.TrailingZeros64(x)
			c.state[i]--
			if int(c.state[i]&127) == c.width {
				c.long[w] &^= x & -x
			}
		}
	}
	c.use[a] -= hits
	c.use[b] -= hits
	c.use[dst] = hits
	c.gen[dst] = uint16(256 + step)
	c.refill(int(dst))
}

func (c *recutCompact) learnCompact(excess int) ([]byte, bool) {
	if excess == 0 {
		return nil, true
	}
	for j, n := range c.use {
		if n != 0 {
			c.refill(j)
		}
	}
	var program []byte
	for step := 0; step < c.limit && excess > 0; step++ {
		a, b, score := c.first()
		active, hits := int(score>>32), int(uint32(score))
		if active == 0 || hits < c.floor || c.width > 0 && int64(excess) > int64(c.limit-step)*int64(active) {
			break
		}
		dst, ok := c.place(a, b, hits)
		if !ok {
			break
		}
		c.merge(a, b, dst, hits, step)
		program = append(program, dst, a, b)
		excess -= active
	}
	return program, c.width == 0 || excess == 0
}

// Emit straight into the final image. Variable rows preserve logical
// order. Fixed rows use physical order, reserving 0 and 128 for padding.
func (c *recutCompact) image(start int) []byte {
	size := start
	m := len(c.state)
	var cursor []int
	if c.width == 0 {
		cursor = make([]int, m)
		for i, v := range c.state {
			cursor[i] = size + 1
			size += 1 + int(v&127)
		}
	} else {
		size += m * c.width
	}
	data := make([]byte, size)
	if c.width == 0 {
		for i, j := range cursor {
			data[j-1] = c.state[i]
		}
	}
	var ordered [768]uint16
	for slot, n := range c.use {
		if n > 0 {
			ordered[c.gen[slot]] = uint16(slot) + 1
		}
	}
	for _, code := range ordered {
		if code == 0 {
			continue
		}
		slot := int(code) - 1
		for w, z := range c.occ[slot*c.words : (slot+1)*c.words] {
			for x := z; x != 0; x &= x - 1 {
				i := 64*w + bits.TrailingZeros64(x)
				if c.width == 0 {
					data[cursor[i]] = byte(slot)
					cursor[i]++
				} else {
					c.state[i]--
					data[start+c.width*i+int(c.state[i]&127)] = byte(slot)
				}
			}
		}
	}
	if c.width != 0 {
		for i, v := range c.state {
			base := start + i*c.width
			row := data[base : base+c.width]
			for j := 1; j < c.width; j++ {
				for l := j; l > 0 && row[l] > row[l-1]; l-- {
					row[l], row[l-1] = row[l-1], row[l]
				}
			}
			if v&128 != 0 {
				if row[0] == 0 {
					row[c.width-1] = 128
				} else {
					row[0], row[c.width-1] = row[c.width-1], row[0]
				}
			}
		}
	}
	return data
}

// PackRecutCompact has the same wire format, choices and execution as
// PackRecut. It changes only the offline construction of recursive plans.
// Nonrecursive and paged formats use the original builder.
func PackRecutCompact(a []int8, m, k int, mode RecutMode) (*RecutPlan, error) {
	switch mode {
	case RecutMany, RecutThreeHits, RecutTwo, RecutThree, RecutTwoGo, RecutUnitMany, RecutUnitTwo:
	default:
		return PackRecut(a, m, k, mode)
	}
	if m <= 0 || m > int(^uint(0)>>1)/128 || uint64(m) > 1<<32-1 || k < 1 || k > 128 || len(a) != m*k {
		return nil, ErrShape
	}
	for _, x := range a {
		if uint8(x) > 1 {
			return nil, ErrShape
		}
	}
	var c recutCompact
	c.limit, c.floor = 255, 4
	switch mode {
	case RecutThreeHits:
		c.floor = 3
	case RecutTwo, RecutThree, RecutTwoGo, RecutUnitTwo:
		c.limit, c.floor, c.width = 512, 1, 2
		if mode == RecutThree {
			c.width = 3
		}
	}
	var t *cutTree
	prefix := 1
	if mode < RecutUnitMany {
		tree := cutMST(a, m, k, true)
		t = &tree
		prefix += 2 * k
	}
	p := &RecutPlan{m: m, k: k}
	if excess, ready := c.read(a, m, k, t); ready {
		if program, ok := c.learnCompact(excess); ok {
			header := prefix + 1
			if c.width > 0 {
				header++
			}
			p.data = c.image(header + len(program))
			p.data[0] = byte(mode) + 1
			if t != nil {
				copy(p.data[1:], t.col[:k])
				copy(p.data[1+k:], t.parent[:k])
			}
			p.data[prefix] = byte(len(program) / 3)
			if c.width > 0 {
				p.data[prefix+1] = byte((len(program) / 3) >> 8)
			}
			copy(p.data[header:], program)
			return p, nil
		}
	}
	f, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	p.data = []byte{0}
	p.fallback = f
	return p, nil
}
