//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe)

package indexpanel

import (
	"math/bits"
	"unsafe"
)

// Read a whole 32-bit word, rejecting every bit outside the low bit
// of each byte. In descending column order, append indices to the low
// end of a base-256 accumulator. A leading one counts the terms, even
// when one of the column indices itself is zero.
func words23(dst []byte, a []int8, m int) bool {
	var marker uint32 = 1
	swap := *(*byte)(unsafe.Pointer(&marker)) == 0
	for i := 0; i < m; i++ {
		w := (*[32]uint32)(unsafe.Pointer(&a[i*128]))
		v := uint32(1)
		for j := 31; j >= 0; j-- {
			x := w[j]
			if x == 0 {
				continue
			}
			if x&^uint32(0x01010101) != 0 {
				return false
			}
			if swap {
				x = bits.ReverseBytes32(x)
			}
			for x != 0 {
				if v >= 1<<24 {
					return false
				}
				b := 31 - bits.LeadingZeros32(x)
				v = v<<8 | uint32(4*j+b/8)
				x &^= uint32(1) << uint(b)
			}
		}
		if v < 1<<16 {
			return false
		}
		c := byte(v >> 16)
		if v < 1<<24 {
			c = 0
		}
		dst[i*3], dst[i*3+1], dst[i*3+2] = byte(v), byte(v>>8), c
	}
	return true
}

// ReadStage23 deposits three canonical bytes per row, including zero
// for the absent third term. Both buffers must be disjoint. The third
// index of a sorted triple is at least two. Unaligned inputs are valid.
func ReadStage23(dst []byte, a []int8, registers bool) error {
	m := len(a) / 128
	if m < 1 || len(a)%128 != 0 || len(dst) != 3*m {
		return ErrShape
	}
	if uintptr(unsafe.Pointer(&a[0]))&3 != 0 {
		for i := range m {
			r, ok := read23(a[i*128 : i*128+128])
			if !ok {
				return ErrShape
			}
			copy(dst[3*i:], r[:])
		}
		return nil
	}
	ok := false
	if registers {
		ok = reg23(dst, a, m)
	} else {
		ok = words23(dst, a, m)
	}
	if !ok {
		return ErrShape
	}
	return nil
}

// PackStage23Into uses the same capacity and record layout as
// PackSwitch23Into, but extracts positions directly from set bits.
func PackStage23Into(storage []byte, a []int8, m, k int, mode Switch23Mode, registers bool) (Switch23Plan, error) {
	need := Switch23Capacity(m)
	if k != 128 || need == 0 || len(a) != 128*m || len(storage) < need || mode > Switch23DP512 {
		return Switch23Plan{}, ErrShape
	}
	out := storage[:need]
	raw := out[need-3*m:]
	if err := ReadStage23(raw, a, registers); err != nil {
		return Switch23Plan{}, err
	}
	return finishSwitch23(out, raw, m, mode), nil
}

func PackStagePred23(a []int8, m, k int) (*Rows23Plan, error) {
	if k != 128 || m < 1 || len(a)%128 != 0 || len(a)/128 != m {
		return nil, ErrShape
	}
	p := &Rows23Plan{m: m, mode: Rows23Pred, width: 3, code: make([]byte, 3*m)}
	if err := ReadStage23(p.code, a, true); err != nil {
		return nil, err
	}
	return p, nil
}
