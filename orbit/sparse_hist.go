package orbit

// Heavy-heavy pairs can afford a direct group scan. A heavy-light
// pair makes at most two changes per light term to a precomputed
// frequency table. All comparisons use full words, including zero.
type sparseHistogram struct {
	keys   []uint64
	hits   []int32
	levels []int32 // levels[f] = number of distinct keys of frequency f
}

func (s *sparseGraph) heavyGain(p, q *sparsePart) (int, int) {
	if p.ref >= 0 {
		p, q = q, p
	}
	w := s.w
	a := int(p.group)
	rows := w.rows[w.ends[a]:w.ends[a+1]]
	total := int(p.count) + int(q.count)
	if q.ref < 0 {
		_, dp := w.mode(rows, int(p.col), int(q.col), 1)
		if w.opt.NoSigns {
			return total - dp, 0
		}
		_, dm := w.mode(rows, int(p.col), int(q.col), -1)
		return total - dp, total - dm
	}
	size := len(rows)
	if w.opt.Objective == Arithmetic {
		size++
	}
	light := s.terms[q.ref : q.ref+q.count]
	if 2*total <= size {
		// Even in this heavy-light pair, zero is a mode.
		pos, neg := 0, 0
		for _, t := range light {
			x := s.value(t.row, p)
			if x == 0 {
				continue
			}
			y := s.value(t.row, q)
			pos++
			neg++
			if x == y {
				pos++
			}
			if -x == y {
				neg++
			}
		}
		return pos, neg
	}
	if p.ref == -1 {
		p.ref = -2 - int32(len(s.hist))
		s.hist = append(s.hist, s.makeHistogram(p, rows, size))
	}
	h := &s.hist[-2-p.ref]
	// Changing direction preserves the mode count. Work with
	// heavy - sign*light regardless of the orientation of the edge.
	base := total - size
	pos := base + s.changedMode(h, p, q, light, 1)
	if w.opt.NoSigns {
		return pos, 0
	}
	return pos, base + s.changedMode(h, p, q, light, -1)
}

func (s *sparseGraph) makeHistogram(p *sparsePart, rows []int, size int) sparseHistogram {
	w := s.w
	ids := w.modeIDs[:size]
	for i, base := range rows {
		w.keys[i] = uint64(w.at(base, int(p.col)) - p.center)
	}
	if size > len(rows) {
		w.keys[len(rows)] = uint64(-p.center)
	}
	for i := range ids {
		ids[i] = i
	}
	w.sort(ids)
	// Zero is a mode after centering. Even a group of many equal
	// values can use a short dictionary when the distinct count is low.
	h := sparseHistogram{levels: make([]int32, size-int(p.count)+1)}
	for a := 0; a < size; {
		key := w.keys[ids[a]]
		b := a + 1
		for b < size && w.keys[ids[b]] == key {
			b++
		}
		h.keys = append(h.keys, key)
		h.hits = append(h.hits, int32(b-a))
		h.levels[b-a]++
		a = b
	}
	return h
}

func (h *sparseHistogram) count(key uint64) int {
	lo, hi := 0, len(h.keys)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if h.keys[mid] < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(h.keys) && h.keys[lo] == key {
		return int(h.hits[lo])
	}
	return 0
}

// Compute the largest frequency without copying the heavy table.
// A modified key is counted by its updated frequency and temporarily
// removed from its old level. The highest occupied level that remains
// represents an untouched key. Since the old maximum can lose at most
// k observations, the downward scan makes at most k+1 probes.
func (s *sparseGraph) changedMode(h *sparseHistogram, p, q *sparsePart, light []sparseTerm, sign int64) int {
	w := s.w
	k := len(light)
	// The light side has at most a quarter of the group's rows.
	// The existing scratch therefore fits both the old and new keys.
	ids := w.modeIDs[:2*k]
	for i, t := range light {
		x, y := s.value(t.row, p), s.value(t.row, q)
		w.keys[i] = uint64(x)
		w.keys[k+i] = uint64(x - sign*y)
		ids[i], ids[k+i] = i, k+i
	}
	w.sort(ids)
	restore := w.tmp[:0]
	best := 0
	for a := 0; a < len(ids); {
		key := w.keys[ids[a]]
		b, delta := a, 0
		for b < len(ids) && w.keys[ids[b]] == key {
			if ids[b] < k {
				delta--
			} else {
				delta++
			}
			b++
		}
		if delta != 0 {
			old := h.count(key)
			if old > 0 {
				h.levels[old]--
				restore = append(restore, old)
			}
			best = max(best, old+delta)
		}
		a = b
	}
	for freq := len(h.levels) - 1; freq > best; freq-- {
		if h.levels[freq] != 0 {
			best = freq
			break
		}
	}
	for _, freq := range restore {
		h.levels[freq]++
	}
	return best
}
