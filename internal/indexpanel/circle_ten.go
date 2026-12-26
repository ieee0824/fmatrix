//go:build !armprobe || circletenprobe

package indexpanel

import "math"

// CircleTen keeps the same unordered eight lookups as Circle.
// The fixed decoder array is included in Bytes.
type CircleTen struct {
	low  []uint64
	tag  []uint16
	high [463]uint32
}

// Each entry is a list of eight nibbles summing to at most 14. The
// first repeated pair leads the list. The other six stay in order.
func duplicateIndex(a [8]uint32) int {
	for i := 0; i < 7; i++ {
		if a[i] == a[i+1] {
			return i
		}
	}
	panic("eight distinct nonnegative integers cannot sum to 14")
}

func lead(a [8]uint32, j int) [8]uint32 {
	u, v := a[j], a[j+1]
	copy(a[2:j+2], a[:j])
	a[0], a[1] = u, v
	return a
}

func profileKey(a [8]uint32) uint32 {
	key := uint32(0)
	for _, q := range a {
		key = key<<4 | q
	}
	return key
}

// Enumerate nondecreasing tuples in lexicographic order. At each
// carry, the smallest possible suffix repeats the incremented digit.
func (p *CircleTen) profiles() (keys [463]uint32) {
	var a [8]uint32
	for id := 0; ; id++ {
		keys[id] = profileKey(a)
		for i, v := range lead(a, duplicateIndex(a)) {
			p.high[id] |= v << (4 * i)
		}
		left, i := 14, 7
		for _, v := range a {
			left -= int(v)
		}
		for ; i >= 0; i-- {
			left += int(a[i])
			if int(a[i]+1)*(8-i) <= left {
				break
			}
		}
		if i < 0 {
			if id+1 != len(keys) {
				panic("profile count")
			}
			return keys
		}
		v := a[i] + 1
		for ; i < 8; i++ {
			a[i] = v
		}
	}
}

func circleTenCode(keys *[463]uint32, a [8]uint32) (low uint64, tag uint16) {
	for i := 1; i < 8; i++ {
		v, j := a[i], i
		for j > 0 && a[j-1] > v {
			a[j] = a[j-1]
			j--
		}
		a[j] = v
	}
	var high [8]uint32
	for j, id := range a {
		high[j] = id >> 9
	}
	key := profileKey(high)
	l, r := 0, len(keys)
	for l < r {
		mid := (l + r) / 2
		if keys[mid] < key {
			l = mid + 1
		} else {
			r = mid
		}
	}
	if l >= len(keys) || keys[l] != key {
		panic("unknown circle profile")
	}
	a = lead(a, duplicateIndex(high))
	// The two starts are distinct. The exceptional gap 57 cannot
	// be repeated, so the first two bytes cannot coincide.
	if (uint8(a[0]) > uint8(a[1])) != (a[7]&256 != 0) {
		a[0], a[1] = a[1], a[0]
	}
	tag = uint16(l) << 7
	for j, id := range a {
		low |= uint64(uint8(id)) << (8 * j)
		if j < 7 {
			tag |= uint16(id>>8&1) << j
		}
	}
	return
}

func PackCircleTen(cols []byte, m, k, d int) (*CircleTen, error) {
	if k != 128 || d != 16 || m < 1 || m > math.MaxInt/32 || len(cols) != 16*m || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &CircleTen{low: make([]uint64, m), tag: make([]uint16, m)}
	keys := p.profiles()
	for i := range m {
		row := (*[16]byte)(cols[i*16 : i*16+16])
		start := circlePhase(row)
		var ids [8]uint32
		for j := range 8 {
			at := start + 2*j
			x, y := int(row[at]), int(row[(at+1)&15])
			ids[j] = circleRank(x, (y-x)&127)
		}
		p.low[i], p.tag[i] = circleTenCode(&keys, ids)
	}
	return p, nil
}

func (p *CircleTen) Bytes() int    { return 10*len(p.low) + 4*len(p.high) }
func (p *CircleTen) WorkLen4() int { return 2 * circleEntries }

func (p *CircleTen) ids(i int) (a [8]uint32) {
	low, tag := p.low[i], p.tag[i]
	high, mask := p.high[tag>>7], uint32(tag&127)
	if uint8(low) > uint8(low>>8) {
		mask |= 128
	}
	for j := range a {
		a[j] = uint32(low&255) | (mask&1)<<8 | (high&15)<<9
		low, mask, high = low>>8, mask>>1, high>>4
	}
	return
}

func (p *CircleTen) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.low) == 0 || len(dst) != 4*len(p.low) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	fillCircle(work, b, native)
	if native {
		circleTenRows(&dst[0], &p.low[0], &p.tag[0], &p.high[0], &work[0], len(p.low))
	} else {
		for i := range p.low {
			var sum [4]int32
			for _, rank := range p.ids(i) {
				for j := range 4 {
					sum[j] += int32(int16(work[2*int(rank)+j/2] >> (16 * (j & 1))))
				}
			}
			copy(dst, sum[:])
			dst = dst[4:]
		}
	}
	return nil
}
