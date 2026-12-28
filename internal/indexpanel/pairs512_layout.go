//go:build !armprobe || (pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "encoding/binary"

// The two scores used to group 4 rows are the existing instruction
// model and left bytes. Real counts are collected separately, including
// any cost of checking tags or changing how a loop is entered.
type group512Cost struct{ ops, size int }

func (c group512Cost) add(b group512Cost) group512Cost {
	return group512Cost{c.ops + b.ops, c.size + b.size}
}
func (c group512Cost) cheaper(b group512Cost) bool {
	return c.ops < b.ops || c.ops == b.ops && c.size < b.size
}

func normal512(w, n int) group512Cost {
	if n == 0 {
		return group512Cost{}
	}
	if w == 0 {
		return group512Cost{19 + 5*n, 2 + n}
	}
	if w <= 2 {
		return group512Cost{15 + n*(10+4*w), 2 + 4*n}
	}
	u := (w + 2) / 3
	return group512Cost{19 + n*(10+4*w+u), 2 + n*(4*u+1)}
}

func quad512(w, n int, signed bool) group512Cost {
	if n == 0 {
		return group512Cost{}
	}
	if signed {
		return group512Cost{19 + n*(34+17*w), 2 + n*(4*w+4)}
	}
	embed := 0
	if w%3 != 0 {
		embed = 1
	}
	words := (4*w + 2) / 3
	return group512Cost{16 + n*(34+16*w+words-embed), 2 + n*(4*words+4-embed)}
}

func useQuad512(w, n int) bool {
	q := n / 4
	return q > 0 && quad512(w, q, false).add(normal512(w, n-4*q)).cheaper(normal512(w, n))
}

func banks512(w int, bins *[5]int) int {
	saved := 6 + 4*((w+2)/3) - w
	if w <= 2 {
		saved -= 4
	}
	all, mask := 0, 0
	for h, c := range bins {
		if c >= 4 {
			all |= 1 << h
		}
		if c/4*saved >= 19 {
			mask |= 1 << h
		}
	}
	if all == mask {
		return all
	}
	eval := func(x int) group512Cost {
		var cost group512Cost
		rest := 0
		for h, c := range bins {
			if x>>h&1 != 0 {
				cost = cost.add(quad512(w, c/4, true))
				c &= 3
			}
			rest += c
		}
		return cost.add(normal512(w, rest))
	}
	if eval(all).cheaper(eval(mask)) {
		return all
	}
	return mask
}

func entry512(t int) byte {
	if t == 0 {
		return 171
	}
	return byte(4*(42-(t-1)/3) + 2 - (t-1)%3)
}

// A writer with nil data measures the two regions before allocation.
// Distances hi are counted from the end. One tile's order suffices for
// both passes, independent of the number of rows in the matrix.
type writer512 struct {
	data   []byte
	lo, hi int
	mode   Pairs512Mode
}

func (v *writer512) back(b byte) {
	v.hi++
	if v.data != nil {
		v.data[len(v.data)-v.hi] = b
	}
}
func (v *writer512) word(w uint32) {
	if v.data != nil {
		binary.LittleEndian.PutUint32(v.data[v.lo:], w)
	}
	v.lo += 4
}
func (v *writer512) wide(row []uint16) {
	if v.data == nil {
		v.lo += 2 * len(row)
		return
	}
	for _, j := range row {
		binary.LittleEndian.PutUint16(v.data[v.lo:], 8*j)
		v.lo += 2
	}
}
func (v *writer512) normal(pos byte, row []uint16) {
	t := len(row)
	if v.mode == PairsHalf {
		v.wide(row)
		v.back(pos)
		return
	}
	if v.mode == PairsFour || v.mode == pairsFourTop && t != 1 && t != 2 {
		if t < 3 {
			for _, j := range row {
				v.back(byte(j))
			}
			v.back(pos)
			return
		}
		if t == 3 {
			v.word(uint32(pos) | uint32(row[0])<<8 | uint32(row[1])<<16 | uint32(row[2])<<24)
			return
		}
		v.back(pos)
		if v.data == nil {
			v.lo += (t + 3) &^ 3
			return
		}
		slot := (-t) & 3
		var x uint32
		for _, j := range row {
			x |= uint32(j) << (8 * slot)
			slot++
			if slot == 4 {
				v.word(x)
				x, slot = 0, 0
			}
		}
		return
	}
	if t == 1 || t == 2 {
		x := uint32(row[t-1]) << 9
		if t == 2 {
			x |= uint32(row[0])
		}
		if v.mode == PairsOldTop || v.mode >= PairsTop {
			v.word(x | uint32(pos)<<24)
		} else {
			v.word(x<<9 | uint32(pos))
		}
		return
	}
	v.back(pos)
	if v.data == nil {
		v.lo += 4 * ((t + 2) / 3)
		return
	}
	slot := (3 - t%3) % 3
	var x uint32
	for _, j := range row {
		x |= uint32(j) << (9 * slot)
		slot++
		if slot == 3 {
			v.word(x)
			x, slot = 0, 0
		}
	}
}

