//go:build armprobe || chainbench

package blockdot

import "math"

// FlexSpanRule specifies the legal windows. Every rule also permits singles.
type FlexSpanRule uint8

const (
	FlexSingles FlexSpanRule = iota
	FlexFixed4               // four consecutive columns, aligned to four
	FlexFree4                // four consecutive columns, any start
	FlexFreeRun              // any positive multiple of four, any start
)

// FlexSpan4 consumes row-major B directly. Spans can overlap geometrically,
// but each nonzero occurs exactly once across the two coefficient streams.
type FlexSpan4 struct {
	m, k  int
	desc  []uint32 // per row segment: (number of spans << 17) | number of singles
	spans []uint32 // (number of quads << 16) | segment-relative first column
	quads []uint32 // four signed bytes, lowest column in the low byte
	cols  []uint16 // segment-relative column of each single
	vals  []int8
}

func (q *FlexSpan4) Singles() int  { return len(q.cols) }
func (q *FlexSpan4) Spans() int    { return len(q.spans) }
func (q *FlexSpan4) Quads() int    { return len(q.quads) }
func (q *FlexSpan4) WorkLen4() int { return 0 }
func (q *FlexSpan4) Bytes() int {
	return 4*(len(q.desc)+len(q.spans)+len(q.quads)) + 2*len(q.cols) + len(q.vals)
}

// An end at column j stores 4*floor(j/4) + D[j+1]. Zero end means absent.
type flexEnd struct {
	end, cost int
}

// Plan one segment backwards. Only nonzero columns need decisions. A zero
// decision denotes a single, a positive decision is the number of quads.
func flexPlan(row []int8, rule FlexSpanRule, choice []uint16) {
	if rule == FlexSingles {
		return
	}
	n := len(row)
	whole := n &^ 3
	var d [4]int // ring for D[i+1] through D[i+4]
	var best [4]flexEnd
	var tail [3]flexEnd // last partial quartet, not reachable from every i
	for i := n - 1; i >= 0; i-- {
		next := d[(i+1)&3]
		if row[i] == 0 {
			d[i&3] = next
			continue
		}
		cost, quads := 3+next, 0
		switch rule {
		case FlexFixed4, FlexFree4:
			end := min(n, i+4)
			if rule == FlexFixed4 {
				end = (i &^ 3) + 4
			}
			if n >= 4 && end <= n && 8+d[end&3] < cost {
				cost, quads = 8+d[end&3], 1
			}
		case FlexFreeRun:
			// A window containing i..j needs 1+floor((j-i)/4)
			// quads. Inside one j mod 4 class the cheapest end is
			// independent of i, apart from the final partial quartet.
			r := i & 3
			x := flexEnd{i + 1, (i &^ 3) + next}
			if i >= whole {
				tail[r] = x
			} else if best[r].end == 0 || x.cost <= best[r].cost {
				best[r] = x
			}
			for t, e := range best {
				if t < len(tail) && tail[t].end != 0 && tail[t].end-i <= whole &&
					(e.end == 0 || tail[t].cost < e.cost) {
					e = tail[t]
				}
				if e.end == 0 {
					continue
				}
				c := 8 + e.cost - (i &^ 3)
				if t < r {
					c -= 4
				}
				if c < cost {
					cost, quads = c, (e.end-i+3)/4
				}
			}
		}
		d[i&3], choice[i] = cost, uint16(quads)
	}
}

type flexWriter struct {
	q                     *FlexSpan4 // nil during the sizing pass
	singles, spans, quads int
}

