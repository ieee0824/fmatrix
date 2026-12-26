//go:build !armprobe || cutsprobe

package indexpanel

import "encoding/binary"

// 25 triples, 26 pairs, one singleton. All 254 nonempty local masks
// have their own slot. 0 and 255 are the two spellings of zero.
func cutStep(i int) int {
	if i < 75 {
		return 3
	}
	if i < 127 {
		return 2
	}
	return 1
}
func cutBlockStart(i int) int {
	if i < 75 {
		return i - i%3
	}
	if i < 127 {
		return i - (i-75)%2
	}
	return 127
}
func (a cutMask) block(i int) byte {
	value := a.get(i)
	if i < 127 {
		value |= a.get(i+1) << 1
	}
	if i < 75 {
		value |= a.get(i+2) << 2
	}
	return value
}

func cutBlockCenter(rows []cutMask) (cutMask, bool) {
	var search func(c, used cutMask, left int) (cutMask, bool)
	search = func(c, used cutMask, left int) (cutMask, bool) {
		for _, row := range rows {
			d := row.xor(c)
			var positions [4]int
			n := 0
			for d != (cutMask{}) && n < 4 {
				j := cutBlockStart(d.pop())
				if n == 0 || positions[n-1] != j {
					positions[n] = j
					n++
				}
			}
			if n < 4 {
				continue
			}
			if left > 0 {
				for _, i := range positions {
					if used.get(i) == 1 {
						continue
					}
					u, v := used, c
					u.toggle(i)
					for j := i; j < i+cutStep(i); j++ {
						if row.get(j) != c.get(j) {
							v.toggle(j)
						}
					}
					if s, ok := search(v, u, left-1); ok {
						return s, true
					}
				}
			}
			return cutMask{}, false
		}
		return c, true
	}
	return search(rows[0], cutMask{}, 3)
}
func cutBlockData(a []int8, m int) []byte {
	rows := make([]cutMask, m)
	data := make([]byte, 17+3*m)
	data[0] = cutPartition<<4 | 3
	for i := range m {
		var x cutMask
		for j, b := range a[128*i : 128*(i+1)] {
			if b != 0 {
				x.toggle(j)
			}
		}
		d := x.xor(rows[0]).count()
		if i > 0 && d > 18 {
			if d < 110 {
				return nil
			}
			x = cutMask{^x.lo, ^x.hi}
			data[17+3*i] = 1
		}
		rows[i] = x
	}
	center, ok := cutBlockCenter(rows)
	if !ok {
		return nil
	}
	binary.LittleEndian.PutUint64(data[1:9], center.lo)
	binary.LittleEndian.PutUint64(data[9:17], center.hi)
	for i, row := range rows {
		x := row.xor(center)
		var pos [3]byte
		n := 0
		base := byte(0)
		for j := 0; j < 128; j += cutStep(j) {
			mask := x.block(j)
			if mask != 0 {
				pos[n] = base + mask
				n++
			}
			base += (1 << cutStep(j)) - 1
		}
		at := 17 + 3*i
		*(*[3]byte)(data[at:]) = cutTriple(pos[:n], nil, data[at])
	}
	return data
}

func (p *CutPlan) mulBlocks(dst []int32, b []int8, w []uint32, native bool) error {
	center := cutMask{binary.LittleEndian.Uint64(p.data[1:9]), binary.LittleEndian.Uint64(p.data[9:17])}
	var zero, one uint64
	base := 0
	for j := 0; j < 128; j += cutStep(j) {
		width := cutStep(j)
		for d := range width {
			v := codeInput(b, j+d, false)
			if center.get(j+d) == 1 {
				zero = roundAdd(zero, v, false)
				v = cutNeg(v)
			} else {
				one = roundAdd(one, v, false)
			}
			for mask := 0; mask < 1<<d; mask++ {
				sum := v
				if mask > 0 {
					sum = roundAdd(roundEntry(w, base+mask), v, false)
				}
				putRoundEntry(w, base+(1<<d)+mask, sum)
			}
		}
		base += (1 << width) - 1
	}
	putRoundEntry(w, 0, 0)
	putRoundEntry(w, 255, 0)
	putRoundEntry(w, 256, zero)
	putRoundEntry(w, 257, one)
	rows := p.data[17:]
	if !native || !cutNativeTriple(dst, w, rows, false) {
		cutTripleGo(dst, w, rows, false)
	}
	return nil
}
