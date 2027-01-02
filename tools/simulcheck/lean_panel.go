package main

// Adjacent expanded rows are a pair (P, Q) derived from the same
// five-trit byte. A cut may split the pair. Direct tail rows sit
// after all pairs. No transpose or padding is necessary.
func (p *leanPlan) panel(dst []float32, tab *leanTable, begin, rows, at, d int) {
	stop := begin + rows
	end := min(stop, 2*p.groups)
	if begin < end && begin%2 != 0 {
		for j, z := range p.left[(begin/2)*p.k+at:][:d] {
			dst[j] = tab.xy[z][1]
		}
		begin++
		dst = dst[d:]
	}
	for ; begin+1 < end; begin += 2 {
		x, y := dst[:d], dst[d:][:d]
		for j, z := range p.left[(begin/2)*p.k+at:][:d] {
			v := tab.xy[z]
			x[j], y[j] = v[0], v[1]
		}
		dst = dst[2*d:]
	}
	if begin < end {
		for j, z := range p.left[(begin/2)*p.k+at:][:d] {
			dst[j] = tab.xy[z][0]
		}
		begin++
		dst = dst[d:]
	}
	for ; begin < stop; begin++ {
		readRoomPanel(dst[:d], p.left, (begin+3*p.groups)*p.k+at)
		dst = dst[d:]
	}
}

func (p *leanPlan) fix(b *leanSource, group int, out []float32, good []int32) (retries int) {
	for col, ok := range good {
		if ok != 0 {
			continue
		}
		var sum int64
		j, r := col/5, col%5
		for i, a := range p.left[group*p.k:][:p.k] {
			sum += p.repair.lookup[a] * int64(tritTable[b.at(i*(p.n/5)+j)][r])
		}
		v := p.repair.restore(sum)
		for i, z := range v {
			out[i*p.n+col] = float32(z)
		}
		retries++
	}
	return
}
