// Package tritparent selects earlier outputs for a single 128-column ternary
// panel. Its prices count ARMv6 kernel instructions, without caller overhead.
package tritparent

import (
	"encoding/binary"
	"errors"
	"math/bits"
)

const (
	window  = 256
	maxRows = 4096
)

// ErrInput indicates a bad shape or a coefficient outside {-1,0,+1}.
var ErrInput = errors.New("tritparent: expected 1..4096 rows of 128 trits")

// Plan describes one original-order, four-output reader. Left, Table and
// Peak are byte counts (retained stream, right scratch and largest row).
// A non-nil Hints slice contains one little-endian uint16 distance per row.
// It borrows workspace storage until the next search on that workspace.
type Plan struct {
	Hints              []byte
	Left, Table, Peak  int
	Right, Scan, Total int
	Terms, Refs        int
}

// List prices the R16 readers and the two R19 readers. Escape uses no hints.
// EscapeRef shares exactly Ref2.Hints. Its encoder drops long differences,
// so its Refs and Terms can differ from the values in Ref2.
type List struct {
	Ref2, Ref4, Escape, EscapeRef Plan
	Nonzero                       int
}

// Each bit is the presence of a positive or negative coefficient.
type mask struct {
	p0, n0, p1, n1 uint64
}

// Workspace is ready at its zero value. Reuse it sequentially and copy any
// selected hints before reusing it. No part of the input is retained.
type Workspace struct {
	ring       [window]mask
	weight     [window]uint8
	ref2, ref4 [2 * maxRows]byte
}

func encode(row []int8) (mask, int) {
	_ = row[127]
	var r mask
	for j := range 64 {
		x, y := uint8(row[j]), uint8(row[j+64])
		if x+1 > 2 || y+1 > 2 {
			return mask{}, -1
		}
		r.p0 |= uint64((x+1)>>1) << j
		r.n0 |= uint64(x>>7) << j
		r.p1 |= uint64((y+1)>>1) << j
		r.n1 |= uint64(y>>7) << j
	}
	return r, bits.OnesCount64(r.p0|r.n0) + bits.OnesCount64(r.p1|r.n1)
}

type match struct {
	t, d int // number of terms, then backward distance (0 for a literal)
}

// Literal search in R16 order. On equal distances the first parent wins.
func (w *Workspace) all(r mask, n, i int) (match, match) {
	l, h := match{n, 0}, match{n, 0}
	for d := 1; d <= min(window, i); d++ {
		q := w.ring[(i-d)&255]
		a, b, c, e := r.p0^q.p0, r.n0^q.n0, r.p1^q.p1, r.n1^q.n1
		x := bits.OnesCount64(a) + bits.OnesCount64(b) + bits.OnesCount64(c) + bits.OnesCount64(e)
		y := bits.OnesCount64(a|b) + bits.OnesCount64(c|e)
		if x < l.t {
			l = match{x, d}
		}
		if y < h.t {
			h = match{y, d}
		}
		if x == 0 {
			break
		}
	}
	if n-l.t < 2 {
		l = match{n, 0}
	}
	if n-h.t < 2 {
		h = match{n, 0}
	}
	return l, h
}

// foldedCount returns the exact number of bits below limit, and any value
// >= limit otherwise. A collision between the two halves of the row has
// to be counted twice, but only when the projected count still qualifies.
func foldedCount(u, v uint64, limit int) int {
	if u|v == 0 {
		return 0
	}
	n := bits.OnesCount64(u | v)
	if n < limit && u&v != 0 {
		n += bits.OnesCount64(u & v)
	}
	return n
}

// Search both distances. At all times bestH <= bestL. A previous weight q
// can improve either incumbent only when n-bestL < q < n+bestL. Both this
// inequality and tie priority are strict. Weight zero also marks a duplicate
// whose newer, equal copy remains in the window at least as long.
func (w *Workspace) nearest(r mask, n, i int, fold bool) (match, match) {
	l, h := match{n, 0}, match{n, 0}
	if n < 2 {
		return l, h
	}
	bestL, bestH := n-1, n-1
	for d := 1; d <= min(window, i); d++ {
		k := (i - d) & 255
		q := int(w.weight[k])
		if uint(q-n+bestL-1) >= uint(2*bestL-1) {
			continue
		}
		s := w.ring[k]
		a, b, c, e := r.p0^s.p0, r.n0^s.n0, r.p1^s.p1, r.n1^s.n1
		u, v := a|b, c|e
		if u|v == 0 {
			w.weight[k] = 0
			return match{0, d}, match{0, d}
		}
		if bestL == 1 {
			continue
		}
		var y int
		if fold {
			y = foldedCount(u, v, bestL)
		} else {
			y = bits.OnesCount64(u) + bits.OnesCount64(v)
		}
		if y >= bestL {
			continue
		}
		if y < bestH {
			bestH = y
			h = match{y, d}
		}
		// Only sign reversals need a second count. When one row has no
		// zeros, the number of single changes is exactly |n-q|.
		x := 0
		if n == 128 || q == 128 {
			x = 2*y - (128 - min(n, q))
		} else if fold {
			x = y + foldedCount(a&b, c&e, bestL-y)
		} else {
			x = y + bits.OnesCount64(a&b) + bits.OnesCount64(c&e)
		}
		if x < bestL {
			bestL = x
			l = match{x, d}
		}
	}
	return l, h
}

