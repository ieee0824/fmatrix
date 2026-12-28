package tritfew

import (
	"encoding/binary"
	"unsafe"

	"fmatrix/internal/tritone"
)

// Eight low bits, one per byte, select t + 256*h. A row has at most
// 128 nonzero entries, so adding sixteen entries never carries into h.
// Constant initialization also works in the standalone probe.
var guardCounts = [...]uint16{
	0x0000, 0x0101, 0x0101, 0x0102, 0x0101, 0x0102, 0x0102, 0x0103, 0x0101, 0x0202, 0x0202, 0x0203, 0x0202, 0x0203, 0x0203, 0x0204,
	0x0101, 0x0202, 0x0202, 0x0203, 0x0202, 0x0203, 0x0203, 0x0204, 0x0102, 0x0203, 0x0203, 0x0204, 0x0203, 0x0204, 0x0204, 0x0205,
	0x0101, 0x0202, 0x0202, 0x0203, 0x0202, 0x0203, 0x0203, 0x0204, 0x0102, 0x0203, 0x0203, 0x0204, 0x0203, 0x0204, 0x0204, 0x0205,
	0x0102, 0x0203, 0x0203, 0x0204, 0x0203, 0x0204, 0x0204, 0x0205, 0x0103, 0x0204, 0x0204, 0x0205, 0x0204, 0x0205, 0x0205, 0x0206,
	0x0101, 0x0202, 0x0202, 0x0203, 0x0202, 0x0203, 0x0203, 0x0204, 0x0202, 0x0303, 0x0303, 0x0304, 0x0303, 0x0304, 0x0304, 0x0305,
	0x0202, 0x0303, 0x0303, 0x0304, 0x0303, 0x0304, 0x0304, 0x0305, 0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306,
	0x0202, 0x0303, 0x0303, 0x0304, 0x0303, 0x0304, 0x0304, 0x0305, 0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306,
	0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306, 0x0204, 0x0305, 0x0305, 0x0306, 0x0305, 0x0306, 0x0306, 0x0307,
	0x0101, 0x0202, 0x0202, 0x0203, 0x0202, 0x0203, 0x0203, 0x0204, 0x0202, 0x0303, 0x0303, 0x0304, 0x0303, 0x0304, 0x0304, 0x0305,
	0x0202, 0x0303, 0x0303, 0x0304, 0x0303, 0x0304, 0x0304, 0x0305, 0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306,
	0x0202, 0x0303, 0x0303, 0x0304, 0x0303, 0x0304, 0x0304, 0x0305, 0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306,
	0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306, 0x0204, 0x0305, 0x0305, 0x0306, 0x0305, 0x0306, 0x0306, 0x0307,
	0x0102, 0x0203, 0x0203, 0x0204, 0x0203, 0x0204, 0x0204, 0x0205, 0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306,
	0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306, 0x0204, 0x0305, 0x0305, 0x0306, 0x0305, 0x0306, 0x0306, 0x0307,
	0x0203, 0x0304, 0x0304, 0x0305, 0x0304, 0x0305, 0x0305, 0x0306, 0x0204, 0x0305, 0x0305, 0x0306, 0x0305, 0x0306, 0x0306, 0x0307,
	0x0204, 0x0305, 0x0305, 0x0306, 0x0305, 0x0306, 0x0306, 0x0307, 0x0205, 0x0306, 0x0306, 0x0307, 0x0306, 0x0307, 0x0307, 0x0308,
}

const guardBlock = 128

// Project a word pair to its eight low bits. After masking, a byte is at
// most 17, and 17*(1+2+4+8) is 255, so no carry crosses a byte boundary.
func guardKey(x, y uint32) byte {
	const one = 0x01010101
	return byte(((x&one | (y&one)<<4) * 0x01020408) >> 24)
}

// Count only occupancy. A malformed byte is indistinguishable from 0 or
// 1 here but cannot affect an address or escape validation in the packer.
func guardCountGo(dst []uint16, a []int8) {
	b := unsafe.Slice((*byte)(unsafe.Pointer(&a[0])), len(a))
	for i := range dst {
		r := (*[128]byte)(b[i*128:])
		var sum uint16
		for j := 0; j < 128; j += 8 {
			x := binary.LittleEndian.Uint32(r[j : j+4])
			y := binary.LittleEndian.Uint32(r[j+4 : j+8])
			sum += guardCounts[guardKey(x, y)]
		}
		dst[i] = sum
	}
}

// guardEstimate may stop once the remaining all-zero completion cannot
// change the winner. Only the strictly losing case can stop early.
func guardEstimate(a []int8, m int) (score, int, bool) {
	return countEstimate(a, m, true)
}

func countEstimate(a []int8, m int, stop bool) (s score, seen int, fixed bool) {
	var rows [guardBlock]uint16
	// Remaining headroom when uninspected rows cost 10 each. A row
	// costs at most 183, so x/173+1 is the earliest possible stop.
	x := 156*m - 2
	for seen < m {
		n := min(guardBlock, m-seen)
		if stop && x < 173*n {
			n = x/173 + 1
		}
		guardCount(rows[:n], a[128*seen:128*(seen+n)])
		seen += n
		for _, entry := range rows[:n] {
			t, h := int(entry&255), int(entry>>8)
			switch {
			case t <= 30:
				s.shortBytes += 2 + t
				s.rows += 10 + 3*t
				if t-h >= 13 {
					s.gain += 3*(t-h) - 38
					s.savedBytes += t - h - 2
				}
			case h <= 28:
				s.table = true
				s.shortBytes += 4 + h
				s.rows += 48 + 3*h
			default:
				s.table = true
				s.shortBytes += 32
				s.rows += 183
			}
		}
		x = 166*m - 2 - (s.rows - s.gain) - 10*(m-seen)
		// The bound cannot be crossed without a mandatory table:
		// direct rows alone cost at most 100 per row.
		if stop && x < 0 {
			return s, seen, true
		}
	}
	return s, seen, x < 0
}

// Guard chooses exactly the same reader as Choose, including ties.
// Occupancy is counted in blocks. The selected packer checks all bytes,
// including those beyond the last examined block.
func Guard(a []int8, m int) (Reader, error) {
	return chooseCount(a, m, true)
}

// Census keeps Guard's parallel counting kernel and scoring, but always
// reads all rows in full blocks. It isolates the effect of stopping early.
func Census(a []int8, m int) (Reader, error) {
	return chooseCount(a, m, false)
}

func chooseCount(a []int8, m int, stop bool) (Reader, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	s, _, fixed := countEstimate(a, m, stop)
	promote := s.gain > 0 && (s.table || s.gain >= 870)
	size := s.shortBytes
	if promote {
		size -= s.savedBytes
	}
	// The binary-only one reader can only help when all rows are
	// dense. Those panels already satisfy the strict fixed test above.
	if fixed || (s.table && s.rows-s.gain == 166*m-2 && size == 32*m) {
		p, err := tritone.Pack(a, m)
		if err != nil {
			return nil, ErrTrit
		}
		return p, nil
	}
	data := make([]byte, size)
	if !put(data, a, m, promote) {
		return nil, ErrTrit
	}
	return &Plan{data: data, m: m, table: s.table || promote}, nil
}
