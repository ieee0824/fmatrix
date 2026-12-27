//go:build !armprobe || usedprobe

package indexpanel

import "runtime"

// UsedRanks stores the three direct ranks per row with a dense numbering of
// just the sums needed by this left matrix. Each right-hand side is fresh.
type UsedRanks struct {
	rows  *Offsets
	count [28]uint16 // ordinary and crossing, alternating in step-three order
	pairs []uint16   // two byte offsets into 4- or 5-bit subset tables
}

const (
	usedKeep = 80 // the first 16 left sums and two live groups of 32
	usedFlag = uint16(1 << 15)
)

func (p *UsedRanks) Bytes() int { return p.rows.Bytes() + 56 + 2*len(p.pairs) }

func (p *UsedRanks) WorkLen4() int {
	return 2 * (usedKeep + len(p.pairs) + int(p.count[0]>>15))
}

func usedLeft(i int) int { return rank5Width(i) - (rank5K(i) - 1) }

func usedWord(c []byte) uint64 {
	return uint64(c[0]) | uint64(c[1])<<8 | uint64(c[2])<<16 | uint64(c[3])<<24 | uint64(c[4])<<32
}

// All ordinary masks (including the shared zero if used) come first.
// Two of the references always fit in 13 bits. This preserves the
// 13+13+14 direct row kernel even if every sum is requested.
func PackUsedRanks(cols []byte, m, k, d int) (*UsedRanks, error) {
	q, err := PackOffsets(cols, m, k, d, Rank5)
	if err != nil {
		return nil, err
	}
	p := &UsedRanks{rows: q}
	const requested = ^uint16(0)
	var ids [9678]uint16
	for i := 0; i < len(q.codes); i += 5 {
		x := usedWord(q.codes[i:])
		ids[x&8191], ids[(x>>13)&8191], ids[x>>26] = requested, requested, requested
	}
	for i := range 14 {
		at := rank5Base(i)
		if ids[at] == requested {
			p.count[0] = usedFlag
		}
		ids[at] = 0
	}
	var regular, total int
	for i, v := range ids {
		if v == requested {
			if i < 8192 {
				regular++
			}
			total++
		}
	}
	p.pairs = make([]uint16, 0, total)
	first := p.count[0] >> 15
	next := [2]uint16{first, first + uint16(regular)}
	emit := func(h, idx, x, y int) {
		if ids[idx] != requested {
			return
		}
		if h&1 != 0 && x == 0 {
			p.count[h] |= usedFlag
		}
		p.pairs = append(p.pairs, uint16(x<<3|y<<11))
		p.count[h]++
		ids[idx] = next[h&1]
		next[h&1]++
	}
	// Each block's right half combines with the left half of the
	// same block and of the block three steps ahead. 3 and 14 are
	// coprime, so the 28 half-tables form a single cycle.
	for t := range 14 {
		i := 3 * t % 14
		l, k := usedLeft(i), rank5K(i)
		for mask := 1; mask < 1<<rank5Width(i); mask++ {
			emit(2*t, rank5Base(i)+mask, mask&((1<<l)-1), mask>>l)
		}
		limit := 1 << usedLeft((i+3)%14)
		idx := rank5Ends(i)
		for a := 1; a < k; a++ {
			for sel := 0; sel < 1<<(a-1); sel++ {
				for tail := 1; tail < 1<<(k-a); tail++ {
					x, y := (2*sel+1)<<(k-1-a), tail
					if y >= limit {
						// Only a=1, k=6, limit=16 can cross here.
						// The right half's zero is dead by this point.
						x, y = 0, y-limit
					}
					emit(2*t+1, idx, x, y)
					idx++
				}
			}
		}
	}
	for i := 0; i < len(q.codes); i += 5 {
		c := q.codes[i:]
		x := usedWord(c)
		y := uint64(ids[x&8191]) | uint64(ids[(x>>13)&8191])<<13 | uint64(ids[x>>26])<<26
		c[0], c[1], c[2], c[3], c[4] = byte(y), byte(y>>8), byte(y>>16), byte(y>>24), byte(y>>32)
	}
	return p, nil
}

// ARMv6 SXTB16 creates lanes (0,2) and (1,3). Match that order for
// the extra point borrowed from the following half, too.
func usedSpecial(out []uint32, b []int8, x, y int, interleaved bool) {
	for k := range 2 {
		a, c := 2*k, 2*k+1
		if interleaved {
			a, c = k, k+2
		}
		lo := int16(b[x+a]) + int16(b[y+a])
		hi := int16(b[x+c]) + int16(b[y+c])
		out[k] = uint32(uint16(lo)) | uint32(uint16(hi))<<16
	}
}

func (p *UsedRanks) fill(w []uint32, b []int8, native bool) {
	// The first 16 entries are retained until closing the cycle.
	scratch := len(p.pairs) + int(p.count[0]>>15)
	left, right := scratch, scratch+48
	ordinary(w, b, left, 0, usedLeft(0), native)
	zero := int(p.count[0] >> 15)
	if zero != 0 {
		w[0], w[1] = 0, 0
	}
	pos := [2]int{zero, zero}
	for h := 0; h < 28; h += 2 {
		pos[1] += int(p.count[h] &^ usedFlag)
	}
	op := p.pairs
	for t := range 14 {
		i := 3 * t % 14
		j := (i + 3) % 14
		ordinary(w, b, right, 128*i/14+usedLeft(i), rank5K(i)-1, native)
		for edge := range 2 {
			h := 2*t + edge
			a, c := left, right
			if edge != 0 {
				if j == 0 {
					left = scratch
				} else {
					left = scratch + 16
					ordinary(w, b, left, 128*j/14, usedLeft(j), native)
				}
				if p.count[h]&usedFlag != 0 {
					// A 5-bit tail needs a fifth point past a 4-bit
					// half. Its head is always the last point of i.
					x, y := 4*(128*(i+1)/14-1), 4*(128*j/14+4)
					usedSpecial(w[2*right:], b, x, y, native && runtime.GOARCH == "arm")
				}
				a, c = right, left
			}
			n := int(p.count[h] &^ usedFlag)
			if n == 0 {
				continue
			}
			if native {
				usedJoin(&w[2*pos[edge]], &op[0], &w[2*a], &w[2*c], n)
			} else {
				for k, v := range op[:n] {
					foldAdd(w, pos[edge]+k, a+int(byte(v)>>3), c+int(v>>11))
				}
			}
			pos[edge] += n
			op = op[n:]
		}
	}
}

func (p *UsedRanks) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.rows == nil || len(b) != 512 || len(w) < p.WorkLen4() || len(dst) != 4*(len(p.rows.codes)/5) {
		return ErrShape
	}
	native := quotaNative(b, w)
	p.fill(w, b, native)
	m := len(p.rows.codes) / 5
	if native {
		rankRows(&dst[0], &p.rows.codes[0], &w[0], m, false)
		return nil
	}
	for i := range m {
		ids, _ := p.rows.ranks(i)
		for j := range 4 {
			var sum int32
			for _, v := range ids[:3] {
				sum += int32(int16(w[2*v+j/2] >> (16 * (j & 1))))
			}
			dst[4*i+j] = sum
		}
	}
	return nil
}