func (p *Plan) addRef(i int, e match) {
	binary.LittleEndian.PutUint16(p.Hints[2*i:], uint16(e.d))
	row := 1 + 2*e.t
	if e.d != 0 {
		p.Refs++
		row++
	}
	p.Left += row
	p.Peak = max(p.Peak, row)
	p.Terms += e.t
}

func (p *Plan) finishRef(m int) {
	p.Scan = 4 + 13*m + 5*p.Refs + 4*p.Terms
	p.Total = p.Right + p.Scan
}

func newEscape(hints []byte) Plan {
	return Plan{Hints: hints, Table: 2048, Right: 616, Scan: 5}
}

func (p *Plan) addEscape(n int, e match) {
	if e.d != 0 && e.t <= 30 && e.t < n {
		p.Refs++
		p.Terms += e.t
		p.Left += 2 + e.t
		p.Peak = max(p.Peak, 2+e.t)
		if e.t == 0 {
			p.Scan += 10
		} else {
			p.Scan += 19 + 5*e.t
		}
		return
	}
	size := min(32, 1+n)
	p.Terms += n
	p.Left += size
	p.Peak = max(p.Peak, size)
	if n < 32 {
		p.Scan += 16 + 5*n
	} else {
		p.Scan += 54 + 7*n
	}
}

// Search exactly reproduces both R16 hint streams and the R19 pricing
// based on them. A is row-major, with m rows of 128 signed trits.
func (w *Workspace) Search(a []int8, m int) (List, error) {
	return w.search(a, m, false, false)
}

// SearchAll is the unscreened control, including R16's exact-match stop.
func (w *Workspace) SearchAll(a []int8, m int) (List, error) {
	return w.search(a, m, true, false)
}

// SearchFold first tests 64 projected bits, then resolves collisions only
// for possible improvements. Its return value is identical to Search.
func (w *Workspace) SearchFold(a []int8, m int) (List, error) {
	return w.search(a, m, false, true)
}

func (w *Workspace) search(a []int8, m int, full, fold bool) (List, error) {
	if w == nil || m < 1 || m > maxRows || len(a) != 128*m {
		return List{}, ErrInput
	}
	var l List
	l.Ref2 = Plan{Hints: w.ref2[: 2*m : 2*m], Table: 2048, Right: 616}
	l.Ref4 = Plan{Hints: w.ref4[: 2*m : 2*m], Table: 4096, Right: 1203}
	l.Escape = newEscape(nil)
	l.EscapeRef = newEscape(l.Ref2.Hints)
	for i := range m {
		r, n := encode(a[i*128 : i*128+128])
		if n < 0 {
			return List{}, ErrInput
		}
		l.Nonzero += n
		var x, y match
		if full {
			x, y = w.all(r, n, i)
		} else {
			x, y = w.nearest(r, n, i, fold)
		}
		// Insert only after testing the row exactly 256 positions back.
		w.ring[i&255], w.weight[i&255] = r, uint8(n)
		l.Ref2.addRef(i, x)
		l.Ref4.addRef(i, y)
		l.Escape.addEscape(n, match{n, 0})
		l.EscapeRef.addEscape(n, x)
	}
	l.Ref2.finishRef(m)
	l.Ref4.finishRef(m)
	l.Escape.Total = l.Escape.Right + l.Escape.Scan
	l.EscapeRef.Total = l.EscapeRef.Right + l.EscapeRef.Scan
	return l, nil
}

// SearchEscape chooses parents for the 1-byte reader alone. In contrast
// to Search().EscapeRef it also accepts a one-term improvement if it fits.
// This can change the hints and output traffic, but cannot increase the
// reader's retained size or kernel instruction count.
func (w *Workspace) SearchEscape(a []int8, m int) (Plan, error) {
	if w == nil || m < 1 || m > maxRows || len(a) != 128*m {
		return Plan{}, ErrInput
	}
	p := newEscape(w.ref2[: 2*m : 2*m])
	for i := range m {
		r, n := encode(a[128*i : 128*i+128])
		if n < 0 {
			return Plan{}, ErrInput
		}
		e := w.shortest(r, n, i)
		binary.LittleEndian.PutUint16(p.Hints[2*i:], uint16(e.d))
		w.ring[i&255], w.weight[i&255] = r, uint8(n)
		p.addEscape(n, e)
	}
	p.Total = p.Right + p.Scan
	return p, nil
}

func (w *Workspace) shortest(r mask, n, i int) match {
	e := match{n, 0}
	if n == 0 {
		return e
	}
	best := min(31, n)
	for d := 1; d <= min(window, i); d++ {
		k := (i - d) & 255
		if uint(int(w.weight[k])-n+best-1) >= uint(2*best-1) {
			continue
		}
		s := w.ring[k]
		a, b, c, z := r.p0^s.p0, r.n0^s.n0, r.p1^s.p1, r.n1^s.n1
		if a|b|c|z == 0 {
			w.weight[k] = 0
			return match{0, d}
		}
		if best == 1 {
			continue
		}
		t := foldedCount(a|b, c|z, best)
		if t >= best {
			continue
		}
		t += foldedCount(a&b, c&z, best-t)
		if t < best {
			best = t
			e = match{t, d}
		}
	}
	return e
}
