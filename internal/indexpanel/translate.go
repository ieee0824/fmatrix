//go:build !armprobe || translateprobe

package indexpanel

import "math/bits"

// TranslatePlan specifies an exact product of an m-by-k binary matrix
// with a signed byte matrix of four columns. Source rows are complete
// before they are read. Input and output shapes are supplied externally.
type TranslatePlan struct {
	m, k int
	code []byte
}

// PackTranslated stores the instruction stream only. The caller may
// reuse or discard a immediately. Row order and all-zero rows survive.
func PackTranslated(a []int8, m, k int, mode TranslateMode) (*TranslatePlan, error) {
	if mode < TranslateLiteral || mode > TranslatePrefix {
		return nil, ErrShape
	}
	x, err := shiftRows(a, m, k)
	if err != nil {
		return nil, err
	}
	choice, price := shiftParse(x, mode)
	return shiftEncode(x, k, choice, price.size), nil
}

func shiftRows(a []int8, m, k int) ([]shiftMask, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(a) != m*k {
		return nil, ErrShape
	}
	x := make([]shiftMask, m)
	for i := range x {
		var v shiftMask
		for j, y := range a[i*k : (i+1)*k] {
			if uint8(y) > 1 {
				return nil, ErrShape
			}
			v[j>>6] |= uint64(y) << (j & 63)
		}
		x[i] = v
	}
	return x, nil
}

func shiftEncode(x []shiftMask, k int, choice []shiftMatch, size int) *TranslatePlan {
	return shiftEncodeOrdered(x, k, choice, size, false)
}

// A compact path stores one choice per block. For a literal the
// unused from field then counts additional consecutive literals.
// A dynamic program stores a successor for every possible start.
func shiftEncodeOrdered(x []shiftMask, k int, choice []shiftMatch, size int, compact bool) *TranslatePlan {
	m := len(x)
	stream := make([]byte, 0, size)
	for t, j := 0, 0; t < m; j++ {
		idx := t
		if compact {
			idx = j
		}
		c := choice[idx]
		advance, lists := int(c.length), shiftStep(c.flags)
		if compact && c.length == 1 {
			advance += int(c.from)
			lists = advance
		}
		if c.length > 1 {
			stream = append(stream, shiftTag+c.flags, byte(c.from), byte(c.from>>8), byte(c.length), byte(c.length>>8))
		}
		for j := 0; j < lists; j++ {
			v := x[t+j]
			z := v
			if c.flags&(shiftRaw<<j) != 0 {
				z = shiftXor(v, x[int(c.from)+j*shiftDir(c.flags)])
			}
			stream = append(stream, byte(shiftWeight(z)))
			for u, y := range z {
				for y != 0 {
					i := bits.TrailingZeros64(y)
					id := byte(64*u + i)
					if v[u]>>i&1 == 0 {
						id |= 128
					}
					stream = append(stream, id)
					y &= y - 1
				}
			}
		}
		t += advance
	}
	if len(stream) != size {
		panic("translation size")
	}
	return &TranslatePlan{m, k, stream}
}

func (p *TranslatePlan) Bytes() int    { return len(p.code) }
func (p *TranslatePlan) WorkLen4() int { return 0 }

// TranslateStats describes the actual stream. Adds counts four-lane
// additions or subtractions, including the first addition to zero.
// Each use reads one already produced result, including anchor rows.
type TranslateStats struct {
	Records, Literals, Reversed, Subtracted, Pairs, Raw, Adds, Reads, Longest int
}

func (p *TranslatePlan) Stats() TranslateStats {
	var s TranslateStats
	for code := p.code; len(code) > 0; {
		s.Records++
		var f byte
		if code[0] >= shiftTag {
			f = code[0] - shiftTag
			n := int(code[3]) | int(code[4])<<8
			s.Adds += n
			s.Reads += n
			s.Longest = max(s.Longest, n)
			if f&shiftReverse != 0 {
				s.Reversed++
			}
			if f&shiftSubtract != 0 {
				s.Subtracted++
			}
			if f&shiftTwo != 0 {
				s.Pairs++
			}
			code = code[5:]
		} else {
			s.Literals++
			s.Longest = max(s.Longest, 1)
		}
		for j := 0; j < shiftStep(f); j++ {
			if f&(shiftRaw<<j) != 0 {
				s.Raw++
			}
			s.Adds += int(code[0])
			code = code[1+int(code[0]):]
		}
	}
	return s
}

type shiftVec [4]int32

func shiftRead(code []byte, b []int8) (shiftVec, []byte) {
	var v shiftVec
	for _, id := range code[1 : 1+int(code[0])] {
		r := b[4*int(id&127):][:4]
		if id&128 == 0 {
			v[0] += int32(r[0])
			v[1] += int32(r[1])
			v[2] += int32(r[2])
			v[3] += int32(r[3])
		} else {
			v[0] -= int32(r[0])
			v[1] -= int32(r[1])
			v[2] -= int32(r[2])
			v[3] -= int32(r[3])
		}
	}
	return v, code[1+int(code[0]):]
}

func (p *TranslatePlan) portable(dst []int32, b []int8) {
	var v [2]shiftVec
	t := 0
	for code := p.code; len(code) > 0; {
		if code[0] < shiftTag {
			v[0], code = shiftRead(code, b)
			*(*shiftVec)(dst[4*t:]) = v[0]
			t++
			continue
		}
		f := code[0] - shiftTag
		src := int(code[1]) | int(code[2])<<8
		length := int(code[3]) | int(code[4])<<8
		code = code[5:]
		inc, step := shiftDir(f), shiftStep(f)
		for j := 0; j < step; j++ {
			v[j], code = shiftRead(code, b)
		}
		for i := 0; i < length; i++ {
			j := i & (step - 1)
			ref := (*shiftVec)(dst[4*(src+i*inc):])
			out := (*shiftVec)(dst[4*(t+i):])
			if i < step && f&(shiftRaw<<j) == 0 {
				*out = v[j]
				if f&shiftSubtract != 0 {
					for u := range v[j] {
						v[j][u] += ref[u]
					}
				} else {
					for u := range v[j] {
						v[j][u] -= ref[u]
					}
				}
			} else if f&shiftSubtract != 0 {
				for u := range v[j] {
					out[u] = v[j][u] - ref[u]
				}
			} else {
				for u := range v[j] {
					out[u] = v[j][u] + ref[u]
				}
			}
		}
		t += length
	}
}

// Mul4 includes every right-dependent operation. The output must not
// overlap b. All arithmetic is signed and fits in int32.
func (p *TranslatePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.code) == 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	if !p.nativeTranslate(dst, b) {
		p.portable(dst, b)
	}
	return nil
}
func (p *TranslatePlan) MulGo4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.code) == 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	p.portable(dst, b)
	return nil
}
