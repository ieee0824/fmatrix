package main

// Drop a forest only in the search for a smallest counterexample.
// Replacing a red count a by a-delta shifts every relevant target count
// down by delta. This preserves the net bridge flow and hence leaves
// costs outside that forest unchanged. A surplus of blue vertices is
// removed afterwards, keeping all cycle vertices.
func (p *problem) shrink(k key, x branch, floor int) bool {
	r := p.target.red
	for delta := 1; delta <= min(k.red, r-floor); delta++ {
		small := key{k.red - delta, max(0, k.blue-2*delta)}
		for _, y := range p.forests[small] {
			ok := true
			for i, c := range y.f[:min(len(y.f), r-delta+1)] {
				if c+2*delta > x.f[i+delta] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
	}
	return false
}

type extKey struct {
	k      key
	length int
}

// Lower envelope for an unknown complementary arc. Ignore movement
// between its cycle vertices and use their combined forest of branches.
// For each colouring count, the adversary can allocate targets to this
// forest, choosing its worst target with that count. The uniform cycle
// potential is accounted for separately. It always extends the partial
// potentials when both end differences are <=1.
func (p *problem) envelope(k key, count int) []int {
	f := make([]int, min(p.target.red, k.size())+1)
	for j := range f {
		f[j] = 1 << 28
	}
	for c := max(0, count-k.blue); c <= min(count, k.red); c++ {
		a, b := k.red-c, k.blue-count+c
		for z := range f {
			score := 0
			for t := max(0, z-count); t <= min(z, a+b); t++ {
				// Gains and losses. All forest vertices have a parent.
				low := min(t, b) + max(0, a-t)
				// The forest inequality A. Regardless of its internal
				// structure F(t) >= a+t-1 up to blue-red+1.
				if t <= b-a+1 {
					low = max(low, a+t-1)
				}
				if t == 0 || a == 0 || t > a && t <= b-a {
					low = max(low, a+t)
				}
				score = max(score, low)
			}
			f[z] = min(f[z], score)
		}
	}
	return f
}

func (p *problem) possible(k key, x path, extent int, cache map[extKey][]int) bool {
	rest := p.target.sub(k)
	count := extent - x.length
	if count < 0 || count > rest.size() || rest.size() > count*x.largest {
		return false
	}
	if count == 0 {
		return rest.size() == 0
	}
	index := extKey{rest, count}
	lower := cache[index]
	if lower == nil {
		lower = p.envelope(rest, count)
		cache[index] = lower
	}
	r := p.target.red
	for i, f := range x.scores {
		h := height(i)
		if abs(h) > 2 {
			continue
		}
		for t := max(0, r-rest.size()); t < len(f); t++ {
			// Choose the best constant height on the remaining arc.
			delta := k.red - t
			bonus := max(max(-1, h-1)*delta, min(1, h+1)*delta)
			if f[t]+bonus+lower[r-t] > p.threshold {
				return false
			}
		}
	}
	return true
}

// The shortest path DP in frontier.go remains the unpruned control.
// At a fixed circumference, only paths of equal length are compared.
func (p *problem) limited(extent, floor int) (path, int) {
	if extent < 3 || floor < 0 || floor != 0 && (extent > 2*floor || p.target.blue != 2*p.target.red) {
		panic("invalid finite reduction")
	}
	p.forests = map[key][]branch{{}: {{[]int{0}, ""}}}
	p.blocks = map[key][]branch{}
	p.paths = map[key][]path{}
	n, r := p.target.size(), p.target.red
	cache := map[extKey][]int{}
	type nextBlock struct {
		k key
		b branch
	}
	var blocks []nextBlock
	for size := 1; size <= n-extent+1; size++ {
		for a := max(0, size-p.target.blue); a <= min(size, r); a++ {
			k := key{a, size - a}
			p.prepare(k)
			if floor != 0 {
				dst := p.forests[k][:0]
				for _, x := range p.forests[k] {
					if !p.shrink(k, x, floor) {
						dst = append(dst, x)
					}
				}
				p.forests[k] = dst
			}
			for _, b := range p.blocks[k] {
				x := path{[][]int{b.f}, 1, size, b.how}
				if p.possible(k, x, extent, cache) {
					p.put(k, x)
				}
				// Check each potential continuation in isolation without
				// imposing the rotation bound of a genuine first block.
				x.largest = n
				if p.possible(k, x, extent, cache) {
					blocks = append(blocks, nextBlock{k, b})
				}
			}
		}
	}
	for depth := 1; depth < extent; depth++ {
		prev := p.paths
		p.paths = map[key][]path{}
		for size := 1; size <= n-extent+depth; size++ {
			for a := max(0, size-p.target.blue); a <= min(size, r); a++ {
				k := key{a, size - a}
				rem := p.target.sub(k)
				for _, x := range prev[k] {
					if depth+1 == extent {
						if rem.size() > x.largest {
							continue
						}
						for _, b := range p.blocks[rem] {
							y, ok := p.extend(p.target, x, rem, b)
							if ok {
								steps := max(y.scores[0][r], y.scores[1][r], y.scores[2][r])
								if steps <= p.threshold {
									return y, steps
								}
							}
						}
						continue
					}
					for _, candidate := range blocks {
						u, b := candidate.k, candidate.b
						if u.size() > min(x.largest, rem.size()-(extent-depth-1)) {
							break
						}
						if u.red > rem.red || u.blue > rem.blue || rem.size()-u.size() > x.largest*(extent-depth-1) {
							continue
						}
						dst := key{k.red + u.red, k.blue + u.blue}
						y, ok := p.extend(dst, x, u, b)
						if ok && p.possible(dst, y, extent, cache) {
							reach := extent - depth
							y.scores = y.scores[:min(len(y.scores), 2*reach+1)]
							p.put(dst, y)
						}
					}
				}
			}
		}
	}
	return path{}, -1
}
