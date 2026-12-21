package main

import (
	"flag"
	"fmt"
	"math"
)

var packOutput = flag.Bool("pack-output", false, "request reversible result compression in streamed mul (app v20+), saving FP32 files as usual")

// Decode directly into the reassembly buffer. No rounding is needed for
// a signed coefficient of up to 24 bits times a normal power of two.
func decodeResult(dst, part []byte, id uint32, start int) error {
	if len(dst) == 0 || len(dst)%4 != 0 || len(part) < 16 || word(part, 0) != id ||
		word(part, 1) != uint32(start) || int(word(part, 2)) != len(dst) {
		return fmt.Errorf("unexpected packed result header at %d", start)
	}
	data := part[16:]
	mode := word(part, 3)
	if mode == 0 && len(data) == len(dst) {
		copy(dst, data)
		return nil
	}
	if mode != 1 || len(data) >= len(dst) {
		return fmt.Errorf("bad packed result type or size")
	}
	for len(dst) > 0 {
		n := min(256, len(dst)/4)
		if len(data) < 2 {
			return fmt.Errorf("missing result record")
		}
		w, e := int(data[0]), data[1]
		data = data[2:]
		if w > 4 || len(data) < w*n {
			return fmt.Errorf("truncated or unsupported result record")
		}
		switch w {
		case 0, 4:
			if e != 0 {
				return fmt.Errorf("unexpected result exponent")
			}
			if w == 0 {
				clear(dst[:4*n])
			} else {
				copy(dst[:4*n], data)
			}
		default:
			if e == 0 || e == 255 {
				return fmt.Errorf("invalid result exponent")
			}
			scale := math.Float32frombits(uint32(e) << 23)
			for j := range n {
				i := w * j
				v := uint32(data[i])
				if w > 1 {
					v |= uint32(data[i+1]) << 8
				}
				if w > 2 {
					v |= uint32(data[i+2]) << 16
				}
				shift := uint(32 - w*8)
				q := int32(v<<shift) >> shift
				u := math.Float32bits(float32(q) * scale)
				if u&0x7f800000 == 0x7f800000 {
					return fmt.Errorf("result coefficient overflow")
				}
				le.PutUint32(dst[4*j:], u)
			}
		}
		dst = dst[4*n:]
		data = data[w*n:]
	}
	if len(data) != 0 {
		return fmt.Errorf("trailing bytes in packed result")
	}
	return nil
}
