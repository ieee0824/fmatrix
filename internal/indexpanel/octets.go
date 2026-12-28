//go:build !armprobe || (octetprobe && twinsprobe && rotorprobe)

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

// Eight binary bytes occupy one byte after the multiply. For the low
// four inputs the relevant product bits are at 24+8*i-7*j. Only i==j
// contributes above bit 23 and below bit 32. The next four inputs
// start four positions later. None of these 32 terms collide, even
// below bit 24. Retain the original bytes for validation.
func octetGo(dst, in []byte, rotate bool) uint32 {
	var check uint32
	for i := range dst {
		x, y := binary.LittleEndian.Uint32(in), binary.LittleEndian.Uint32(in[4:])
		check |= x | y
		v := byte((x | y<<4) * 0x01020408 >> 24)
		if rotate && i&1 == 0 {
			v = -v
		}
		dst[i] = v
		in = in[8:]
	}
	return check
}

// packOctets preserves row order and LSB-first bit order. rotate negates
// the first byte in every pair for the signed 8-bit rotor. Fall back to
// Go on unaligned input and the last partial word.
func packOctets(a []int8, m, k int, rotate, native bool) ([]byte, error) {
	if k < 8 || k > 128 || k%8 != 0 || m <= 0 || m > len(a)/k || len(a) != m*k || (rotate && k%16 != 0) {
		return nil, ErrShape
	}
	src := unsafe.Slice((*byte)(unsafe.Pointer(&a[0])), len(a))
	dst := make([]byte, len(src)/8)
	var check uint32
	n := 0
	if native {
		n, check = octetPrefix(dst, src, rotate)
	}
	check |= octetGo(dst[n:], src[8*n:], rotate)
	if check&0xfefefefe != 0 {
		return nil, ErrShape
	}
	return dst, nil
}

// PackWordTwins changes only preparation. Reuse the original plan and
// execution code so that setup and repeated multiplication stay separable.
func PackWordTwins(a []int8, m, k, width int, native bool) (*TwinPlan, error) {
	if k != 128 || (width != 4 && width != 8) {
		return nil, ErrShape
	}
	rows, err := packOctets(a, m, k, false, native)
	if err != nil {
		return nil, err
	}
	return &TwinPlan{m: m, full: &BinaryLUT{m: m, k: k, width: width, rows: rows}}, nil
}

func PackWordRotor(a []int8, m, k int) (*RotorPlan, error) {
	if k != 128 {
		return nil, ErrShape
	}
	rows, err := packOctets(a, m, k, true, true)
	if err != nil {
		return nil, err
	}
	return &RotorPlan{m: m, width: 8, groups: 16, stride: 16, mode: RotorShared, code: rows}, nil
}
