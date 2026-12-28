package booklut

// Lexicographic (16*T+45*D, 2*T+4*D). No carry between the fields:
// T<=4096*128, D<=127*512 even without a root budget. An extra 1 is carried from the
// empty suffix to reserve 0 for "unreachable".
func (e *interval) price() uint64 {
	t, d := uint64(e.terms), uint64(e.adds)
	return (16*t+45*d)<<21 | (2*t + 4*d)
}

type front struct {
	score [capacity + 1]uint64
	roots [capacity + 1]uint16
	n     int
}

// Only the next eight frontiers participate in a recurrence. One byte per
// suffix and live root count suffices to replay any retained partition.
func (w *Workspace) partition(limit int, guard *restriction) {
	var pre, post [cols + 1]int
	for at := 1; at <= cols; at++ {
		pre[at], post[cols-at] = capacity+1, capacity+1
		for size := 1; size <= min(at, width); size++ {
			pre[at] = min(pre[at], pre[at-size]+int(w.win[at-size].part[size].roots))
			post[cols-at] = min(post[cols-at], post[cols-at+size]+int(w.win[cols-at].part[size].roots))
		}
	}
	empty := &w.frontier[cols%9]
	empty.n, empty.roots[0], empty.score[0] = 1, 0, 1
	for i := cols - 1; i >= 0; i-- {
		f, path := &w.frontier[i%9], &w.choice[i]
		f.n = 0
		if guard != nil && guard.usable[i] == 0 {
			continue
		}
		clear(f.score[:limit+1])
		clear(path[:])
		capHere := limit - pre[i]
		for size := 1; size <= min(width, cols-i); size++ {
			part := &w.win[i].part[size]
			if int(part.roots) > limit {
				break
			}
			if part.dominated || guard != nil && guard.usable[i]&(1<<(size-1)) == 0 {
				continue
			}
			r, j := int(part.roots), i+size
			if r+post[j] > capHere {
				w.stats.Infeasible++
				continue
			}
			suffix := &w.frontier[j%9]
			base := part.price()
			for _, s := range suffix.roots[:suffix.n] {
				n := r + int(s)
				if n > capHere {
					break
				}
				w.stats.Candidates++
				v := base + suffix.score[s]
				if guard != nil && guard.cost(v-1, n) > guard.ceiling[i] {
					continue
				}
				if f.score[n] == 0 || v < f.score[n] {
					f.score[n] = v
					path[n] = byte(size)
				}
			}
		}
		best := ^uint64(0)
		for n, v := range f.score[:capHere+1] {
			if v == 0 {
				continue
			}
			if v >= best {
				path[n] = 0
				continue
			}
			best = v
			f.roots[f.n] = uint16(n)
			f.n++
		}
		w.stats.Frontier += f.n
	}
}
