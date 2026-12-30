package orbit

import "math/bits"

// Stable byte radix on 64-bit keys. Skip identical digits. Tiny
// lists have a constant bound on the insertion-sort inner loop.
func (w *compiler) sort(ids []int) {
	if len(ids) < 2 {
		return
	}
	if len(ids) <= 20 {
		for i := 1; i < len(ids); i++ {
			id := ids[i]
			j := i
			for j > 0 && w.keys[ids[j-1]] > w.keys[id] {
				ids[j] = ids[j-1]
				j--
			}
			ids[j] = id
		}
		return
	}
	first := w.keys[ids[0]]
	var mask uint64
	sorted := true
	for j, id := range ids {
		mask |= first ^ w.keys[id]
		if j > 0 && w.keys[ids[j-1]] > w.keys[id] {
			sorted = false
		}
	}
	if sorted {
		return
	}
	src, dst := ids, w.tmp[:len(ids)]
	for mask != 0 {
		shift := uint(bits.TrailingZeros64(mask) &^ 7)
		mask &^= uint64(255) << shift
		var start [256]int
		for _, j := range src {
			start[byte(w.keys[j]>>shift)]++
		}
		sum := 0
		for j, n := range start {
			start[j] = sum
			sum += n
		}
		for _, id := range src {
			digit := byte(w.keys[id] >> shift)
			dst[start[digit]] = id
			start[digit]++
		}
		src, dst = dst, src
	}
	if &src[0] != &ids[0] {
		copy(ids, src)
	}
}

func (w *compiler) at(base, col int) int64 {
	if col == 0 || base >= len(w.a) {
		return 0
	}
	return w.a[base+col-1]
}

// Maximize agreements for one fixed sign and one offset group.
// Verify a majority in linear time before falling back to a stable
// mode count. Every equality compares full wrapping words.
func (w *compiler) mode(rows []int, u, v int, sign int64) (int64, int) {
	// One artificial zero observation charges a unit for a
	// nonzero shift. It needs no entry in the retained matrix.
	count := len(rows)
	if w.opt.Objective == Arithmetic {
		count++
	}
	var candidate uint64
	votes := 0
	for i, base := range rows {
		k := uint64(w.at(base, v) - sign*w.at(base, u))
		w.keys[i] = k
		if votes == 0 {
			candidate = k
			votes = 1
		} else if k == candidate {
			votes++
		} else {
			votes--
		}
	}
	if count > len(rows) {
		w.keys[len(rows)] = 0
		if votes == 0 {
			candidate = 0
			votes = 1
		} else if candidate == 0 {
			votes++
		} else {
			votes--
		}
	}
	if votes == count {
		return int64(candidate), 0
	}
	if votes > 0 {
		hits := 0
		for _, k := range w.keys[:count] {
			if k == candidate {
				hits++
			}
		}
		if 2*hits > count {
			return int64(candidate), count - hits
		}
	}
	ids := w.modeIDs[:count]
	for j := range ids {
		ids[j] = j
	}
	w.sort(ids)
	most := 0
	for a := 0; a < len(ids); {
		b := a + 1
		k := w.keys[ids[a]]
		for b < len(ids) && w.keys[ids[b]] == k {
			b++
		}
		if b-a > most {
			most = b - a
			candidate = k
		}
		a = b
	}
	return int64(candidate), count - most
}

// Cost of A_v = sign*A_u + offsets + residual. With no groups
// the offset is zero throughout. The sign must agree across groups.
func (w *compiler) loss(u, v int, sign int64, offsets []int64) int {
	if w.unit {
		return w.unitLoss(u, v, sign, offsets)
	}
	count := 0
	if w.g == 0 {
		for j := 0; j < len(w.a); j += w.n {
			if w.at(j, v) != sign*w.at(j, u) {
				count++
			}
		}
		return count
	}
	for g := range w.g {
		c, miss := w.mode(w.rows[w.ends[g]:w.ends[g+1]], u, v, sign)
		if offsets != nil {
			offsets[g] = c
		}
		count += miss
	}
	return count
}

func (w *compiler) fit(u, v int) (int64, int) {
	best := w.loss(u, v, 1, nil)
	if best > 0 && !w.opt.NoSigns && u != 0 && v != 0 {
		if q := w.loss(u, v, -1, nil); q < best {
			return -1, q
		}
	}
	return 1, best
}
