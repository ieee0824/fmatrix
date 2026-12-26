//go:build !armprobe || rivalprobe

package indexpanel

func foldAdd(w []uint32, dst, a, b int) {
	for j := range 2 {
		x, y := w[2*a+j], w[2*b+j]
		w[2*dst+j] = uint32(uint16(x)+uint16(y)) | uint32(uint16(x>>16)+uint16(y>>16))<<16
	}
}

func (p *Fold) fill(w []uint32, b []int8, native bool) {
	var l foldLayout
	l.init(p.reads, false)
	for i := range l.n {
		r := &l.block[i]
		if native {
			subsetBlock(&w[2*r.base], &b[4*r.start], r.width)
			continue
		}
		base := r.base
		w[2*base], w[2*base+1] = 0, 0
		for j := range r.width {
			v := 4 * (r.start + j)
			id := base + (1 << j)
			for h := range 2 {
				w[2*id+h] = uint32(uint16(int16(b[v+2*h]))) | uint32(uint16(int16(b[v+2*h+1])))<<16
			}
			for m := 1; m < 1<<j; m++ {
				foldAdd(w, id+m, base+m, id)
			}
		}
	}
	if p.reads == 0 {
		return
	}
	for i := range l.n {
		r := &l.block[i]
		next := l.block[(i+p.reads)%l.n].base
		id := r.base + (1 << r.width)
		if native {
			subsetEnds(&w[2*id], &w[2*r.base], &w[2*next], r.width, r.k)
			continue
		}
		for a := 1; a < r.k; a++ {
			for j := 0; j < 1<<(a-1); j++ {
				head := (2*j + 1) << (r.width - a)
				for tail := 1; tail < 1<<(r.k-a); tail++ {
					foldAdd(w, id, r.base+head, next+tail)
					id++
				}
			}
		}
	}
}

func (p *Fold) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.codes) == 0 || len(dst) != 4*(len(p.codes)/p.stride) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	p.fill(work, b, native)
	q := p.reads
	if native {
		var desc *uint64
		if len(p.desc) != 0 {
			desc = &p.desc[0]
		}
		if p.stride == 3 {
			q = 6
		}
		foldRows(&dst[0], &p.codes[0], &work[0], desc, len(dst)/4, q)
		return nil
	}
	if q == 0 {
		q = 4
	}
	for i := 0; i < len(p.codes); i += p.stride {
		ids := p.ranks(p.codes[i:])
		var sum [4]int32
		for _, id := range ids[:q] {
			for j := range 4 {
				sum[j] += int32(int16(work[2*id+j/2] >> (16 * (j & 1))))
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
	return nil
}
