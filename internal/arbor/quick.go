//go:build !armprobe

package arbor

import (
	"errors"
	"math/bits"
)

// QuickSized returns exactly the center recipe and training count of
// DesignSized. It specializes the positive, width-128 search. Other widths
// use the general implementation.
func QuickSized(a []int8, m, k int) (Recipe, int, error) {
	return quickSized(a, m, k, nil)
}

// QuickExtended is equivalent to DesignSized followed by ExtendSized.
// It keeps the last row sets and co-occurrence counts for the extension.
func QuickExtended(a []int8, m, k int) (base Recipe, terms int, extra []byte, after int, err error) {
	var tail quickTail
	base, terms, err = quickSized(a, m, k, &tail)
	return base, terms, tail.pairs, terms - tail.saved, err
}

type quickTail struct {
	pairs []byte
	saved int
}

func quickSized(a []int8, m, k int, tail *quickTail) (Recipe, int, error) {
	if k != MaxK {
		return DesignSized(a, m, k)
	}
	if m <= 0 || m > len(a)/MaxK || len(a) != m*MaxK {
		return Recipe{}, 0, errors.New("arbor: invalid dimensions")
	}
	var s quickState
	var r Recipe
	words := (m-1)/64 + 1
	data := make([]uint64, MaxK*words)
	for j := range MaxK {
		s.rows[j], data = data[:words:words], data[words:]
	}
	var block [extendIDs]uint64
	for w := range words {
		lo := w * 64
		if !extendBlock(&block, a[lo*MaxK:min(lo+64, m)*MaxK]) {
			return Recipe{}, 0, errors.New("arbor: not binary")
		}
		for j, v := range block[:MaxK] {
			s.rows[j][w] = v
			s.freq[j] += bits.OnesCount64(v)
		}
	}
	// Preserve original ID order, but pack only eligible columns together.
	// The unused bitsets become space for the new terms.
	n, terms, largest := 0, 0, 0
	last := ^uint64(0) >> (words*64 - m)
	for j := range MaxK {
		count := s.freq[j]
		if count > m/2 {
			count = m - count
			r[2+j/8] |= 1 << (j & 7)
			if count >= extendMin {
				col := s.rows[j]
				for i, v := range col {
					col[i] = ^v
				}
				col[words-1] &= last
			}
		}
		terms += count
		if count >= extendMin {
			s.rows[n], s.rows[j] = s.rows[j], s.rows[n]
			s.freq[n], s.id[n] = count, byte(j)
			largest = max(largest, count)
			n++
		}
	}
	if n >= 2 {
		if largest <= 65535 {
			terms = quickPairs[uint16](&s, &r, n, terms, tail)
		} else {
			terms = quickPairs[int](&s, &r, n, terms, tail)
		}
	}
	return r, terms, nil
}

type quickState struct {
	extendState
	id [extendIDs]byte
}

// Each unordered pair occurs once in the lower triangle. A row's cached
// winner is an upper bound until its count is checked. A still exact winner
// remains first even on a tie, since all other counts can only decrease.
type quickTable[N uint16 | int] struct {
	row [extendIDs][]N
	top [extendIDs]extendOffer[N]
}

func (q *quickTable[N]) winner(n int) extendOffer[N] {
	best := extendOffer[N]{count: extendMin - 1}
	for j := 1; j < n; j++ {
		t := q.top[j]
		if !t.better(best) {
			continue
		}
		if q.row[j][t.x] != t.count {
			t = extendOffer[N]{y: byte(j)}
			for i, v := range q.row[j] {
				if v > t.count {
					t.count, t.x = v, byte(i)
				}
			}
			q.top[j] = t
		}
		if t.better(best) {
			best = t
		}
	}
	return best
}

func quickPairs[N uint16 | int](s *quickState, r *Recipe, n, terms int, tail *quickTail) int {
	var q quickTable[N]
	// Only an extension needs the final accepted pair's row set.
	limit := MaxK - 2
	if tail != nil {
		limit++
	}
	end := n + min(limit, terms/extendMin)
	values := make([]N, end*(end-1)/2)
	for j := range end {
		q.row[j], values = values[:j:j], values[j:]
	}
	for j := 1; j < n; j++ {
		t := extendOffer[N]{y: byte(j)}
		for i := range j {
			v := N(extendCommon(s.rows[i], s.rows[j]))
			q.row[j][i] = v
			if v > t.count {
				t.count, t.x = v, byte(i)
			}
		}
		q.top[j] = t
	}
	for {
		w := q.winner(n)
		if w.count < extendMin {
			return terms
		}
		x, y := int(w.x), int(w.y)
		gain := int(w.count)
		r.add(int(s.id[x]), int(s.id[y]))
		terms -= gain
		if r.Count() == MaxK-1 && tail == nil || terms < 2*extendMin {
			return terms
		}
		if n == MaxK {
			words := len(s.rows[0])
			data := make([]uint64, (end-n)*words)
			for j := n; j < end; j++ {
				s.rows[j], data = data[:words:words], data[words:]
			}
		}
		a, b, parent := s.rows[x], s.rows[y], s.rows[n]
		for i, v := range a {
			both := v & b[i]
			a[i] ^= both
			b[i] ^= both
			parent[i] = both
		}
		// For every other active z, one triple intersection suffices:
		// C'(x,z) = C(x,z) - C(parent,z), and likewise for y.
		t := extendOffer[N]{y: byte(n)}
		for z := range n {
			if z == x || z == y || s.freq[z] < extendMin {
				continue
			}
			cx := &q.row[max(x, z)][min(x, z)]
			cy := &q.row[max(y, z)][min(y, z)]
			var v N
			switch {
			case *cx == 0 || *cy == 0:
				continue
			case s.freq[x] == gain || int(*cy) == s.freq[z]:
				v = *cx
			case s.freq[y] == gain || int(*cx) == s.freq[z]:
				v = *cy
			default:
				v = N(extendCommon(parent, s.rows[z]))
			}
			*cx -= v
			*cy -= v
			q.row[n][z] = v
			if v > t.count {
				t.count, t.x = v, byte(z)
			}
		}
		q.row[y][x] = 0
		q.top[n] = t
		s.freq[x] -= gain
		s.freq[y] -= gain
		s.freq[n], s.id[n] = gain, byte(MaxK+r.Count()-1)
		n++
		if r.Count() == MaxK-1 {
			pairs, after := quickExtend(s, &q, n, terms)
			tail.pairs, tail.saved = pairs, terms-after
			return terms
		}
	}
}

func quickExtend[N uint16 | int](s *quickState, q *quickTable[N], n, terms int) ([]byte, int) {
	// Every pair touching an inactive term already had count < 11 when
	// that term left the search. The remaining entries are exact.
	size := 0
	for _, row := range q.row[:n] {
		for _, count := range row {
			if count >= extendMin {
				size++
			}
		}
	}
	h := make([]extendOffer[N], 0, size)
	for j, row := range q.row[:n] {
		for i, count := range row {
			if count >= extendMin {
				h = append(h, extendOffer[N]{count, byte(i), byte(j)})
			}
		}
	}
	// Positions preserve ID order, so remapping after tie-breaking is safe.
	extra, after := extendFromOffers(&s.extendState, h, terms)
	for i, pos := range extra {
		extra[i] = s.id[pos]
	}
	return extra, after
}