func (v *writer512) joined(s *pairsRows, base, t int, order []byte) {
	tag := 172 + t - 1
	if v.mode == PairsSave {
		tag += 14
	}
	v.back(byte(tag))
	v.back(byte(len(order)/4 - 1))
	for start := 0; start < len(order); start += 4 {
		var x uint32
		slot := 0
		for i, pos := range order[start : start+4] {
			for _, j := range s.row(base + int(pos)) {
				x |= uint32(j) << (9 * slot)
				slot++
				if slot == 3 {
					v.word(x)
					x, slot = 0, 0
				}
			}
			if i < 3 || slot == 0 {
				v.back(pos)
			} else {
				v.word(x | uint32(pos)<<24)
			}
		}
	}
}

// Group rows by how many of their IDs are in the second half. Encode
// the distance from the midpoint. The group fixes each distance's sign.
func (v *writer512) bank(s *pairsRows, base, t int, order []byte) (rest, groups int) {
	var count, next [5]int
	var bin, positions [256]byte
	for i, pos := range order {
		h := 0
		for _, j := range s.row(base + int(pos)) {
			if j >= 256 {
				h++
			}
		}
		count[h]++
		bin[i] = byte(h)
	}
	for h := 1; h <= t; h++ {
		next[h] = next[h-1] + count[h-1]
	}
	for i, pos := range order {
		h := bin[i]
		positions[next[h]] = pos
		next[h]++
	}
	mask := banks512(t, &count)
	for h, n := range count[:t+1] {
		rows := positions[next[h]-n : next[h]]
		if mask>>h&1 != 0 {
			cut := n &^ 3
			v.back(byte(172 + (t-1)*(t+2)/2 + h))
			v.back(byte(cut/4 - 1))
			groups++
			for _, pos := range rows[:cut] {
				v.back(pos)
				for _, j := range s.row(base + int(pos)) {
					if v.data != nil {
						if j < 256 {
							v.data[v.lo] = byte(256 - j)
						} else {
							v.data[v.lo] = byte(j - 256)
						}
					}
					v.lo++
				}
			}
			rows = rows[cut:]
		}
		rest += copy(order[rest:], rows)
	}
	return
}

func (v *writer512) tile(s *pairsRows, base, n int) {
	var count, next [129]int
	var sorted [256]byte
	for i := range n {
		count[len(s.row(base+i))]++
	}
	for t := 1; t <= 128; t++ {
		next[t] = next[t-1] + count[t-1]
	}
	for i := range n {
		t := len(s.row(base + i))
		sorted[next[t]] = byte(i)
		next[t]++
	}
	v.back(0)
	mark := v.hi
	groups := 0
	for t, k := range count {
		if k == 0 {
			continue
		}
		order := sorted[next[t]-k : next[t]]
		if v.mode == PairsSave && t > 0 && t <= 4 {
			left, ng := v.bank(s, base, t, order)
			order = order[:left]
			groups += ng
		} else if (v.mode == PairsJoin || v.mode == PairsSave) && t > 0 && t <= 8 && useQuad512(t, k) {
			v.joined(s, base, t, order[:k&^3])
			order = order[k&^3:]
			groups++
		}
		if len(order) == 0 {
			continue
		}
		tag := entry512(t)
		if v.mode == PairsFour || v.mode == pairsFourTop {
			tag = byte(128 - t)
		}
		if v.mode == PairsHalf {
			tag = byte(t)
		}
		v.back(tag)
		v.back(byte(len(order) - 1))
		groups++
		for _, pos := range order {
			v.normal(pos, s.row(base+int(pos)))
		}
	}
	if groups < 1 || groups > 151 {
		panic("pairs512 group count")
	}
	if v.data != nil {
		v.data[len(v.data)-mark] = byte(groups)
	}
}

func (s *pairsRows) pack(start int, mode Pairs512Mode) []byte {
	m := len(s.at) - 1
	if mode == PairsSerial {
		v := writer512{lo: start, data: make([]byte, start+2*len(s.ids)+m), mode: mode}
		v.wide(s.ids)
		for i := range m {
			v.back(byte(len(s.row(i))))
		}
		return v.data
	}
	v := writer512{lo: start, mode: mode}
	for {
		for base := 0; base < m; base += 256 {
			v.tile(s, base, min(256, m-base))
		}
		if v.data != nil {
			if v.lo+v.hi != len(v.data) {
				panic("pairs512 size mismatch")
			}
			return v.data
		}
		v.data = make([]byte, v.lo+v.hi)
		v.lo, v.hi = start, 0
	}
}
