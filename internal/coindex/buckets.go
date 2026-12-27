package coindex

// BucketRule controls the stopping size and subset shortcuts. The three
// rules with shortcuts are exact even when projections are not independent.
type BucketRule uint8

const (
	BucketOne   BucketRule = iota // emit only singletons
	BucketThree                   // inclusion-exclusion up to size three
	BucketCutOne
	BucketCutThree
	BucketOrdered
)

type BucketStats struct {
	Split, Moved, Transforms       uint64
	Emitted                        [4]uint64
	Rejected, BySubset, ByEquality int
	States, Edges                  int
}

type span16 struct{ lo, hi uint16 }

type bucketSearch struct {
	wideCore
	log   BucketStats
	order [16]int
	stop  int
	cut   bool
	// Each source row occurs at most once in a live partition. A
	// descendant may permute a span but cannot move a row outside it.
	ids, link []uint16
	layers    [16][256]span16
	head      [256]uint16
}

// emit adds coefficients to the unprocessed low bits. Subtraction is
// modulo 65536. Only completed cardinalities (at most m) are compared.
func (s *bucketSearch) emit(base, d int, z span16) {
	lo, hi := int(z.lo), int(z.hi)
	k := hi - lo
	s.log.Emitted[k]++
	last := base + (1 << d) - 1
	s.cells[last] += uint16(k)
	if k == 1 {
		return
	}
	a, b := int(s.ids[lo])*s.n, int(s.ids[lo+1])*s.n
	if k == 2 {
		ab := base
		for j, col := range s.order[:d] {
			if s.rows[a+col] == s.rows[b+col] {
				ab |= 1 << j
			}
		}
		s.cells[ab]--
		return
	}
	c := int(s.ids[lo+2]) * s.n
	ab, ac, bc := base, base, base
	for j, col := range s.order[:d] {
		x, y, z := s.rows[a+col], s.rows[b+col], s.rows[c+col]
		if x == y {
			ab |= 1 << j
		}
		if x == z {
			ac |= 1 << j
		}
		if y == z {
			bc |= 1 << j
		}
	}
	s.cells[ab]--
	s.cells[ac]--
	s.cells[bc]--
	s.cells[ac&bc]++
}

// split uses at most two 16-bit row vectors, independent of the recursion
// depth. Head and link values are one-based so that zero is an empty list.
// Each not-yet-split parent contributes at least one key to the child.
func (s *bucketSearch) split(j, done int, areas []span16) ([]span16, bool) {
	col := s.order[j]
	dst := s.layers[j][:0]
	q := done + len(areas)
	if s.cut && q > 256 {
		return nil, false
	}
	var used [256]byte
	for _, p := range areas {
		lo, hi := int(p.lo), int(p.hi)
		count := 0
		for i, id := range s.ids[lo:hi] {
			v := s.rows[int(id)*s.n+col]
			prev := s.head[v]
			if prev == 0 {
				if count != 0 {
					q++
					if s.cut && q > 256 {
						clear(s.head[:])
						s.log.Split += uint64(i + 1)
						return nil, false
					}
				}
				used[count] = v
				count++
			}
			s.link[id] = prev
			s.head[v] = id + 1
		}
		s.log.Split += uint64(hi - lo)
		if q > 256 {
			for _, v := range used[:count] {
				s.head[v] = 0
			}
			continue
		}
		if count == 1 {
			s.head[used[0]] = 0
			dst = append(dst, p)
			continue
		}
		s.log.Moved += uint64(hi - lo)
		at := lo
		for _, v := range used[:count] {
			first := at
			for p := s.head[v]; p != 0; p = s.link[p-1] {
				s.ids[at] = p - 1
				at++
			}
			s.head[v] = 0
			dst = append(dst, span16{uint16(first), uint16(at)})
		}
	}
	return dst, q <= 256
}

func (s *bucketSearch) fail(start, width int) {
	for i := range s.cells[start : start+width] {
		s.cells[start+i] = 257
	}
	s.log.Rejected += width
}

