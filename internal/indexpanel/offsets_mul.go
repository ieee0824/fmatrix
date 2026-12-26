//go:build !armprobe || offsetprobe

package indexpanel

// Explicit alternate implementations are kept for the portable
// path. Native paths use the same builders as the descriptor plan.
func ordinary(w []uint32, b []int8, base, x, width int, native bool) {
	if native {
		subsetBlock(&w[2*base], &b[4*x], width)
		return
	}
	w[2*base], w[2*base+1] = 0, 0
	for j := range width {
		v := 4 * (x + j)
		id := base + (1 << j)
		for h := range 2 {
			w[2*id+h] = uint32(uint16(int16(b[v+2*h]))) | uint32(uint16(int16(b[v+2*h+1])))<<16
		}
		for m := 1; m < 1<<j; m++ {
			foldAdd(w, id+m, base+m, id)
		}
	}
}

func outerSums(w []uint32, id, headBase, tailBase, width, k int, native bool) {
	if native {
		subsetEnds(&w[2*id], &w[2*headBase], &w[2*tailBase], width, k)
		return
	}
	for a := 1; a < k; a++ {
		for j := 0; j < 1<<(a-1); j++ {
			head := (2*j + 1) << (width - a)
			for tail := 1; tail < 1<<(k-a); tail++ {
				foldAdd(w, id, headBase+head, tailBase+tail)
				id++
			}
		}
	}
}

func (p *Offsets) fill(w []uint32, b []int8, native bool) {
	if p.mode >= Rank5 {
		for i := range 14 {
			ordinary(w, b, rank5Base(i), 128*i/14, rank5Width(i), native)
		}
		for i := range 14 {
			outerSums(w, rank5Ends(i), rank5Base(i), rank5Base((i+3)%14), rank5Width(i), rank5K(i), native)
		}
		return
	}
	// Materialize only blocks crossing the end. The source may be
	// unaligned in Go. The native ARMv6 path needs word alignment.
	var ext struct {
		b [4 * 28]int8
		_ uint32
	}
	copy(ext.b[:12], b[500:])
	copy(ext.b[12:104], b[:92])
	// The extra 2 positions supply unused tail sums in the width-5
	// builder. Those eight temporary entries count toward workspace.
	if p.mode == Stride5 {
		copy(ext.b[104:], b[92:100])
	}
	switch p.mode {
	case Stride7:
		for i := range 18 {
			ordinary(w, b, 148*i, 7*i, 7, native)
		}
		for i := 18; i < 21; i++ {
			ordinary(w, ext.b[:], 148*i, 7*i-125, 7, native)
		}
		ordinary(w, ext.b[:], 148*21, 22, 4, native)
		for i := range 18 {
			base := (i+3)*148 + 128
			if native {
				copyUpper(&w[2*base], &w[2*(i*148+8)])
			} else {
				for j := range 15 {
					src := 2 * (i*148 + 8*(j+1))
					w[2*(base+j)], w[2*(base+j)+1] = w[src], w[src+1]
				}
			}
			outerSums(w, base+15, 148*i, 148*(i+4), 7, 3, native)
		}
	case Stride9:
		for i := range 14 {
			ordinary(w, b, 641*i, 9*i, 9, native)
		}
		ordinary(w, ext.b[:], 641*14, 1, 9, native)
		ordinary(w, ext.b[:], 641*15, 10, 9, native)
		ordinary(w, ext.b[:], 641*16, 19, 7, native)
		for i := range 14 {
			outerSums(w, 641*i+512, 641*i, 641*(i+3), 9, 6, native)
		}
	case Stride5:
		for i := range 25 {
			ordinary(w, b, 49*i, 5*i, 5, native)
		}
		for i := 25; i <= 29; i++ {
			ordinary(w, ext.b[:], 49*i, 5*i-125, 5, native)
		}
		ordinary(w, ext.b[:], 1453, 25, 3, native)
		for i := range 25 {
			outerSums(w, 49*i+32, 49*i, 49*(i+5), 5, 4, native)
		}
		outerSums(w, 49*25+32, 49*25, 1453, 5, 4, native)
	}
}

func (p *Offsets) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.Bytes() == 0 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	m := len(p.words)
	if p.mode >= Rank5 {
		m = len(p.codes) / (5 + int(p.mode-Rank5))
	}
	if len(dst) != 4*m {
		return ErrShape
	}
	native := quotaNative(b, w)
	p.fill(w, b, native)
	if native {
		if p.mode >= Rank5 {
			rankRows(&dst[0], &p.codes[0], &w[0], m, p.mode == Rank5Pad)
		} else {
			strideRows(&dst[0], &p.words[0], &w[0], m, p.mode)
		}
		return nil
	}
	for i := range m {
		ids, n := p.ranks(i)
		var sum [4]int32
		for _, v := range ids[:n] {
			for j := range 4 {
				sum[j] += int32(int16(w[2*v+j/2] >> (16 * (j & 1))))
			}
		}
		copy(dst[4*i:], sum[:])
	}
	return nil
}
