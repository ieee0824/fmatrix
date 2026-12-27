//go:build !armprobe || paintprobe

package indexpanel

import (
	"errors"
	"math"
)

var (
	// ErrPaintCycle means two paths impose different corrections on a
	// vertex. This includes two different colors on the same pair.
	ErrPaintCycle = errors.New("indexpanel: inconsistent color cycle")
	// ErrPaintCompact means the requested six-bit fields do not fit.
	ErrPaintCompact = errors.New("indexpanel: paint selectors do not fit in 12 bits")
)

// PaintPlan computes one row by adding two four-lane dictionary words.
// The first left+right words are the unmodified input columns. Each
// non-root vertex of the colored graph gets one more word. Corrected
// left words precede corrected right words, in discovery order within
// each side. The tree itself is in parent-before-child order.
type PaintPlan struct {
	m, k, left, right  int
	compact            bool
	active, degree     int
	tree, rows, lookup []byte
}

func (p *PaintPlan) Rows() int     { return p.m }
func (p *PaintPlan) Compact() bool { return p.compact }

// Bytes counts the retained left payload, excluding the externally
// supplied shape, plan object and the separately allocated right table.
func (p *PaintPlan) Bytes() int { return len(p.tree) + len(p.rows) + len(p.lookup) }

// Slots counts four-lane int16 words. WorkLen4 is in uint32 units.
func (p *PaintPlan) Slots() int          { return p.left + p.right + len(p.tree)/3 }
func (p *PaintPlan) WorkLen4() int       { return 2 * p.Slots() }
func (p *PaintPlan) WorkspaceBytes() int { return 8 * p.Slots() }

// PackPaint takes a binary m-by-k row-major matrix with consecutive
// groups of left, right and k-left-right color columns. Each row selects
// one column on each side and at most one color. Repeated rows and an
// uncolored and a colored copy of a pair may appear in any order.
//
// Full selectors are two absolute byte addresses. Compact selectors
// occupy 12 bits each and require left <= 64 and right+degree <= 64,
// where degree counts distinct colored neighbors of a left vertex.
// The returned plan retains no part of a.
func PackPaint(a []int8, m, k, left, right int, compact bool) (*PaintPlan, error) {
	if k < 2 || k > 128 || left < 1 || left >= k || right < 1 || right > k-left ||
		m < 1 || m > math.MaxInt32 || m > math.MaxInt/4 || m > len(a)/k || len(a) != m*k {
		return nil, ErrShape
	}
	p := &PaintPlan{m: m, k: k, left: left, right: right, compact: compact}
	n := left + right
	// Absolute color indices start at n >= 2, so zero marks no edge.
	// Only the graph, not the m rows, needs temporary storage.
	edges := make([]byte, left*right)
	var degree [128]int
	for row := range m {
		i, j, color, ok := paintRow(a[row*k:(row+1)*k], left, n)
		if !ok {
			return nil, ErrShape
		}
		if color < 0 {
			continue
		}
		idx := i*right + j - left
		if edges[idx] != 0 {
			if edges[idx] != byte(color) {
				return nil, ErrPaintCycle
			}
			continue
		}
		edges[idx] = byte(color)
		if degree[i] == 0 {
			p.active++
		}
		degree[i]++
		p.degree = max(p.degree, degree[i])
	}
	addr, err := p.paintForest(edges)
	if err != nil {
		return nil, err
	}
	if compact {
		if left > 64 || right+p.degree > 64 {
			return nil, ErrPaintCompact
		}
		// The left index in a colored record is the discovery number,
		// not the input column. Inactive columns do not need a lookup.
		p.lookup = make([]byte, p.active*p.degree)
		for i := range left {
			next := 0
			for j := range right {
				idx := i*right + j
				if edges[idx] != 0 {
					p.lookup[(int(addr[i])-n)*p.degree+next] = addr[left+j]
					edges[idx] = byte(right + next)
					next++
				}
			}
		}
		p.rows = make([]byte, m+(m+1)/2)
	} else {
		p.rows = make([]byte, 2*m)
	}
	for row := range m {
		i, j, color, _ := paintRow(a[row*k:(row+1)*k], left, n)
		if !compact {
			if color < 0 {
				p.rows[2*row], p.rows[2*row+1] = byte(i), byte(j)
			} else {
				p.rows[2*row], p.rows[2*row+1] = addr[i], addr[j]
			}
			continue
		}
		x, y := i, j-left
		if color >= 0 {
			x, y = int(addr[i])-n, int(edges[i*right+j-left])
		}
		// Two selectors per three bytes, least significant bits first.
		// An odd last selector ends with a zero high nibble.
		v := x | y<<6
		at := row + row/2
		if row&1 == 0 {
			p.rows[at], p.rows[at+1] = byte(v), byte(v>>8)
		} else {
			p.rows[at] |= byte(v << 4)
			p.rows[at+1] = byte(v >> 4)
		}
	}
	return p, nil
}

