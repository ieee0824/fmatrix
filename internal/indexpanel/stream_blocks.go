//go:build !armprobe || streamprobe

package indexpanel

import "math/bits"

// Each group contains a subset of the 128 input columns. The encoder uses
// the same ordering for ordinary columns, common columns, and run starts.
type lineBlockSet [2]uint64

func (s *lineBlockSet) add(j int) {
	s[j>>6] |= uint64(1) << (j & 63)
}

func (s *lineBlockSet) remove(j int) {
	s[j>>6] &^= uint64(1) << (j & 63)
}

func (s *lineBlockSet) pop() int {
	if s[0] != 0 {
		j := bits.TrailingZeros64(s[0])
		s[0] &= s[0] - 1
		return j
	}
	if s[1] != 0 {
		j := bits.TrailingZeros64(s[1])
		s[1] &= s[1] - 1
		return 64 + j
	}
	return 128
}

// A common column a conflicts with a four-column run starting at b exactly
// when b <= a <= b+3. The first compatible pair can always be matched:
// any two crossing matches can be uncrossed. From unmatched runs, follow
// alternating paths. The reached runs and unreached common columns form a
// maximum independent set, preferring common columns on ties.
func lineBlockIndependent(common, runs lineBlockSet) (lineBlockSet, lineBlockSet) {
	if common == (lineBlockSet{}) || runs == (lineBlockSet{}) {
		return common, runs
	}
	var mate [128]byte // matched run start plus one
	x, y := common, runs
	a, b := x.pop(), y.pop()
	for a < 128 && b < 128 {
		switch {
		case a < b:
			a = x.pop()
		case a > b+3:
			b = y.pop()
		default:
			mate[a] = byte(b + 1)
			runs.remove(b)
			a, b = x.pop(), y.pop()
		}
	}
	pending := runs
	for b = pending.pop(); b < 128; b = pending.pop() {
		for j := b; j < b+4; j++ {
			if common[j>>6]&(uint64(1)<<(j&63)) == 0 {
				continue
			}
			common.remove(j)
			// No unmatched common column is reachable, or this path
			// would augment the matching. Each reached mate is new.
			r := int(mate[j]) - 1
			runs.add(r)
			pending.add(r)
		}
	}
	return common, runs
}

func lineBlockAtoms(g *[12]lineBlockSet, sign int) {
	c, d := g[sign], g[sign]
	for i := 1; i < 4; i++ {
		s := g[2*i+sign]
		c[0] &= s[0]
		c[1] &= s[1]
		d[0] &= s[0]>>i | s[1]<<(64-i)
		d[1] &= s[1] >> i
	}
	c, d = lineBlockIndependent(c, d)
	g[8+sign], g[10+sign] = c, d
	for i := 0; i < 4; i++ {
		s := &g[2*i+sign]
		s[0] &^= c[0] | d[0]<<i
		s[1] &^= c[1] | d[1]<<i | d[0]>>(64-i)
	}
}

func appendLineBlockGroups(out []byte, header int, groups []lineBlockSet) []byte {
	for i, s := range groups {
		if s == (lineBlockSet{}) {
			continue
		}
		out[header] |= 1 << i
		for j := s.pop(); j < 128; j = s.pop() {
			out = append(out, byte(j))
		}
		out[len(out)-1] |= 128
	}
	return out
}

// packLineBlocks consumes only the first n ordinary lines. Each four-line
// block starts with the residual mask (positive then negative for each
// line), optionally followed by a common+/common-/run+/run- mask. Group
// payloads start with the atoms, then the residuals. Bit 7 ends a group.
func packLineBlocks(d []byte, n int, atoms bool) []byte {
	size := 0
	for i := 0; i < n; i++ {
		size += 1 + int(d[size])
	}
	d = d[:size]
	out := make([]byte, 0, size-2*(n/4))
	for ; n >= 4; n -= 4 {
		var g [12]lineBlockSet
		for i := 0; i < 4; i++ {
			next := 1 + int(d[0])
			for _, id := range d[1:next] {
				g[2*i+int(id>>7)].add(int(id & 127))
			}
			d = d[next:]
		}
		h := len(out)
		out = append(out, 0)
		if atoms {
			lineBlockAtoms(&g, 0)
			lineBlockAtoms(&g, 1)
			out = append(out, 0)
			out = appendLineBlockGroups(out, h+1, g[8:])
		}
		out = appendLineBlockGroups(out, h, g[:8])
	}
	return append(out, d...)
}

func lineBlockSum(v cartVec, b []int8, d []byte, mask byte) (cartVec, []byte) {
	if mask&1 != 0 {
		for {
			id := d[0]
			d = d[1:]
			v = v.plus(cartLoad(b, id&127))
			if id >= 128 {
				break
			}
		}
	}
	if mask&2 != 0 {
		for {
			id := d[0]
			d = d[1:]
			v = v.minus(cartLoad(b, id&127))
			if id >= 128 {
				break
			}
		}
	}
	return v, d
}

// lineBlocksGo writes one packed int16x4 per line and leaves the following
// table or corrections untouched. Only the last zero to three lines retain
// the ordinary count and signed IDs.
func lineBlocksGo(w []uint32, base cartVec, b []int8, d []byte, atoms bool) []byte {
	for len(w) >= 8 {
		mask := d[0]
		d = d[1:]
		v := base
		var am byte
		if atoms {
			am = d[0]
			d = d[1:]
			v, d = lineBlockSum(v, b, d, am)
		}
		rows := [4]cartVec{v, v, v, v}
		for bit := byte(4); bit <= 8; bit <<= 1 {
			if am&bit == 0 {
				continue
			}
			for {
				id := d[0]
				d = d[1:]
				for i := range rows {
					x := cartLoad(b, (id&127)+byte(i))
					if bit == 4 {
						rows[i] = rows[i].plus(x)
					} else {
						rows[i] = rows[i].minus(x)
					}
				}
				if id >= 128 {
					break
				}
			}
		}
		for i := range rows {
			v, d = lineBlockSum(rows[i], b, d, mask)
			w[2*i] = uint32(uint16(v[0])) | uint32(v[1])<<16
			w[2*i+1] = uint32(uint16(v[2])) | uint32(v[3])<<16
			mask >>= 2
		}
		w = w[8:]
	}
	return axisTable(w, base, b, d)
}
