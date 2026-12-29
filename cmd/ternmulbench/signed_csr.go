//go:build darwin || linux

package main

// A compact sparse baseline for the exact same ternary inputs.
// The 2*m half-rows alternate positive and negative coefficients;
// positions are increasing in each half. K <= 65408.
type signedCSR struct {
	offset []uint32
	column []uint16
}

func packSignedCSR(a []int8, m, k int) signedCSR {
	if k <= 0 || k > 65536 || m <= 0 || m > 4096 || len(a) != m*k {
		panic("sparse shape")
	}
	p := signedCSR{offset: make([]uint32, 2*m+1)}
	var plus, minus uint32
	for row := range m {
		plus, minus = 0, 0
		for _, v := range a[row*k : (row+1)*k] {
			switch v {
			case 0:
			case 1:
				plus++
			case -1:
				minus++
			default:
				panic("sparse trit")
			}
		}
		p.offset[2*row+1] = p.offset[2*row] + plus
		p.offset[2*row+2] = p.offset[2*row+1] + minus
	}
	p.column = make([]uint16, p.offset[2*m])
	for row := range m {
		pos, neg := p.offset[2*row], p.offset[2*row+1]
		for i, v := range a[row*k : (row+1)*k] {
			if v == 1 {
				p.column[pos] = uint16(i)
				pos++
			}
			if v == -1 {
				p.column[neg] = uint16(i)
				neg++
			}
		}
	}
	return p
}
func (p signedCSR) bytes() int { return 4*len(p.offset) + 2*len(p.column) }

func sparseOne(col []uint16, b []int8) int32 {
	var x, y int32
	for len(col) >= 4 {
		x += int32(b[col[0]]) + int32(b[col[1]])
		y += int32(b[col[2]]) + int32(b[col[3]])
		col = col[4:]
	}
	for _, c := range col {
		x += int32(b[c])
	}
	return x + y
}

func sparseTwo(col []uint16, b []int8) (x, y int32) {
	for len(col) >= 2 {
		i, j := 2*int(col[0]), 2*int(col[1])
		x += int32(b[i]) + int32(b[j])
		y += int32(b[i+1]) + int32(b[j+1])
		col = col[2:]
	}
	if len(col) == 1 {
		i := 2 * int(col[0])
		x += int32(b[i])
		y += int32(b[i+1])
	}
	return
}

func (p signedCSR) mul(dst []int32, b []int8, n int) {
	h := p.offset
	if n == 1 {
		for i := range dst {
			lo, mid, hi := h[2*i], h[2*i+1], h[2*i+2]
			dst[i] = sparseOne(p.column[lo:mid], b) - sparseOne(p.column[mid:hi], b)
		}
		return
	}
	for i := 0; i < len(dst); i += 2 {
		lo, mid, hi := h[i], h[i+1], h[i+2]
		x, y := sparseTwo(p.column[lo:mid], b)
		u, v := sparseTwo(p.column[mid:hi], b)
		dst[i], dst[i+1] = x-u, y-v
	}
}
