//go:build !armprobe || (tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// TritMode selects a reader. The mapping and optional parent/order words
// are determined from the left matrix alone.
type TritMode uint8

const (
	TritRaw TritMode = iota
	TritSplit
	TritHalf
	TritWide
	TritRefZero
	TritPrev
	TritRef2
	TritRef4
	TritStraight
	TritUnique
	TritStep2
	TritStep4
	TritPath2
	TritPath4
)

type Trit struct {
	data []byte
	m    int
	mode TritMode
}

func (p *Trit) Bytes() int        { return len(p.data) }
func (p *Trit) BackingBytes() int { return cap(p.data) }
func (p *Trit) table() int {
	switch p.mode {
	case TritRaw:
		return -1
	case TritSplit:
		return 0
	case TritWide, TritRef4, TritStep4, TritPath4:
		return 2
	default:
		return 1
	}
}

func (p *Trit) WorkLen4() int {
	if p.mode == TritRaw {
		return 0
	}
	return 256 << p.table()
}

// PackTrit never copies a selector or a jump target from its caller.
// size is the exact left storage promised by the planner. The plan
// contains zero or one little-endian 16-bit instruction per row.
func PackTrit(a []int8, m, k int, mode TritMode, size int, plan []byte) (*Trit, error) {
	if k != 128 || m < 1 || m > 4096 || len(a) != 128*m || mode > TritPath4 || size < m || size > 260*m+2 ||
		mode <= TritRefZero && len(plan) != 0 || mode > TritRefZero && len(plan) != 2*m {
		return nil, ErrShape
	}
	for _, x := range a {
		if uint8(x+1) > 2 {
			return nil, ErrShape
		}
	}
	p := &Trit{make([]byte, size), m, mode}
	ok := false
	switch {
	case mode <= TritSplit:
		ok = p.packLists(a)
	case mode < TritStraight:
		ok = p.packRows(a, plan)
	default:
		ok = p.packRoute(a, plan)
	}
	if !ok {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Trit) packLists(a []int8) bool {
	var pos, neg [128]byte
	lo, hi := 0, len(p.data)
	for i := range p.m {
		v, u := 0, 0
		for j, x := range a[128*i : 128*i+128] {
			switch x {
			case 1:
				pos[v] = byte(j)
				v++
			case -1:
				neg[u] = byte(j)
				u++
			}
		}
		if p.mode == TritRaw {
			if hi-lo < 2+u+v {
				return false
			}
			p.data[lo], p.data[lo+1] = byte(128-u), byte(128-v)
			lo += 2
			lo += copy(p.data[lo:], neg[:u])
			lo += copy(p.data[lo:], pos[:v])
		} else {
			if hi-lo < 2+2*(u+v) {
				return false
			}
			hi -= 2
			p.data[hi+1], p.data[hi] = byte(128-v), byte(128-u)
			for _, ids := range [][]byte{pos[:v], neg[:u]} {
				for _, j := range ids {
					binary.LittleEndian.PutUint16(p.data[lo:], 8*uint16(j))
					lo += 2
				}
			}
		}
	}
	return lo == hi
}

// Each coordinate is completed before starting the next. An opposite
// sign costs two equal references in 2 KiB or one doubled value in 4 KiB.
// At every add the partial coefficient lies between -1 and +1.
func tritDelta(ids *[128]uint16, row, prev []int8, sign int8, wide bool) int {
	n := 0
	for j, x := range row {
		if sign != 0 {
			x -= sign * prev[j]
		}
		if x == 0 {
			continue
		}
		index := 2 * j
		if wide {
			index *= 2
		}
		if x < 0 {
			index++
			x = -x
		}
		if x == 2 && wide {
			index += 2
			x = 1
		}
		if n+int(x) > 128 {
			return -1
		}
		for range x {
			ids[n] = uint16(8 * index)
			n++
		}
	}
	return n
}

func (p *Trit) packRows(a []int8, plan []byte) bool {
	var ids [128]uint16
	lo, hi := 0, len(p.data)
	for i := range p.m {
		d := 0
		if len(plan) > 0 {
			d = int(binary.LittleEndian.Uint16(plan[2*i:]))
		}
		if d > i || d > 256 || p.mode == TritPrev && d > 1 {
			return false
		}
		var sign int8
		if d != 0 {
			sign = 1
		}
		n := tritDelta(&ids, a[128*i:128*i+128], a[128*(i-d):], sign, p.table() == 2)
		if n < 0 || hi-lo < 1+2*n {
			return false
		}
		hi--
		if d != 0 {
			if n > 126 || hi-lo < 1+2*n {
				return false
			}
			p.data[hi] = byte(255 - n)
			hi--
			p.data[hi] = byte(d - 1)
		} else {
			p.data[hi] = byte(128 - n)
		}
		for _, v := range ids[:n] {
			binary.LittleEndian.PutUint16(p.data[lo:], v)
			lo += 2
		}
	}
	return lo == hi
}

func (p *Trit) packRoute(a []int8, plan []byte) bool {
	var seen [128]uint32
	var ids [128]uint16
	last, n, groups := 0, 0, 0
	copies := false
	// Size pass validates the permutation and all additional destinations,
	// before an offset can be used to access the destination array.
	for i := range p.m {
		code := binary.LittleEndian.Uint16(plan[2*i:])
		j := int(code & 8191)
		bit := uint32(1) << (j & 31)
		if j >= p.m || seen[j>>5]&bit != 0 {
			return false
		}
		seen[j>>5] |= bit
		if copies {
			if code>>14 != 0 {
				return false
			}
			for t, v := range a[128*j : 128*j+128] {
				if a[128*last+t] != v {
					return false
				}
			}
		} else {
			if code>>14 == 3 || i == 0 && code>>14 != 2 {
				return false
			}
			groups++
			last = j
		}
		copies = code&8192 != 0
	}
	lo, hi := 2+len(plan), len(p.data)-groups
	if copies || hi < lo {
		return false
	}
	binary.LittleEndian.PutUint16(p.data, uint16(groups))
	copy(p.data[2:], plan)
	end := len(p.data)
	last = 0
	for i := range p.m {
		code := binary.LittleEndian.Uint16(plan[2*i:])
		if !copies {
			j := int(code & 8191)
			sign := [...]int8{1, -1, 0}[code>>14]
			n = tritDelta(&ids, a[128*j:128*j+128], a[128*last:], sign, p.table() == 2)
			if n < 0 || hi-lo < 2*n {
				return false
			}
			for _, v := range ids[:n] {
				hi -= 2
				binary.LittleEndian.PutUint16(p.data[hi:], v)
			}
			end--
			p.data[end] = byte(128 - n)
			last = j
		}
		copies = code&8192 != 0
	}
	return hi == lo
}
