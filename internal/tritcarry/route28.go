package tritcarry

// Route28 visits like ten-row groups together without copying the compressed
// left or permuting a completed output. The selector is used only outside
// the K loop. Each window keeps a 16-bit split and relative group numbers.
type Route28 struct {
	core       *Plan
	order      []uint16
	good, used int
	tailOK     bool
}

// Multiple of four, so a window boundary never splits a full tile.
const route28Window = 65532

// With t groups the four-way kernel reads the right floor(t/4)+t%4
// times. Splitting at s reaches the same bound iff s%4 <= t%4.
// This is the largest such s among the eligible groups.
func route28Cut(t, eligible int, keepTiles bool) int {
	if !keepTiles {
		return eligible
	}
	return eligible/4*4 + min(eligible%4, t%4)
}

// Route retains an immutable view of the original Lookup28 bytes. A
// keepTiles plan may send up to three eligible groups per window through
// lookup so that the split does not cost any extra right sweeps.
func (v *Linear28) Route(keepTiles bool) (Route28, error) {
	if v == nil || v.core == nil {
		return Route28{}, ErrShape
	}
	q := v.core
	t := q.m / 10
	r := Route28{core: q, good: v.fast}
	if len(q.data) > 2*q.k*t && v.eligible(t) {
		r.tailOK = true
		r.good--
	}
	if r.good == 0 || r.good == t {
		r.used = r.good
		return r, nil
	}
	r.order = make([]uint16, t+(t+route28Window-1)/route28Window)
	buf := r.order
	for base := 0; base < t; base += route28Window {
		count := min(route28Window, t-base)
		e := 0
		for j := range count {
			if v.eligible(base + j) {
				e++
			}
		}
		n := route28Cut(count, e, keepTiles)
		r.used += n
		buf[0] = uint16(n)
		i, h := 0, n
		for j := range count {
			if i < n && v.eligible(base+j) {
				buf[1+i] = uint16(j)
				i++
			} else {
				buf[1+h] = uint16(j)
				h++
			}
		}
		buf = buf[1+count:]
	}
	// All lookups can run directly in the original order.
	if r.used == 0 {
		r.order = nil
	}
	return r, nil
}

func (r *Route28) Bytes() int        { return r.core.Bytes() + 2*len(r.order) }
func (r *Route28) BackingBytes() int { return r.core.BackingBytes() + 2*cap(r.order) }

// Routed counts full ten-row groups only. An overlapping tail, if
// present, is handled after the other writes have completed.
func (r *Route28) Routed() (used, eligible, total int) {
	return r.used, r.good, r.core.m / 10
}

func (r *Route28) Mul(dst []int32, b []int8, n int) error {
	return r.apply(dst, b, n, true)
}

// MulLookup preserves both the route and the tile boundaries.
func (r *Route28) MulLookup(dst []int32, b []int8, n int) error {
	return r.apply(dst, b, n, false)
}

func (r *Route28) apply(dst []int32, b []int8, n int, linear bool) error {
	if r == nil || r.core == nil || (n != 1 && n != 2) {
		return ErrShape
	}
	q := r.core
	if len(dst) != q.m*n || len(b) != q.k*n {
		return ErrShape
	}
	t := q.m / 10
	left, out := 2*q.k, 10*n
	if r.order == nil {
		if t > 0 {
			linear28Run(dst[:t*out], q.data[:t*left], b, 10*t, q.k, n, linear && r.used != 0)
		}
	} else {
		buf := r.order
		for base := 0; base < t; base += route28Window {
			count := min(route28Window, t-base)
			h := int(buf[0])
			ord := buf[1 : count+1]
			z := q.data[left*base : left*(base+count)]
			d := dst[out*base : out*(base+count)]
			if h == 0 || h == count {
				linear28Run(d, z, b, 10*count, q.k, n, linear && h != 0)
			} else {
				route28Run(d, z, b, ord[:h], q.k, n, linear)
				route28Run(d, z, b, ord[h:], q.k, n, false)
			}
			buf = buf[1+count:]
		}
	}
	if q.m == 10*t {
		return nil
	}
	if len(q.last) > 0 {
		return q.streamRemainder(dst[t*out:], b, n)
	}
	linear28Run(dst[(q.m-10)*n:], q.data[t*left:], b, 10, q.k, n, linear && r.tailOK)
	return nil
}

func route28Run(dst []int32, z, b []int8, order []uint16, k, n int, linear bool) {
	if route28Stream(dst, z, b, order, k, n, linear) {
		return
	}
	for _, j := range order {
		l, d := int(j)*2*k, int(j)*10*n
		linear28Run(dst[d:d+10*n], z[l:l+2*k], b, 10, k, n, linear)
	}
}