func paintRow(row []int8, left, n int) (int, int, int, bool) {
	i, j, color := -1, -1, -1
	for col, v := range row {
		switch {
		case v == 0:
		case v != 1:
			return 0, 0, 0, false
		case col < left:
			if i >= 0 {
				return 0, 0, 0, false
			}
			i = col
		case col < n:
			if j >= 0 {
				return 0, 0, 0, false
			}
			j = col
		default:
			if color >= 0 {
				return 0, 0, 0, false
			}
			color = col
		}
	}
	return i, j, color, i >= 0 && j >= 0
}

// Each colored edge uv with color c requires D[u]+D[v]=e_c over
// the integers. Adding the same vector to every left correction and
// subtracting it on the right leaves the equations unchanged. Thus in
// each component we can fix one right root to zero, propagate along a
// spanning tree and check every other edge coefficient by coefficient.
//
// On a path of length h, D is an alternating sum of h unit vectors.
// With colors present n <= 127, so h <= 126. Checking one more edge
// also fits int8. For any signed-byte right input, each intermediate
// correction is at most 126*128 in magnitude and adding the raw input
// gives at most 127*128 per lane. Even the sum of two such words fits
// int16. The four lanes are independent. With no colors only raw input
// words are used.
func (p *PaintPlan) paintForest(edges []byte) ([128]byte, error) {
	n := p.left + p.right
	var addr [128]byte
	for v := range n {
		addr[v] = byte(v)
	}
	if p.active == 0 {
		return addr, nil
	}
	colors := p.k - n
	d := make([]int8, n*colors)
	var seen [128]bool
	var ops [3 * 128]byte
	used := 0
	nextLeft, nextRight := n, n+p.active
	queue := make([]int, 0, n)
	for root := p.left; root < n; root++ {
		if seen[root] {
			continue
		}
		seen[root] = true
		queue = append(queue[:0], root)
		for head := 0; head < len(queue); head++ {
			v := queue[head]
			begin, end := 0, p.left
			if v < p.left {
				begin, end = p.left, n
			}
			for u := begin; u < end; u++ {
				color := edges[min(u, v)*p.right+max(u, v)-p.left]
				if color == 0 {
					continue
				}
				for c := range colors {
					want := -d[v*colors+c]
					if n+c == int(color) {
						want++
					}
					if seen[u] && d[u*colors+c] != want {
						return addr, ErrPaintCycle
					}
					d[u*colors+c] = want
				}
				if seen[u] {
					continue
				}
				seen[u] = true
				queue = append(queue, u)
				if u < p.left {
					addr[u] = byte(nextLeft)
					nextLeft++
				} else {
					addr[u] = byte(nextRight)
					nextRight++
				}
				// Root edges copy the color; 255 is not an address
				// (at most n+n-1 <= 253 words with colors).
				parent := addr[v]
				if v == root {
					parent = 255
				}
				ops[used], ops[used+1], ops[used+2] = byte(u), parent, color
				used += 3
			}
		}
	}
	p.tree = make([]byte, used)
	copy(p.tree, ops[:used])
	return addr, nil
}
