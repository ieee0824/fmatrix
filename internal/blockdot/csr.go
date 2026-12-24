package blockdot

import "math"

const csrWidth = 1 << 16

// CSR retains a sign-extended 16-bit value under the unsigned column
// index in one word. Large rows use one cumulative end per 65536 columns.
type CSR struct {
	m, k        int
	ends, items []uint32
}

func (a *CSR) Bytes() int    { return 4 * (len(a.ends) + len(a.items)) }
func (a *CSR) Nonzeros() int { return len(a.items) }

// PackCSR consumes arbitrary signed bytes and retains no reference to src.
func PackCSR(src []int8, m, k int) (*CSR, error) {
	return packCSRShift(src, m, k, rawCSRShift)
}

func packCSRShift(src []int8, m, k int, shift uint) (*CSR, error) {
	width := 1 << (32 - shift)
	if m <= 0 || k <= 0 || k > math.MaxInt32/(128*128) || len(src)/k != m || len(src)%k != 0 ||
		width <= 0 || width > csrWidth || uint64(len(src)) > math.MaxUint32 || m > (math.MaxInt/4)/(k+1+(k-1)/width) {
		return nil, ErrShape
	}
	g := 1 + (k-1)/width
	a := &CSR{m: m, k: k, ends: make([]uint32, m*g)}
	a.items = make([]uint32, countNonzero(src))
	pos := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j := range g {
			part := row[j*width : min(k, (j+1)*width)]
			if pos < len(a.items) {
				pos += emitCSR(a.items[pos:], part, shift)
			}
			a.ends[i*g+j] = uint32(pos)
		}
	}
	return a, nil
}

func scalarNonzero(src []int8) int {
	n := 0
	for _, v := range src {
		if v != 0 {
			n++
		}
	}
	return n
}

func scalarEmit(dst []uint32, src []int8, origin int, shift uint) int {
	n := 0
	for j, v := range src {
		if v != 0 {
			dst[n] = uint32(uint16(int16(v))) | uint32(j+origin)<<shift
			n++
		}
	}
	return n
}

func (a *CSR) Mul(dst []int32, x []int8) error {
	if a == nil || a.k == 0 || len(dst) != a.m || len(x) != a.k {
		return ErrShape
	}
	if len(a.items) == 0 {
		clear(dst)
		return nil
	}
	lo := 0
	if a.k <= csrWidth {
		for i, v := range a.ends {
			hi := int(v)
			dst[i] = csrRow(a.items[lo:hi], x)
			lo = hi
		}
		return nil
	}
	for i := range dst {
		next, end := int(a.ends[i*2]), int(a.ends[i*2+1])
		dst[i] = csrRow(a.items[lo:next], x[:csrWidth]) + csrRow(a.items[next:end], x[csrWidth:])
		lo = end
	}
	return nil
}

func scalarCSR(row []uint32, x []int8) int32 {
	var sum int32
	for _, v := range row {
		sum += int32(int16(v)) * int32(x[v>>16])
	}
	return sum
}