func (w *flexWriter) segment(row []int8, rule FlexSpanRule, choice []uint16) uint32 {
	flexPlan(row, rule, choice)
	a, b := w.singles, w.spans
	for i := 0; i < len(row); {
		if row[i] == 0 {
			i++
			continue
		}
		if rule == FlexSingles || choice[i] == 0 {
			if w.q != nil {
				w.q.cols[w.singles], w.q.vals[w.singles] = uint16(i), row[i]
			}
			w.singles++
			i++
			continue
		}
		count := int(choice[i])
		start := min(i, len(row)-4*count)
		if rule == FlexFixed4 {
			start = i &^ 3
		}
		end := start + 4*count
		if w.q != nil {
			w.q.spans[w.spans] = uint32(count)<<16 | uint32(start)
			// Shifting the last window left may cover previous terms.
			// Their bytes stay zero in the freshly allocated stream.
			for j := i; j < end; j++ {
				p := j - start
				w.q.quads[w.quads+p/4] |= uint32(uint8(row[j])) << (8 * (p & 3))
			}
		}
		w.spans++
		w.quads += count
		i = end
	}
	// Each selected span owns at least three entries (8 B vs 2*3 B).
	// At most 21845 spans or 65536 singles fit in a segment.
	return uint32(w.spans-b)<<17 | uint32(w.singles-a)
}

// PackFlexSpan4 minimizes retained payload bytes for the given rule, with
// independent segments of up to 65536 columns. See docs/FLEXSPAN.md.
func PackFlexSpan4(src []int8, m, k int, rule FlexSpanRule) (*FlexSpan4, error) {
	if rule > FlexFreeRun || m <= 0 || k <= 0 || k > math.MaxInt32/(128*128) ||
		len(src)/k != m || len(src)%k != 0 {
		return nil, ErrShape
	}
	g := 1 + (k-1)/csrWidth
	if m > math.MaxInt/(4*g) {
		return nil, ErrShape
	}
	q := &FlexSpan4{m: m, k: k, desc: make([]uint32, m*g)}
	var choice []uint16
	if rule != FlexSingles {
		choice = make([]uint16, min(k, csrWidth))
	}
	// Repeat the linear planning pass instead of retaining choices for
	// the whole matrix or overallocating any of the final streams.
	w := flexWriter{}
	for pass := range 2 {
		if pass == 1 {
			// Spans plus quads cannot exceed 3*nnz/4 because the
			// all-single alternative costs three bytes per nonzero.
			budget := math.MaxInt - 4*len(q.desc)
			if w.singles > budget/3 || w.spans+w.quads > (budget-3*w.singles)/4 {
				return nil, ErrShape
			}
			q.cols = make([]uint16, w.singles)
			q.vals = make([]int8, w.singles)
			q.spans = make([]uint32, w.spans)
			q.quads = make([]uint32, w.quads)
			w = flexWriter{q: q}
		}
		for i := range m {
			row := src[i*k : (i+1)*k]
			for h := range g {
				part := row[h*csrWidth : min(k, (h+1)*csrWidth)]
				q.desc[i*g+h] = w.segment(part, rule, choice)
			}
		}
	}
	return q, nil
}

func (q *FlexSpan4) valid(dst []int32, b []int8) bool {
	return q != nil && q.m > 0 && q.k > 0 && len(dst) == q.m*4 && len(b) == q.k*4
}

func flexAdd(sum *[4]int32, a int8, b []int8) {
	sum[0] += int32(a) * int32(b[0])
	sum[1] += int32(a) * int32(b[1])
	sum[2] += int32(a) * int32(b[2])
	sum[3] += int32(a) * int32(b[3])
}

// MulGo4 overwrites dst with A*B. No workspace or padding is required.
func (q *FlexSpan4) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !q.valid(dst, b) {
		return ErrShape
	}
	g := 1 + (q.k-1)/csrWidth
	a, s, u := 0, 0, 0
	for i := range q.m {
		var sum [4]int32
		for h, d := range q.desc[i*g : (i+1)*g] {
			hi := min(q.k, (h+1)*csrWidth) * 4
			rhs := b[h*csrWidth*4 : hi : hi]
			for range d >> 17 {
				header := q.spans[s]
				s++
				pos := int(uint16(header)) * 4
				for range header >> 16 {
					word := q.quads[u]
					u++
					for range 4 {
						flexAdd(&sum, int8(word), rhs[pos:pos+4])
						pos += 4
						word >>= 8
					}
				}
			}
			for range d & 0x1ffff {
				pos := int(q.cols[a]) * 4
				flexAdd(&sum, q.vals[a], rhs[pos:pos+4])
				a++
			}
		}
		copy(dst[4*i:4*i+4], sum[:])
	}
	return nil
}
