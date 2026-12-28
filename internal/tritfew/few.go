// Package tritfew encodes a reusable m-by-128 ternary panel for a single
// int8 column. Lists and full-width records coexist in one stream. If
// every row has at most 30 entries, Pack needs no right table.
package tritfew

import (
	"encoding/binary"
	"errors"
)

var (
	ErrShape = errors.New("tritfew: invalid shape or workspace")
	ErrTrit  = errors.New("tritfew: coefficient outside {-1,0,1}")
)

// Plan retains only the stream plus its row count and a table flag.
type Plan struct {
	data  []byte
	m     int
	table bool
}

// Stats counts records and list lengths. Every dense row reads 48 halfwords.
type Stats struct {
	Short, Partial, Dense    int
	ShortTerms, PartialTerms int
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen1() int {
	if p.table {
		return 512
	}
	return 0
}

// The two 3-column tables have 14 pairs [v,-v] each. The last 2-column
// table shares zero with the second table at halfword 28. This is the
// same physical table as the general reader in package tritone.
var code = [...]byte{21, 17, 27, 13, 11, 15, 25, 19, 23, 7, 5, 8, 3, 0, 2, 9, 4, 6, 22, 18, 24, 14, 10, 12, 26, 16, 20}

func keys(x []int8) (byte, byte, byte) {
	r := (*[8]int8)(x)
	a := code[13+r[0]+3*r[1]+9*r[2]]
	b := code[13+r[3]+3*r[4]+9*r[5]]
	c := code[13+r[6]+3*r[7]]
	if c != 0 {
		c += 26
	}
	return a, b, c
}

// Return the negative and positive counts, and, for a long row or when asked,
// the number of nonzero groups among the 48 groups of 3,3,2 columns.
func count(r []int8, groups bool) (int, int, int) {
	var q, p, h int
	for _, v := range r {
		x := uint8(v)
		if x+1 > 2 {
			return -1, 0, 0
		}
		q += int(x >> 7)
		p += int((x + 1) >> 1)
	}
	if q+p > 30 || groups && q+p >= 20 {
		for j := 0; j < 128; j += 8 {
			x := (*[8]int8)(r[j:])
			h += int((x[0]|x[1]|x[2])&1) + int((x[3]|x[4]|x[5])&1) + int((x[6]|x[7])&1)
		}
	}
	return q, p, h
}

// Pack verifies all trits and generates all branch offsets itself.
// The 32-byte limit holds for each individual row, including headers.
func Pack(a []int8, m int) (*Plan, error) {
	return pack(a, m, false)
}

// PackOptimal minimizes A32 instruction positions among these three
// record types, paying for the shared table once. Equal costs prefer
// fewer stream bytes. This model omits packing and cache effects.
func PackOptimal(a []int8, m int) (*Plan, error) {
	return pack(a, m, true)
}

// A partial record beats a short one iff 3*(n-h)>38. Since each
// nonempty group has at most 3 trits, that requires n>=20. The count
// pass can skip h for shorter rows.
func benefit(n, h int) bool {
	return n >= 20 && n-h >= 13
}

func pack(a []int8, m int, optimal bool) (*Plan, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	var total, savedBytes, gain int
	table := false
	for i := range m {
		n, p, h := count(a[128*i:128*i+128], optimal)
		if n < 0 {
			return nil, ErrTrit
		}
		if n+p <= 30 {
			total += 2 + n + p
			if optimal && benefit(n+p, h) {
				savedBytes += n + p - h - 2
				gain += 3*(n+p-h) - 38
			}
		} else {
			table = true
			total += min(32, 4+h)
		}
	}
	promote := gain > 0 && (table || gain >= 870)
	if promote {
		total -= savedBytes
		table = true
	}
	data := make([]byte, total)
	if !put(data, a, m, promote) {
		return nil, ErrShape
	}
	return &Plan{data: data, m: m, table: table}, nil
}

func put(data []byte, a []int8, m int, promote bool) bool {
	lo, hi := 0, len(data)
	for i := range m {
		row := a[128*i : 128*i+128]
		n, p, h := count(row, promote)
		if n < 0 {
			return false
		}
		if n+p <= 30 && !(promote && benefit(n+p, h)) {
			if hi-lo < 2+n+p {
				return false
			}
			// Both displacements skip 3-instruction groups. A negative
			// list runs first, then a positive list, each in column order.
			neg, pos := hi-1, hi-2-n
			data[neg] = byte(160 + 3*(30-n))
			data[pos] = byte(3 * (30 - p))
			for j, v := range row {
				if v < 0 {
					neg--
					data[neg] = byte(j)
				}
				if v > 0 {
					pos--
					data[pos] = byte(j)
				}
			}
			hi = pos
		} else if h <= 28 {
			if hi-lo < 4+h {
				return false
			}
			for g := range 4 {
				hi--
				head := hi
				var control byte
				for side := range 2 {
					end := hi
					for j := range 2 {
						x, y, z := keys(row[g*32+side*16+j*8:])
						off := byte(128 * j)
						if x != 0 {
							hi--
							data[hi] = off + 2*x
						}
						if y != 0 {
							hi--
							data[hi] = off + 2*(28+y)
						}
						if z != 0 {
							hi--
							data[hi] = off + 2*(28+z)
						}
					}
					control |= byte(6-(end-hi)) << (4 * side)
				}
				if g == 0 {
					control += 8
				}
				data[head] = control
			}
		} else {
			if hi-lo < 32 {
				return false
			}
			// The high byte of the first word is 0..3 or 112..143.
			// Put the remaining seven words at the aligned low cursor.
			hi -= 4
			for j := range 16 {
				x, y, z := keys(row[8*j:])
				word := uint16(28-x) | uint16(y)<<5 | uint16(z)<<10
				if j < 2 {
					binary.LittleEndian.PutUint16(data[hi+2*j:], word)
				} else {
					binary.LittleEndian.PutUint16(data[lo:], word)
					lo += 2
				}
			}
		}
	}
	return lo == hi
}

func (p *Plan) Stats() Stats {
	var s Stats
	hi := len(p.data)
	for range p.m {
		hi--
		tag := int(p.data[hi])
		switch {
		case tag >= 160:
			n := 30 - (tag-160)/3
			hi -= n + 1
			k := 30 - int(p.data[hi])/3
			hi -= k
			s.Short++
			s.ShortTerms += n + k
		case tag >= 8 && tag <= 110:
			tag -= 8
			for j := range 4 {
				if j != 0 {
					hi--
					tag = int(p.data[hi])
				}
				h := 12 - (tag & 15) - (tag >> 4)
				hi -= h
				s.PartialTerms += h
			}
			s.Partial++
		default:
			hi -= 3
			s.Dense++
		}
	}
	return s
}

// Cost counts A32 instruction positions for one multiplication, excluding
// the caller and packing. Stats are recomputed without retaining an index.
func (p *Plan) Cost() (right, scan int) {
	s := p.Stats()
	if p.table {
		right = 870
	}
	scan = 8 + 10*s.Short + 3*s.ShortTerms + 48*s.Partial + 3*s.PartialTerms + 183*s.Dense
	return
}

// Mul1 overwrites m outputs. b has 128 signed bytes and may begin on an odd
// address. w has at least WorkLen1() uint32 words. All ranges are disjoint.
func (p *Plan) Mul1(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || p.m > 4096 || len(p.data) < 2*p.m || len(p.data) > 32*p.m ||
		len(dst) != p.m || len(b) != 128 || len(w) < p.WorkLen1() {
		return ErrShape
	}
	if !native(p, dst, b, w) {
		mulGo(p, dst, b, w)
	}
	return nil
}

func buildGo(w []uint32, b []int8) {
	for j := range 16 {
		group := w[32*j : 32*j+32]
		for k := range 2 {
			x := int32(b[8*j+3*k])
			y := int32(b[8*j+3*k+1])
			z := int32(b[8*j+3*k+2])
			for n, v := range [14]int32{0, x, y, x + y, x - y, z, z + x, z - x, z + y, z - y, z + x + y, z - x - y, z + x - y, z - x + y} {
				group[14*k+n] = uint32(uint16(v)) | uint32(uint16(-v))<<16
			}
		}
		x, y := int32(b[8*j+6]), int32(b[8*j+7])
		for n, v := range [4]int32{x, y, x + y, x - y} {
			group[28+n] = uint32(uint16(v)) | uint32(uint16(-v))<<16
		}
	}
}

func get(w []uint32, index int) int32 {
	return int32(int16(w[index>>1] >> ((index & 1) * 16)))
}

func mulGo(p *Plan, dst []int32, b []int8, w []uint32) {
	if p.table {
		buildGo(w, b)
	}
	lo, hi := 0, len(p.data)
	for i := range dst {
		hi--
		tag := int(p.data[hi])
		var sum int32
		switch {
		case tag >= 160:
			for range 30 - (tag-160)/3 {
				hi--
				sum -= int32(b[p.data[hi]])
			}
			hi--
			for range 30 - int(p.data[hi])/3 {
				hi--
				sum += int32(b[p.data[hi]])
			}
		case tag >= 8 && tag <= 110:
			tag -= 8
			for k := range 4 {
				if k != 0 {
					hi--
					tag = int(p.data[hi])
				}
				for j := range 2 {
					for range 6 - ((tag >> (j * 4)) & 15) {
						hi--
						sum += get(w, 128*(2*k+j)+int(p.data[hi]>>1))
					}
				}
			}
		default:
			hi -= 3
			for g := range 16 {
				at := lo
				if g < 2 {
					at = hi + 2*g
				} else {
					lo += 2
				}
				x := int(binary.LittleEndian.Uint16(p.data[at:]))
				base := 64*g + 28
				sum += get(w, base-(x&31)) + get(w, base+((x>>5)&31)) + get(w, base+(x>>10))
			}
		}
		dst[i] = sum
	}
	if lo != hi {
		panic("tritfew: cursor mismatch")
	}
}
