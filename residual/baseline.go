package residual

import "math"

// Baseline represents each left row A_i by a persistent state P_i and
// a one-row correction Q_i. It stores only D_i = P_i - P_(i-1) and Q_i.
// Row offsets delimit the two sections of one combined sparse array.
// Its multiplication needs only one temporary row, independent of m.
type Baseline struct {
	m, k              int
	offset, split     []uint32
	entries           []entry
	changes, fallback int
}

// Each input column emits at most one event per position. On a change
// of persistent state the new baseline equals the input at that position,
// so the correction is zero. Encode permanent changes with negative row
// codes -(row+1) in the transient construction log.
type event struct {
	row int32
	entry
}

// EncodeBaseline minimizes the number of persistent changes plus
// one-row corrections, independently per inner coordinate. If an exact
// FP32 difference would be impossible in the chosen solution, it stores
// the affected column directly. Check FallbackColumns for that case.
// Time is expected O(m*k); scratch is O(m + z) in addition to the output,
// where z is the number of entries. No dense copy of A is retained.
func EncodeBaseline(a []float32, m, k int) (*Baseline, error) {
	if !size(m, k) || len(a) != m*k {
		return nil, ErrShape
	}
	p := &Baseline{m: m, k: k, offset: make([]uint32, m+1), split: make([]uint32, m)}
	trace := make([]int, 0, m)
	seen := make(map[uint32]int)
	guess := min(int64(m*k), 2*(int64(m)+int64(k)), 1<<14)
	log := make([]event, 0, guess)
	// Stage a few adjacent columns at a time to avoid one full scan of
	// the source pages per coordinate, even at large row strides.
	const tile = 16
	buf := make([]float32, m*min(k, tile))
	for t := 0; t < k; t += tile {
		w := min(k-t, tile)
		for i := range m {
			for j, v := range a[i*k+t : i*k+t+w] {
				buf[j*m+i] = v
			}
		}
		for j := range w {
			u := buf[j*m : (j+1)*m]
			for _, v := range u {
				bits := math.Float32bits(v)
				if bits == 1<<31 || bits&0x7fffffff >= 0x7f800000 {
					return nil, ErrValue
				}
			}
			clear(seen)
			steps := switches(u, seen, trace[:0])
			start := len(log)
			var ok bool
			log, ok = emitColumn(log, uint32(t+j), u, steps)
			if !ok {
				p.fallback++
				log = log[:start]
				for i, v := range u {
					if v != 0 {
						log = append(log, event{int32(i), entry{uint32(t + j), v}})
					}
				}
			}
		}
	}
	p.pack(log)
	return p, nil
}

func (p *Baseline) pack(log []event) {
	m := p.m
	for _, e := range log {
		if e.row < 0 {
			p.offset[-e.row]++
			p.split[-e.row-1]++
			p.changes++
		} else {
			p.offset[e.row+1]++
		}
	}
	for i := range m {
		p.split[i] += p.offset[i]
		p.offset[i+1] += p.offset[i]
	}
	p.entries = make([]entry, len(log))
	front := append([]uint32(nil), p.offset[:m]...)
	back := append([]uint32(nil), p.split...)
	for _, e := range log {
		if e.row < 0 {
			i := -e.row - 1
			p.entries[front[i]] = e.entry
			front[i]++
		} else {
			p.entries[back[e.row]] = e.entry
			back[e.row]++
		}
	}
}

// Fitch recurrence specialized to a path with one leaf attached at
// each step. The optimal set consists of the anchor and the distinct
// observations since then. A repeat makes the optimum a singleton.
// Backdate a change to that value's first occurrence in this segment.
func switches(u []float32, seen map[uint32]int, trace []int) []int {
	var anchor float32
	start := 0
	for i, x := range u {
		if x == anchor {
			start = i + 1
			continue
		}
		key := math.Float32bits(x)
		first := seen[key] - 1
		if first < start {
			seen[key] = i + 1
			continue
		}
		trace = append(trace, first)
		anchor = x
		start = i + 1
	}
	return trace
}

func emitColumn(log []event, t uint32, u []float32, steps []int) ([]event, bool) {
	var base float32
	for i, x := range u {
		if x == base {
			continue
		}
		if !exact(x, base) {
			return log, false
		}
		index := int32(i)
		d := x - base
		if len(steps) > 0 && i == steps[0] {
			index = -index - 1
			base = x
			steps = steps[1:]
		}
		log = append(log, event{index, entry{t, d}})
	}
	return log, true
}

// Bytes includes array payloads only, excluding the scratch row.
func (p *Baseline) Bytes() int64 {
	return 4*(2*int64(p.m)+1) + 8*int64(len(p.entries))
}

// Changes counts updates to the persistent state.
func (p *Baseline) Changes() int { return p.changes }

// Corrections counts the single-row exceptions.
func (p *Baseline) Corrections() int { return len(p.entries) - p.changes }

// FallbackColumns counts coordinates retained in the original encoding
// after an inexact difference. Zero certifies the event-count minimum.
func (p *Baseline) FallbackColumns() int { return p.fallback }

// Unpack restores all m*k input values. A constant center can have
// both an initial update and an exception at the same position.
func (p *Baseline) Unpack(a []float32) {
	if len(a) != p.m*p.k {
		panic(ErrShape)
	}
	clear(a)
	// First restore the persistent path. Corrections enter only once
	// all descendants have consumed the uncorrected parent values.
	for i := range p.m {
		row := a[i*p.k : (i+1)*p.k]
		if i > 0 {
			copy(row, a[(i-1)*p.k:i*p.k])
		}
		for _, e := range p.entries[p.offset[i]:p.split[i]] {
			row[e.j] += e.x
		}
	}
	for i := range p.m {
		for _, e := range p.entries[p.split[i]:p.offset[i+1]] {
			a[i*p.k+int(e.j)] += e.x
		}
	}
}
