//go:build !armprobe || listcutprobe

package indexpanel

// The two sixteen-bit counts are ordered lexicographically. Only rows
// containing a name are visited. The current row stores the active bit
// implicitly (length > width) and the names in increasing birth order.
type postingWinner struct {
	score uint32
	birth uint16
	slot  byte
	stale bool
}

type recutLists struct {
	recutLearner
	post    [256][]uint16
	best    [256]postingWinner
	scratch []uint16
}

// Allocate one contiguous set of postings and a single intersection
// buffer. All later posting lists split ranges of this first allocation.
func (d *recutLists) index() int {
	excess, size := 0, 0
	for i := range d.gen {
		d.gen[i] = uint16(i)
	}
	for _, off := range d.at {
		n := int(d.rows[off] & 127)
		size += n
		excess += max(0, n-d.width)
		for _, a := range d.rows[off+1 : off+n+1] {
			d.use[a]++
		}
	}
	if excess == 0 {
		return 0
	}
	mem := make([]uint16, size+len(d.at))
	for j, n := range d.use {
		d.post[j] = mem[:0:n]
		mem = mem[n:]
	}
	d.scratch = mem
	for row, off := range d.at {
		n := int(d.rows[off] & 127)
		for _, a := range d.rows[off+1 : off+n+1] {
			d.post[a] = append(d.post[a], uint16(row))
		}
	}
	return excess
}

// One histogram sweep gets every pair whose younger member is j.
// A strict head count also breaks score ties that concern short rows.
func (d *recutLists) refresh(j byte) {
	var best postingWinner
	if d.use[j] >= d.floor {
		var hist [256]uint32
		for _, row := range d.post[j] {
			off := d.at[row]
			n := int(d.rows[off] & 127)
			unit := uint32(1)
			if n > d.width {
				unit += 1 << 16
			}
			for _, i := range d.rows[off+1 : off+1+n] {
				if i == j {
					break
				}
				v := hist[i] + unit
				hist[i] = v
				if v > best.score || v == best.score && d.gen[i] < best.birth {
					best = postingWinner{v, d.gen[i], i, false}
				}
			}
		}
	}
	d.best[j] = best
}

// A stale winner remains an upper bound, including the original
// tie-break names. Its slot may have a new owner by now.
func (d *recutLists) nextList() (byte, byte, uint32) {
	for {
		var best postingWinner
		var j int
		for k := range d.best {
			c := d.best[k]
			if c.score == 0 || d.use[k] == 0 {
				continue
			}
			if c.score > best.score || c.score == best.score &&
				(c.birth < best.birth || c.birth == best.birth && d.gen[k] < d.gen[j]) {
				best, j = c, k
			}
		}
		if !best.stale {
			return best.slot, byte(j), best.score
		}
		d.refresh(byte(j))
	}
}

func (d *recutLists) replaceRow(row uint16, a, b, dst byte) {
	off := d.at[row]
	n := int(d.rows[off] & 127)
	line := d.rows[off+1 : off+n+1]
	// Removing two terms leaves n-2 old names. If the row becomes
	// short, any pair between these survivors loses an active hit.
	cross := n == d.width+1 && n >= 4
	pos := 0
	for _, i := range line {
		if i == a || i == b {
			continue
		}
		c := &d.best[i]
		if cross || c.slot == a || c.slot == b {
			c.stale = true
		}
		line[pos] = i
		pos++
	}
	line[pos] = dst
	d.rows[off]--
}

// Split A,B into A\B, B\A and A∩B. Write each difference into its
// own prefix. The intersection always fits the released suffix of A,
// regardless of which physical ID the caller recycles.
func (d *recutLists) replaceLists(a, b, dst byte, step int) {
	x, y := d.post[a], d.post[b]
	u, v, common := x[:0], y[:0], d.scratch[:0]
	i, j := 0, 0
	for i < len(x) && j < len(y) {
		row := x[i]
		switch {
		case row < y[j]:
			u = append(u, row)
			i++
		case y[j] < row:
			v = append(v, y[j])
			j++
		default:
			common = append(common, row)
			d.replaceRow(row, a, b, dst)
			i++
			j++
		}
	}
	copy(x[len(u):], x[i:])
	copy(y[len(v):], y[j:])
	left, right := len(x)-len(common), len(y)-len(common)
	d.post[a], d.post[b] = x[:left:left], y[:right:right]
	d.use[a], d.use[b] = left, right
	d.best[a].stale, d.best[b].stale = true, true
	z := x[left:]
	copy(z, common)
	d.post[dst] = z
	d.use[dst] = len(common)
	d.gen[dst] = uint16(256 + step)
	d.refresh(dst)
}

func (d *recutLists) learnLists() ([]byte, bool) {
	excess := d.index()
	if excess == 0 {
		return nil, true
	}
	for j, n := range d.use {
		if n != 0 {
			d.refresh(byte(j))
		}
	}
	var program []byte
	for step := 0; step < d.limit && excess > 0; step++ {
		a, b, score := d.nextList()
		active, hits := int(score>>16), int(score&65535)
		if active == 0 || hits < d.floor || d.width > 0 && excess > (d.limit-step)*active {
			break
		}
		dst, ok := d.place(a, b, hits)
		if !ok {
			break
		}
		d.replaceLists(a, b, dst, step)
		program = append(program, dst, a, b)
		excess -= active
	}
	return program, d.width == 0 || excess == 0
}

// PackRecutLists uses sparse row postings for up to 65535 rows.
// For longer inputs use the 32-bit counts of the bitmap builder.
func PackRecutLists(a []int8, m, k int, mode RecutMode) (*RecutPlan, error) {
	if m > 65535 {
		return PackRecutCompact(a, m, k, mode)
	}
	d := recutLists{recutLearner: recutLearner{floor: 4, limit: 255}}
	switch mode {
	case RecutMany, RecutUnitMany:
	case RecutThreeHits:
		d.floor = 3
	case RecutTwo, RecutTwoGo, RecutThree, RecutUnitTwo:
		d.limit, d.floor, d.width = 512, 1, 2
		if mode == RecutThree {
			d.width = 3
		}
	default:
		return PackRecut(a, m, k, mode)
	}
	if m < 1 || k < 1 || k > 128 || len(a) != m*k {
		return nil, ErrShape
	}
	for _, v := range a {
		if uint8(v) > 1 {
			return nil, ErrShape
		}
	}
	var t cutTree
	prefix := 1
	var ready bool
	if mode >= RecutUnitMany {
		ready = d.units(a, m, k)
	} else {
		t = cutMST(a, m, k, true)
		prefix += 2 * k
		ready = d.encode(&t, a, m)
	}
	if ready {
		if program, ok := d.learnLists(); ok {
			header := prefix + 1
			if d.width > 0 {
				header++
			}
			data := d.emit(header+len(program), false)
			data[0] = byte(mode) + 1
			if prefix > 1 {
				copy(data[1:], t.col[:k])
				copy(data[1+k:], t.parent[:k])
			}
			data[prefix] = byte(len(program) / 3)
			if d.width > 0 {
				data[prefix+1] = byte(len(program) / 3 >> 8)
			}
			copy(data[header:], program)
			return &RecutPlan{m: m, k: k, data: data}, nil
		}
	}
	f, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	return &RecutPlan{m: m, k: k, data: []byte{0}, fallback: f}, nil
}
