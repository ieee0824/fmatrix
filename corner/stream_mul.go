package corner

// A maximal block on one side cannot change an opposite prefix. Walk
// the block backwards and apply only the last update of each owner.
// Epochs are distinct across sides, so equal times within this block
// work both for de-duplication and for the strict recency comparison.
func wordBlock(z []uint32, w []WordSlot, run []streamEvent, epoch, head, first, lists int) {
	for i := len(run) - 1; i >= 0; i-- {
		e := &run[i]
		id := first + int(e.tag&^continued)
		x := &w[id]
		if x.at == epoch {
			continue
		}
		if x.value|x.moment != 0 {
			list := all
			if x.value == 0 {
				list = live
			}
			base, at, v, neg := x.offset, x.at, x.value, -x.moment
			j := w[head^1].next[list]
			if nativeVisits {
				if w[j].at > at {
					wordRun(&z[base], &w[0], j, list, at, v, neg)
				}
			} else {
				for ; w[j].at > at; j = w[j].next[list] {
					y := &w[j]
					pos := base + y.offset
					z[pos] = z[pos] + v*y.moment + neg*y.value
				}
			}
		}
		wordMove(w, epoch, head, lists, &wordChange{id, e.value, e.moment})
	}
}

// Mul overwrites dst with the exact row-major product. It merges the
// two immutable input streams as it goes. Neither input is modified.
// Work may have arbitrary contents. Callers can share a plan using
// distinct work and output buffers.
func (p StreamPlan) Mul(dst []int64, work []WordSlot) error {
	if p.left == nil || p.right == nil || !fits(len(dst), p.left.owners, p.right.owners) ||
		len(work) < p.WorkLen() {
		return ErrShape
	}
	if p.lists == 0 {
		clear(dst)
		return nil
	}
	m, n := p.left.owners, p.right.owners
	z := upperWords(dst)
	mergeStreams(z, work[:p.WorkLen()], p.left.events, p.right.events, m, n, p.lists)
	if nativeVisits {
		liftRuns(dst, z, n, p.bias)
	} else {
		lift(dst, z, n, p.bias)
	}
	return nil
}

func mergeStreams(z []uint32, w []WordSlot, a, b []streamEvent, m, n, lists int) {
	clear(z)
	if len(a) == 0 || len(b) == 0 {
		return
	}
	initWords(w, m, n)
	for epoch := 1; len(a)|len(b) != 0; epoch++ {
		if len(b) == 0 || len(a) != 0 && leftFirst(a[0], b[0]) {
			stop := len(a)
			if len(b) > 0 {
				stop = 1
				for stop < len(a) && leftFirst(a[stop], b[0]) {
					stop++
				}
			}
			wordBlock(z, w, a[:stop], epoch, 0, 2, lists)
			a = a[stop:]
		} else {
			stop := len(b)
			if len(a) > 0 {
				stop = 1
				for stop < len(b) && !leftFirst(a[0], b[stop]) {
					stop++
				}
			}
			wordBlock(z, w, b[:stop], epoch, 1, 2+m, lists)
			b = b[stop:]
		}
	}
}
