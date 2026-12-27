//go:build arm.6 && !purego && (!armprobe || translateprobe)

package indexpanel

//go:noescape
func translateRowsARM(dst, src *int32, delta *shiftVec, count, readStride, writeStride, minus int)

func (p *TranslatePlan) nativeTranslate(dst []int32, b []int8) bool {
	// For period two, visit the two residue classes consecutively.
	// Every parent lies before t, so these writes are independent.
	t := 0
	for code := p.code; len(code) != 0; {
		if code[0] < shiftTag {
			var sum shiftVec
			sum, code = shiftRead(code, b)
			*(*shiftVec)(dst[4*t:]) = sum
			t++
			continue
		}
		f := code[0] - shiftTag
		ref := int(code[1]) | int(code[2])<<8
		length := int(code[3]) | int(code[4])<<8
		code = code[5:]
		inc, step := shiftDir(f), shiftStep(f)
		for j := 0; j < step; j++ {
			var d shiftVec
			d, code = shiftRead(code, b)
			s := ref + j*inc
			out := t + j
			n := (length + step - 1 - j) / step
			if f&(shiftRaw<<j) == 0 {
				*(*shiftVec)(dst[4*out:]) = d
				y := (*shiftVec)(dst[4*s:])
				if f&shiftSubtract == 0 {
					for i := range d {
						d[i] -= y[i]
					}
				} else {
					for i := range d {
						d[i] += y[i]
					}
				}
				s += step * inc
				out += step
				n--
			}
			if n > 0 {
				translateRowsARM(&dst[4*out], &dst[4*s], &d, n, 16*inc*step, 16*step, int(f&1))
			}
		}
		t += length
	}
	return true
}
