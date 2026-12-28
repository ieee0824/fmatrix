//go:build !armprobe || (fiveprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// TritFive stores twenty-five five-trit symbols and one three-trit symbol
// per row. The small plan scans one symbol per pass, the other two.
type TritFive struct {
	data  []byte
	m     int
	banks int
}

func (p *TritFive) Bytes() int        { return len(p.data) }
func (p *TritFive) BackingBytes() int { return cap(p.data) }
func (p *TritFive) WorkLen4() int     { return 2 * 243 * p.banks }

// Index by (a+1)*9+(b+1)*3+(c+1), or (d+1)*3+e+1. The outer two
// digits select a reflected copy of the first three digits.
var fiveRank3 = [...]byte{12, 11, 10, 17, 18, 19, 24, 23, 22, 13, 14, 9, 16, 15, 20, 25, 26, 21, 2, 1, 8, 3, 0, 7, 4, 5, 6}
var fiveRank2 = [...]byte{4, 5, 6, 3, 0, 7, 2, 1, 8}

func fiveTriple(x *[3]int8) (byte, bool) {
	a, b, c := byte(x[0]+1), byte(x[1]+1), byte(x[2]+1)
	if a > 2 || b > 2 || c > 2 {
		return 0, false
	}
	return fiveRank3[9*a+3*b+c], true
}

func fiveLabel(x *[5]int8) (byte, bool) {
	lo, ok := fiveTriple((*[3]int8)(x[:3]))
	d, e := byte(x[3]+1), byte(x[4]+1)
	if !ok || d > 2 || e > 2 {
		return 0, false
	}
	hi := fiveRank2[3*d+e]
	if hi&1 != 0 {
		lo = 26 - lo
	}
	return 27*hi + lo, true
}

// PackTritFive writes full eight-row chunks, then the tails of the
// same passes. Each pass has a contiguous aligned span in the first
// section. Its remainder may start at any byte for one bank or at an
// even byte for two. The final pass occupies the rest in row order.
func PackTritFive(a []int8, m, k int, small bool) (*TritFive, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m {
		return nil, ErrShape
	}
	banks := 2
	if small {
		banks = 1
	}
	p := &TritFive{data: make([]byte, 26*m), m: m, banks: banks}
	last, bulk := 26-banks, m&^7
	for i := range m {
		row := a[128*i : 128*i+128]
		at, step := i*banks, bulk*banks
		if i >= bulk {
			at, step = last*bulk+(i-bulk)*banks, (m-bulk)*banks
		}
		for j := 0; j < last; j += banks {
			x, ok := fiveLabel((*[5]int8)(row[5*j:]))
			if !ok {
				return nil, ErrShape
			}
			p.data[at] = x
			if banks == 2 {
				y, ok := fiveLabel((*[5]int8)(row[5*j+5:]))
				if !ok {
					return nil, ErrShape
				}
				p.data[at+1] = y
			}
			at += step
		}
		at = last*m + i*banks
		if banks == 2 {
			x, ok := fiveLabel((*[5]int8)(row[120:125]))
			if !ok {
				return nil, ErrShape
			}
			p.data[at] = x
			at++
		}
		z, ok := fiveTriple((*[3]int8)(row[125:]))
		if !ok {
			return nil, ErrShape
		}
		p.data[at] = z
	}
	return p, nil
}

func (p *TritFive) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeFive(dst, b, w) {
		p.fiveGo(dst, b, w)
	}
	return nil
}

// The oracle makes each three-trit and two-trit sum independently of
// the assembly's incremental walk. Each lane is always in [-640,640].
func fiveScale(x uint64, digit int) uint64 {
	if digit == 0 {
		return tritMinus(x)
	}
	if digit == 2 {
		return x
	}
	return 0
}

func fiveTable(w []uint32, b []int8, group int) {
	off := 5 * group
	x, y, z := codeInput(b, off, false), codeInput(b, off+1, false), codeInput(b, off+2, false)
	var d, e uint64
	if group != 25 {
		d, e = codeInput(b, off+3, false), codeInput(b, off+4, false)
	}
	for q, j := range fiveRank3 {
		value := roundAdd(roundAdd(fiveScale(x, q/9), fiveScale(y, q/3%3), false), fiveScale(z, q%3), false)
		if group == 25 {
			putRoundEntry(w, int(j), value)
			continue
		}
		for r, h := range fiveRank2 {
			t := roundAdd(fiveScale(d, r/3), fiveScale(e, r%3), false)
			at := int(j)
			if h&1 != 0 {
				at = 26 - at
			}
			putRoundEntry(w, 27*int(h)+at, roundAdd(value, t, false))
		}
	}
}

func (p *TritFive) fiveGo(dst []int32, b []int8, w []uint32) {
	g, m := p.banks, p.m
	last, bulk := 26-g, m&^7
	prev := dst[2*m:]
	for start := 0; start <= last; start += g {
		for j := range g {
			fiveTable(w[486*j:], b, start+j)
		}
		for i := range m {
			at := start*bulk + g*i
			if start == last {
				at = start*m + g*i
			} else if i >= bulk {
				at = last*bulk + start*(m-bulk) + g*(i-bulk)
			}
			sum := roundEntry(w, int(p.data[at]))
			if g == 2 {
				sum = roundAdd(sum, roundEntry(w, 243+int(p.data[at+1])), false)
			}
			if start != 0 {
				old := uint64(uint32(prev[2*i])) | uint64(uint32(prev[2*i+1]))<<32
				sum = roundAdd(sum, old, false)
			}
			if start == last {
				// Read before writing: 4*(i+1) <= 2*m+2*(i+1).
				projectStore(dst[4*i:], sum)
			} else {
				prev[2*i], prev[2*i+1] = int32(sum), int32(sum>>32)
			}
		}
	}
}
