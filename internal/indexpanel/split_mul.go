//go:build !armprobe || splitprobe

package indexpanel

func (q *splitLayout) fill(w []uint32, b []int8, native bool) {
	if native {
		tripleSingles(&w[2*q.single], &b[0])
		for g := range 7 {
			x, n := q.start[g], q.start[g+1]-q.start[g]
			quotaFill(&w[2*q.inner[g]], &b[4*x], &b[4*(x+1)], n-1, 1, 1)
			tripleBlock(&w[2*q.triples[g]], &w[2*q.inner[g]], &b[4*(x+2)], n)
			j := splitNext(g)
			quotaFill(&w[2*q.cross[g]], &b[4*x], &b[4*q.start[j]], q.start[j+1]-q.start[j], n, 0)
		}
		splitStrip(&w[2*splitYYX], &w[2*q.inner[1]], &b[4*33], 55, 10)
		splitStrip(&w[2*splitYXX], &w[2*q.inner[2]], &b[4*22], 45, 11)
		return
	}
	for i := range 128 {
		for j := range 2 {
			w[2*(q.single+i)+j] = uint32(uint16(int16(b[4*i+2*j]))) | uint32(uint16(int16(b[4*i+2*j+1])))<<16
		}
	}
	add := func(at, p, v int) {
		for j := range 2 {
			x := w[2*p+j]
			a := int16(x) + int16(b[4*v+2*j])
			c := int16(x>>16) + int16(b[4*v+2*j+1])
			w[2*at+j] = uint32(uint16(a)) | uint32(uint16(c))<<16
		}
	}
	for g := range 7 {
		x, y := q.start[g], q.start[g+1]
		j := splitNext(g)
		t := q.triples[g]
		for v := x; v < y; v++ {
			for u := x; u < v; u++ {
				add(int(q.pair(byte(u), byte(v))), q.single+u, v)
			}
			for a := q.start[j]; a < q.start[j+1]; a++ {
				add(int(q.pair(byte(v), byte(a))), q.single+v, a)
			}
			for i := range choose2(v - x) {
				add(t, q.inner[g]+i, v)
				t++
			}
		}
	}
	for y := 22; y < 33; y++ {
		for i := range 45 {
			add(splitYXX+(y-22)*45+i, q.inner[2]+i, y)
		}
	}
	for x := 33; x < 43; x++ {
		for i := range 55 {
			add(splitYYX+(x-33)*55+i, q.inner[1]+i, x)
		}
	}
}

func (p *Seven) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.Bytes() == 0 || len(dst) != 4*(len(p.codes)/11+len(p.words)/3) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	single := lineSingle
	old := Triples{words: p.words, reads: 7}
	if p.split {
		var q splitLayout
		q.init(!native)
		q.fill(work, b, native)
		single = splitSingle
	} else {
		old.fill(work, b, native)
	}
	if len(p.codes) == 0 {
		old.rows(dst, work, native)
		return nil
	}
	if native {
		sevenCompact(&dst[0], &p.codes[0], &work[0], len(p.codes)/11, single)
		return nil
	}
	for i := 0; i < len(p.codes); i += 11 {
		var sum [4]int32
		for _, id := range sevenRanks(p.codes[i:], uint32(single)) {
			for j := range 4 {
				sum[j] += int32(int16(work[2*int(id)+j/2] >> (16 * (j & 1))))
			}
		}
		copy(dst, sum[:])
		dst = dst[4:]
	}
	return nil
}
