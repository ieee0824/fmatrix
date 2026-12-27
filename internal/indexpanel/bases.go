//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && basesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// BasesMode uses eight adjacent 16-column dictionaries, without requiring
// an empty mask even if all 256 codes occur in every dictionary.
type BasesMode byte

const (
	BasesApart   BasesMode = iota // split every origin into two slots
	BasesOffset                   // split just one, absorb constants there
	BasesLane256                  // first two tables alternate, next two abut
	BasesLaneFit                  // smallest uniform power of two
)

const basesHead = 8 + 8*2

type BasesPlan struct {
	m    int
	data []byte
}

// PackBases requires at most 256 observed words per adjacent 16 columns.
// A caller with denser projections can retain the original eight-column plan.
func PackBases(a []int8, m, k int, mode BasesMode) (*BasesPlan, error) {
	if k != 128 || mode > BasesLaneFit {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	ranks := make([]byte, m*8)
	var d stripCodes
	if !d.rank(src.rows, ranks, m, 8) {
		return nil, ErrShape
	}
	var arms [8]int
	width, end := 1, basesHead+8*m
	for i := range 8 {
		arms[i] = d.counts[i] - 1
		width = max(width, 1<<bits.Len(uint(arms[i])))
		end += 2 * d.counts[i]
	}
	order := hingeOrder{}
	if mode >= BasesLane256 {
		if mode == BasesLane256 {
			width = 256
		}
		for i := range 8 {
			order.ids[i] = i
		}
		order.pitch, order.words = 2*width, 8*width
	} else {
		order = hingeChoose(arms[:], HingeFit)
		order.words++
		if mode == BasesApart {
			order.words += 3
		}
	}
	data := make([]byte, end)
	data[0], data[1] = byte(mode), byte(order.base)
	binary.LittleEndian.PutUint16(data[2:], uint16(order.pitch))
	binary.LittleEndian.PutUint16(data[4:], uint16(order.words))
	at := basesHead + 8*m
	for j, g := range order.ids[:8] {
		pos := 8 + 2*j
		n := d.counts[g]
		data[pos], data[pos+1] = byte(g), byte(n-1)
		negative := mode < BasesLane256 && j%2 == 0
		for i := range n {
			r := i
			if negative {
				r = (i + 1) % n
			} // distance zero is the last physical entry
			binary.LittleEndian.PutUint16(data[at:], d.masks[g][r])
			at += 2
		}
		for i := range m {
			x := int(ranks[8*i+g])
			if negative && x > 0 {
				x = n - x
			}
			if mode >= BasesLane256 && (j%4 == 0 || j%4 == 3) {
				x = width - 1 - x
			}
			data[basesHead+8*i+j] = byte(x)
		}
	}
	return &BasesPlan{m, data}, nil
}

func (p *BasesPlan) Bytes() int    { return len(p.data) }
func (p *BasesPlan) Pitch() int    { return int(binary.LittleEndian.Uint16(p.data[2:])) }
func (p *BasesPlan) WorkLen4() int { return 128 + 2*int(binary.LittleEndian.Uint16(p.data[4:])) }

// layout maps physical dictionary order (not the stored row code)
// to an arithmetic progression in units of eight-byte table entries.
func (p *BasesPlan) layout(j, q int) (int, int) {
	mode, pitch := BasesMode(p.data[0]), p.Pitch()
	if mode >= BasesLane256 {
		at := (j / 2) * pitch
		switch j % 4 {
		case 0:
			return at + 1, 2
		case 1:
			return at, 2
		case 2:
			return at, 1
		default:
			return at + pitch/2, 1
		}
	}
	center := int(p.data[1]) + (j/2)*pitch
	if mode == BasesApart {
		center += (j + 1) / 2
	} else if j > 0 {
		center++
	}
	if j%2 == 0 {
		center -= q - 1
	}
	return center, 1
}

func basesValue(tmp []uint32, keys []byte) uint64 {
	a, b := int(keys[0]), int(keys[1])
	x := roundAdd(roundEntry(tmp, a&15), roundEntry(tmp, 16+(a>>4)), false)
	y := roundAdd(roundEntry(tmp, 32+(b&15)), roundEntry(tmp, 48+(b>>4)), false)
	return roundAdd(x, y, false)
}

// For dictionaries 2..7 subtract the pivot. Fold all six pivots into
// dictionary 0. Each full key uses precisely one of the first sixteen
// partial sums, so shifting only those sixteen values suffices.
func basesBias(tmp []uint32, keys []byte, j int, carry *uint64) uint64 {
	if j == 0 {
		return *carry
	}
	at := 0
	if j%2 == 0 {
		at = len(keys) - 2
	}
	v := basesValue(tmp, keys[at:])
	*carry = roundAdd(*carry, v, false)
	return roundAdd(^v, 0x0001000100010001, false)
}

func (p *BasesPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeBases(dst, b, w) {
		return nil
	}
	mode, pitch := BasesMode(p.data[0]), p.Pitch()
	tmp, table := w[:128], w[128:]
	var carry uint64
	at := len(p.data)
	for j := 7; j >= 0; j-- {
		pos := 8 + 2*j
		g, q := int(p.data[pos]), 1+int(p.data[pos+1])
		at -= 2 * q
		keys := p.data[at : at+2*q]
		for h := range 4 {
			var x [4]uint64
			for l := range 4 {
				x[l] = codeInput(b, 16*g+4*h+l, false)
			}
			roundBlockGo(tmp[32*h:], 0, x[:], false)
		}
		if mode == BasesOffset && j != 1 {
			bias := basesBias(tmp, keys, j, &carry)
			for k := range 16 {
				putRoundEntry(tmp, k, roundAdd(roundEntry(tmp, k), bias, false))
			}
		}
		start, stride := p.layout(j, q)
		for k := range q {
			putRoundEntry(table, start+k*stride, basesValue(tmp, keys[2*k:]))
		}
	}
	for i := range p.m {
		var sum uint64
		for j, code := range p.data[basesHead+i*8 : basesHead+(i+1)*8] {
			k := int(code)
			var addr int
			if mode >= BasesLane256 {
				addr = j / 2 * pitch
				switch j % 4 {
				case 0:
					addr += pitch - 1 - 2*k
				case 1:
					addr += 2 * k
				case 2:
					addr += k
				case 3:
					addr += pitch - 1 - k
				}
			} else {
				addr = int(p.data[1]) + j/2*pitch
				if mode == BasesApart {
					addr += (j + 1) / 2
				} else if j > 0 {
					addr++
				}
				if j%2 == 0 {
					addr -= k
				} else {
					addr += k
				}
			}
			sum = roundAdd(sum, roundEntry(table, addr), false)
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
