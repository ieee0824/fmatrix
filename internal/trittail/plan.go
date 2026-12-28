// Package trittail packs a one-to-127-column remainder of a ternary product.
// The fixed-width body and partial right panels are managed by the caller.
package trittail

import "errors"

var ErrShape = errors.New("trittail: invalid shape, ternary coefficient or workspace")

type format uint8

const (
	direct format = iota
	masks
	four
	five
)

var powers = [...]int{1, 3, 9, 27, 81, 243}

// The last pass can absorb an extra short group, either in ternary or
// as a pair of binary subsets sharing the preceding table's last slot.
type layout struct {
	mode                       format
	width, groups, step, slots int
	extra, mixed               bool
}

// Plan is immutable. All per-product temporaries live in w or dst.
type Plan struct {
	data []byte
	m, k int
	layout
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen4() int     { return 2 * p.slots }

func (l layout) pass(start int) (int, bool) {
	left := l.groups - start
	if l.extra && left == l.step+1 {
		return left, l.mixed
	}
	return min(left, l.step), false
}

// Ternary groups of four share one zero per triple. Groups of five use
// their own zero. The absolute (upper) part depends only on group order.
func base(mode format, j int) int {
	if mode == five {
		return 243 * j
	}
	return 241*(j/3) + 80*(j%3)
}

// candidate returns a deterministic operation proxy, never elapsed time.
// See docs/TRIT_VARIABLE_TAIL.md for the rates and clipping rules.
func candidate(m, k, tableBytes int, mode format) (layout, int) {
	g := (k + 3) / 4
	l := layout{mode: mode, width: 4, groups: g, step: g}
	if mode == direct {
		return l, l.cost(m, k)
	}
	capacity := tableBytes / 8
	if mode == masks {
		l.step = capacity / 16
		tail := k - 4*(g-1)
		created := 16*(g-1) + (1 << tail)
		l.slots = min(capacity, created)
		return l, l.cost(m, k)
	}
	if mode == five {
		l.width = 5
		g = (k + 4) / 5
		l.groups = g
	}
	size := powers[l.width]
	l.step = capacity / size
	tail := k - l.width*(g-1)

	peak := base(mode, l.step-1) + size

	if g <= l.step {
		peak = base(mode, g-1) + powers[tail]
	} else if (g-1)%l.step == 0 {
		switch {
		case peak+powers[tail] <= capacity:
			l.extra = true
			peak += powers[tail]
		case tail <= 4 && peak+(1<<tail)-1 <= capacity:
			l.extra, l.mixed = true, true
			peak += (1 << tail) - 1

		}

	}
	l.slots = peak
	return l, l.cost(m, k)
}

func choose(m, k, tableBytes int) layout {
	best, cost := candidate(m, k, tableBytes, direct)
	for _, f := range [...]format{masks, four, five} {
		l, n := candidate(m, k, tableBytes, f)
		if n < cost || n == cost && (l.groups < best.groups || l.groups == best.groups && l.slots < best.slots) {
			best, cost = l, n
		}
	}
	return best
}

// Pack accepts a row-major m by k matrix in {-1,0,1}. The right-table
// budget in bytes must be 2048 or 4096. Every row occupies at most ceil(k/4)
// bytes, without a length, location or alignment suffix.
func Pack(a []int8, m, k, tableBytes int) (*Plan, error) {
	if m < 1 || m > 4096 || k < 1 || k > 127 || len(a) != m*k || tableBytes != 2048 && tableBytes != 4096 {
		return nil, ErrShape
	}
	return pack(a, m, k, choose(m, k, tableBytes))
}

func pack(a []int8, m, k int, l layout) (*Plan, error) {
	p := &Plan{data: make([]byte, m*l.groups), m: m, k: k, layout: l}
	for start := 0; start < l.groups; {
		n, mixed := l.pass(start)
		for i := range m {
			in := i*k + start*l.width
			out := m*start + i*n
			for j := range n {
				width := min(l.width, k-(start+j)*l.width)
				binary := l.mode == masks || mixed && j == n-1
				q := 0
				for u, x := range a[in : in+width] {
					if uint8(x+1) > 2 {
						return nil, ErrShape
					}
					switch {
					case l.mode == direct:
						q |= int(uint8(x)&3) << (2 * u)
					case binary:
						q |= int(uint8(x)&1) << (u + 4*int(uint8(x)>>7))
					default:
						q += (int(uint8(x)&1) + int(uint8(x)>>7)) * powers[u]
					}
				}
				if l.mode == four && !binary && q != 0 {
					q += 80 * (j % 3)
				}
				p.data[out+j] = byte(q)
				in += width
			}
		}
		start += n
	}
	return p, nil
}
