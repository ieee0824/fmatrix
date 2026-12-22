package residual

import "math"

// RLE stores the original values of constant runs of B. The end is
// exclusive. Every row covers [0,n), including zero-valued runs.
type RLE struct {
	k, n   int
	offset []uint32
	runs   []run
}

type run struct {
	end   uint32
	value float32
}

// EncodeRuns is a comparison method for use with a compressed left
// operand. Unlike column differencing, it also works across adjacent
// values whose difference would be inexact in float32.
func EncodeRuns(b []float32, k, n int) (*RLE, error) {
	if !size(k, n) || len(b) != k*n {
		return nil, ErrShape
	}
	p := &RLE{k: k, n: n, offset: make([]uint32, k+1)}
	count := 0
	for t := range k {
		row := b[t*n : (t+1)*n]
		for j, v := range row {
			u := math.Float32bits(v)
			if u == 1<<31 || u&0x7fffffff >= 0x7f800000 {
				return nil, ErrValue
			}
			if j == 0 || v != row[j-1] {
				count++
			}
		}
		p.offset[t+1] = uint32(count)
	}
	p.runs = make([]run, 0, count)
	for t := range k {
		row := b[t*n : (t+1)*n]
		for j, v := range row {
			if j == n-1 || v != row[j+1] {
				p.runs = append(p.runs, run{uint32(j + 1), v})
			}
		}
	}
	return p, nil
}

// Bytes includes the row boundaries, run endpoints and values.
func (p *RLE) Bytes() int64 { return 4*int64(len(p.offset)) + 8*int64(len(p.runs)) }

// Counts returns scalar products and the total length of the affected
// nonzero runs, including overlaps. Both counts are for one product.
func (p *RLE) Counts(l Left) (products, covered int64) {
	if p.k != l.k {
		panic(ErrShape)
	}
	multiplicities := make([]int64, p.k)
	for _, t := range l.data.index {
		multiplicities[t]++
	}
	for t, x := range multiplicities {
		var a uint32
		for _, r := range p.runs[p.offset[t]:p.offset[t+1]] {
			if r.value != 0 {
				products += x
				covered += x * int64(r.end-a)
			}
			a = r.end
		}
	}
	return
}

// Mul adds each scaled constant run directly into the destination.
// A row with one term folds restoration into the same pass.
func (p *RLE) Mul(c []float32, l Left) {
	n := p.n
	if p.k != l.k || !size(l.m, n) || len(c) != l.m*n {
		panic(ErrShape)
	}
	s := &l.data
	for pos := 0; pos < l.m; pos++ {
		i := s.vertex(pos)
		d := c[i*n : (i+1)*n]
		start, end, link := s.offset[i], s.offset[i+1], s.parent[i]
		if end == start {
			fill(d, parentRow(c, n, link), 0, n, 0, link < 0)
		} else if end == start+1 {
			t, x := s.index[start], s.value[start]
			base := parentRow(c, n, link)
			lo := 0
			for _, r := range p.runs[p.offset[t]:p.offset[t+1]] {
				var v float32
				if r.value != 0 {
					v = x * r.value
				}
				fill(d, base, lo, int(r.end), v, link < 0)
				lo = int(r.end)
			}
		} else {
			clear(d)
			for q := start; q < end; q++ {
				t, x := s.index[q], s.value[q]
				lo := 0
				for _, r := range p.runs[p.offset[t]:p.offset[t+1]] {
					if r.value != 0 {
						u := d[lo:r.end]
						addScalar(u, u, float32(x*r.value))
					}
					lo = int(r.end)
				}
			}
			restoreRow(c, i, n, link)
		}
	}
}

// Count returns the number of intervals, including zero-valued runs.
func (p *RLE) Count() int { return len(p.runs) }
