//go:build arm && armprobe && !columns

package main

import (
	"unsafe"

	"fmatrix/corner"
	"fmatrix/tools/armprobe/wire"
)

// The independent checker retains the preceding output row and one
// horizontal difference per live row. Each input has exactly one signed
// change per owner, in owner order in the original packet.
type outputCheck struct {
	left, right   []corner.Entry
	k             int
	prior         []int64
	delta         [48]int64
	height, width int
	row, col      int
	count, total  uint64
	bad           bool
}

func (c *outputCheck) verify(i, j int, row []int64) {
	m, n := len(c.left), len(c.right)
	if c.bad || i != c.row || j != c.col || i >= m || len(row) != min(c.width, n-j) || cap(row) != len(row) {
		c.bad = true
		return
	}
	idx := i % c.height
	var prev int64
	if j != 0 {
		prev = c.delta[idx]
	}
	x := &c.left[i]
	right := c.right[j : j+len(row)]
	last := c.prior[j : j+len(row)]
	var total uint64
	for pos, value := range row {
		d := value - last[pos]
		y := &right[pos]
		expected := x.Value * y.Value * int64(c.k-int(max(x.Col, y.Row)))
		if d-prev != expected {
			c.bad = true
			return
		}
		last[pos] = value
		prev = d
		total += uint64(value)
	}
	c.delta[idx] = prev
	c.total += total
	c.count += uint64(len(row))
	base := i - idx
	if i+1 < min(base+c.height, m) {
		c.row = i + 1
	} else if j+len(row) < n {
		c.row = base
		c.col = j + len(row)
	} else {
		c.row = i + 1
		c.col = 0
	}
	if j+len(row) == n && (i+1)%4096 == 0 {
		put(0x70000000 | uint32(i+1))
	}
}

func (c *outputCheck) segment(i, j int, row []int64) error {
	pause()
	c.verify(i, j, row)
	resume()
	return nil
}
func (c *outputCheck) line(i int, row []int64) error {
	pause()
	c.verify(i, 0, row)
	resume()
	return nil
}

func put64(x uint64) {
	put(uint32(x))
	put(uint32(x >> 32))
}

func large(header []uint32) bool {
	if header[2] != 1 || header[1] < 48 || !calibratedExclusion() {
		return false
	}
	h := region[uint32](inputAddr+16, 8)
	m, k, n := int(h[1]), int(h[2]), int(h[3])
	if m <= 0 || n <= 0 || m > 1<<16 || n > 1<<16 || k <= 0 || k > 1<<27 || int(h[4]) != m || int(h[5]) != n ||
		int(h[0]) != 32+16*(m+n) || h[0]+16 != header[1] || h[7] != wire.NoOutput ||
		h[6] != 1<<wire.Point|1<<wire.Visit48 {
		return false
	}
	reset()
	left := region[corner.Entry](inputAddr+48, m)
	right := region[corner.Entry](inputAddr+48+uintptr(16*m), n)
	for i := range left {
		if int(left[i].Row) != i || left[i].Value < -1 || left[i].Value > 3 {
			return false
		}
	}
	for j := range right {
		if int(right[j].Col) != j || right[j].Value < -1 || right[j].Value > 3 {
			return false
		}
	}
	start()
	a, err := corner.New(m, k, left)
	end()
	if err != nil {
		return false
	}
	emitSpace(wire.ReadA, a.Bytes(), 0)
	lo := allocated()
	start()
	b, err := corner.New(k, n, right)
	end()
	if err != nil {
		return false
	}
	emitSpace(wire.ReadB, b.Bytes(), lo)
	prior := make([]int64, n)
	top := allocated()
	for order := range 2 {
		isPoint := (order == 0) == (header[3]&1 == 0)
		*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + top
		clear(prior)
		c := outputCheck{left: left, right: right, k: k, prior: prior}
		var point *corner.PointPlan
		var plan corner.PanelPlan
		var retained int64
		var nw, nz, ns int
		if isPoint {
			put(wire.Point + 1)
			c.height, c.width = 1, n
			start()
			point, err = corner.PreparePoints(a, b)
			end()
			if err != nil {
				return false
			}
			retained = point.Bytes()
			ns = n
		} else {
			put(wire.Visit48 + 1)
			c.height, c.width = 48, 48
			start()
			plan, err = prepareLargePanels(a, b)
			end()
			if err != nil {
				return false
			}
			retained = plan.Bytes()
			nw, nz = plan.WorkLen()
			ns = plan.VisitLen()
		}
		size := 32*nw + 8*ns + 4*nz
		if size > wire.MaxWork {
			return false
		}
		put(uint32(retained))
		put(uint32(size))
		put(allocated() - top)
		w := region[corner.WordSlot](workAddr, nw)
		sums := region[int64](workAddr+uintptr(32*nw), ns)
		z := region[uint32](workAddr+uintptr(32*nw+8*ns), nz)
		guard := region[uint32](workAddr, size/4+1)
		for i := range guard {
			guard[i] = 0xa5a5a5a5
		}
		before := allocated()
		if isPoint {
			fn := c.line
			start()
			err = point.Visit(sums, fn)
			end()
		} else {
			fn := c.segment
			start()
			err = plan.Visit(w, z, sums, fn)
			end()
		}
		if err != nil || allocated() != before || guard[size/4] != 0xa5a5a5a5 ||
			c.bad || c.row != m || c.col != 0 || c.count != uint64(m)*uint64(n) {
			return false
		}
		put64(c.count)
		put64(uint64(prior[n-1]))
		put64(c.total)
	}
	return true
}

func prepareLargePanels(a, b *corner.Matrix) (corner.PanelPlan, error) {
	x, err := corner.PrepareLeftStream(a)
	if err != nil {
		return corner.PanelPlan{}, err
	}
	l, err := x.Split(48)
	if err != nil {
		return corner.PanelPlan{}, err
	}
	y, err := corner.PrepareRightStream(b)
	if err != nil {
		return corner.PanelPlan{}, err
	}
	r, err := y.Split(48)
	if err != nil {
		return corner.PanelPlan{}, err
	}
	return corner.JoinPanels(l, r)
}
