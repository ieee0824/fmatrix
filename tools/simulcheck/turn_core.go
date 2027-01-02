package main

// A call sees B[lo:hi] in increasing address order. [at:at+d]
// selects the part needed now. Move keep rows from old to offset
// before expanding the missing left and right ends of the interval.
// All indices except rows and begin refer to the contraction dimension.
type turnCall struct {
	begin, rows, at, d, lo, hi, old, offset, keep int
	add                                           bool
}

func (c turnCall) right(dst []float32, codes []byte, w int, table *[256][2]float32) []float32 {
	n := w / 2
	if c.keep != 0 && c.old != c.offset {
		copy(dst[c.offset*w:][:(c.keep*w)], dst[c.old*w:][:(c.keep*w)])
	}
	// Short intervals often need nothing at all after a turn.
	for part := range 2 {
		a, b := 0, c.offset
		if part != 0 {
			a, b = c.offset+c.keep, c.hi-c.lo
		}
		for row := a; row < b; row++ {
			x, y := dst[row*w:][:n], dst[row*w+n:][:n]
			for i, id := range codes[(c.lo+row)*n:][:n] {
				p := table[id]
				x[i], y[i] = p[0], p[1]
			}
		}
	}
	return dst[(c.at-c.lo)*w:][: c.d*w : c.d*w]
}

func (c turnCall) left(dst []float32, bytes []byte, k int) {
	if c.d == k {
		readRoomPanel(dst, bytes, c.begin*k)
		return
	}
	for r := range c.rows {
		readRoomPanel(dst[r*c.d:][:c.d], bytes, (c.begin+r)*k+c.at)
	}
}