// The left subtree is completed before any split on the current bit.
// Consequently all masks below start already hold their final values.
func (s *bucketSearch) visit(base, d, done int, areas []span16) {
	if d == 0 {
		s.cells[base] = uint16(done + len(areas))
		return
	}
	if len(areas) != 0 {
		live := areas[:0]
		for _, p := range areas {
			if int(p.hi-p.lo) <= s.stop {
				s.emit(base, d, p)
				done++
			} else {
				live = append(live, p)
			}
		}
		areas = live
	}
	j := d - 1
	half := 1 << j
	child := base + half
	var right uint16
	if done > 0 || !s.cut {
		for k, v := range s.cells[child : child+half] {
			right += v
			s.cells[base+k] += v
		}
		s.log.Transforms += uint64(half)
	}
	s.visit(base, j, done, areas)
	if s.cut {
		for m := base; m != 0; m &= m - 1 {
			if s.cells[child^(m&-m)] > 256 {
				s.log.BySubset += half
				s.fail(child, half)
				return
			}
		}
	}
	next, ok := s.split(j, int(right), areas)
	if !ok {
		s.fail(child, half)
		return
	}
	if s.cut {
		size := uint16(len(next)) + right
		for m := child; m != 0; m &= m - 1 {
			other := child ^ (m & -m)
			if s.cells[other] == size {
				// All refinements have one child per value of 'other'.
				// The entire low-bit subcube is already final there.
				copy(s.cells[child:child+half], s.cells[other:other+half])
				s.log.ByEquality += half
				return
			}
		}
	}
	s.visit(child, j, int(right), next)
}

// Put the more diverse columns at the high bits, which are decided first.
func (s *bucketSearch) orderColumns() {
	var size [16]int
	for j := range s.n {
		var seen [256]bool
		for i := j; i < len(s.rows); i += s.n {
			v := s.rows[i]
			if !seen[v] {
				seen[v] = true
				size[j]++
			}
		}
		p := j
		for p > 0 && size[s.order[p-1]] >= size[j] {
			s.order[p] = s.order[p-1]
			p--
		}
		s.order[p] = j
	}
}

// Restore original mask coordinates with in-place bit transpositions.
// This matters for the stable choice among equal-cost partitions.
func (s *bucketSearch) unpermute() {
	for i := range s.n {
		if s.order[i] == i {
			continue
		}
		j := i + 1
		for s.order[j] != i {
			j++
		}
		a, b := 1<<i, 1<<j
		for high := 0; high < len(s.cells); high += 2 * b {
			for mid := high; mid < high+b; mid += 2 * a {
				for k := mid; k < mid+a; k++ {
					s.cells[k+a], s.cells[k+b] = s.cells[k+b], s.cells[k+a]
				}
			}
		}
		s.order[i], s.order[j] = s.order[j], s.order[i]
	}
}

func (s *bucketSearch) exploreBuckets(mode BucketRule) {
	s.cut = mode >= BucketCutOne
	s.stop = 3
	if mode == BucketOne || mode == BucketCutOne {
		s.stop = 1
	}
	for i := range s.n {
		s.order[i] = i
	}
	if mode == BucketOrdered {
		s.orderColumns()
	}
	rows := make([]uint16, s.m*2)
	s.ids, s.link = rows[:s.m], rows[s.m:]
	for i := range s.ids {
		s.ids[i] = uint16(i)
	}
	s.visit(0, s.n, 0, []span16{{0, uint16(s.m)}})
	if mode == BucketOrdered {
		s.unpermute()
	}
}

// SolveBuckets counts exact projections capped at 257 for a panel of
// up to 65,535 rows and sixteen byte columns, then runs the same exact
// partition as SolveFrontier. Only row IDs are permuted.
func SolveBuckets(rows []byte, n int, obj Objective, mode BucketRule) (WidePlan, BucketStats, bool) {
	var s bucketSearch
	if mode > BucketOrdered || n < 1 || n > 16 || len(rows) > 65535*n || !s.initCells(rows, n, 16, obj) {
		return WidePlan{}, BucketStats{}, false
	}
	s.exploreBuckets(mode)
	p, st, ok := s.cappedPartition()
	s.log.States, s.log.Edges = st.States, st.Edges
	return p, s.log, ok
}
