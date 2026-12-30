package orbit

// Count only components containing a real edge. Isolated vertices
// have no coefficient transfer on this axis.
type twinAxisSize struct {
	edges, roots int32
}

const (
	twinPairs = iota // original two int32s per edge
	twinBreadth
	twinChain
	twinAscending
	twinDescending
	twinAxisKind = 7
	twinNegative = 8
	twinMixed    = 16
)

func (a twinAxisSize) bytes(d int, mode uint8) int {
	l, k := int(a.edges), int(a.roots)
	if l == 0 {
		return 0
	}
	z := 0
	switch mode & twinAxisKind {
	case twinPairs:
		return 8 * l
	case twinChain:
		z = (l + 1) * twinByteWidth(d)
	case twinBreadth:
		_, r := twinMonoSize(d, k)
		z = l*twinByteWidth(d) + r + twinBitBytes(k+2*l-1)
	}
	if mode&twinMixed != 0 {
		z += twinBitBytes(l)
	}
	return z
}

// Goals are sequential traversal and one copy of each active label.
// Nonroot labels have fixed width for the two synchronized scans.
// Every root has children. In execution order, first uses of the
// roots occur in increasing physical order, even on the column side.
func twinPackAxis(d int, steps []twinStep, col bool) (twinAxisSize, uint8, []byte) {
	l := len(steps)
	if l == 0 {
		return twinAxisSize{}, 0, nil
	}
	parent := make([]int, d) // signed, one based
	head, next := make([]int, d), make([]int, d)
	chain, neg := true, 0
	for _, e := range steps {
		child, up := int(e.dst), int(e.src)
		if up < 0 {
			neg++
			up = -up
		}
		up--
		if col {
			child, up = up, child
		}
		parent[child] = up + 1
		if e.src < 0 {
			parent[child] = -parent[child]
		}
		if head[up] != 0 {
			chain = false
		}
		next[child], head[up] = head[up], child+1
	}

	order := make([]int, 0, min(d, 2*l))
	for i := range d {
		v := i
		if col {
			v = d - 1 - i
		}
		if parent[v] == 0 && head[v] != 0 {
			order = append(order, v)
		}
	}
	k := len(order)
	for i := 0; i < len(order); i++ {
		for x := head[order[i]]; x != 0; x = next[x-1] {
			order = append(order, x-1)
		}
	}
	asc, desc := true, true
	for i, v := range order {
		head[v] = i // reuse as inverse breadth order
		asc, desc = asc && v == i, desc && v == d-1-i
	}
	mode := uint8(twinBreadth)
	if chain && k == 1 {
		switch {
		case asc:
			mode = twinAscending
		case desc:
			mode = twinDescending
		default:
			mode = twinChain
		}
	}
	if neg == l {
		mode |= twinNegative
	} else if neg > 0 {
		mode |= twinMixed
	}
	a := twinAxisSize{int32(l), int32(k)}
	n := a.bytes(d, mode)
	if n >= 8*l {
		out := make([]byte, 8*l)
		for i, e := range steps {
			twinPut(out[8*i:], 4, uint64(e.dst))
			twinPut(out[8*i+4:], 4, uint64(e.src))
		}
		return a, twinPairs, out
	}
	out := make([]byte, n)
	w := twinByteWidth(d)
	if mode&twinAxisKind == twinChain {
		for i, v := range order {
			twinPut(out[i*w:], w, uint64(v))
		}
	}
	var marks []byte
	if mode&twinAxisKind == twinBreadth {
		for i, v := range order[k:] {
			twinPut(out[i*w:], w, uint64(v))
		}
		roots := twinMonotone(out[l*w:], d, k)
		for i := range k {
			at := i
			if col {
				at = k - 1 - i
			}
			roots.put(i, order[at])
		}
		_, r := twinMonoSize(d, k)
		marks = out[l*w+r:]
	}
	for i := range l {
		j := i
		if col {
			j = l - 1 - i
		}
		p := parent[order[k+j]]
		if p < 0 {
			if mode&twinMixed != 0 {
				twinMark(out[n-twinBitBytes(l):], i)
			}
			p = -p
		}
		if marks != nil {
			// A nondecreasing sequence of parent ranks. Reverse
			// both axes of the bitmap for a bottom-up scan.
			r := head[p-1]
			if col {
				r = k + l - 1 - r
			}
			twinMark(marks, r+i)
		}
	}
	return a, mode, out
}

func twinChainID(b []byte, d int, mode uint8, i int) int {
	switch mode & twinAxisKind {
	case twinAscending:
		return i
	case twinDescending:
		return d - 1 - i
	}
	w := twinByteWidth(d)
	return int(twinGet(b[w*i:], w))
}

func twinTransfer(v []int64, width, dst, src int, neg bool) {
	if width == 1 {
		if neg {
			v[dst] -= v[src]
		} else {
			v[dst] += v[src]
		}
		return
	}
	y, x := v[dst*width:][:width], v[src*width:][:width]
	if neg {
		for i, z := range x {
			y[i] -= z
		}
	} else {
		for i, z := range x {
			y[i] += z
		}
	}
}

func (a twinAxisSize) apply(b []byte, d int, mode uint8, v []int64, width int, col bool) {
	l, k := int(a.edges), int(a.roots)
	if l == 0 {
		return
	}
	kind := mode & twinAxisKind
	if kind == twinPairs {
		for i := range l {
			dst := int(twinGet(b[8*i:], 4))
			src := int(int32(twinGet(b[8*i+4:], 4)))
			if src > 0 {
				twinTransfer(v, width, dst, src-1, false)
			} else {
				twinTransfer(v, width, dst, -src-1, true)
			}
		}
		return
	}
	var signs []byte
	if mode&twinMixed != 0 {
		signs = b[len(b)-twinBitBytes(l):]
	}
	if kind != twinBreadth {
		start, delta := 0, 1
		if col {
			start, delta = l, -1
		}
		prev := twinChainID(b, d, mode, start)
		for i := range l {
			start += delta
			next := twinChainID(b, d, mode, start)
			twinTransfer(v, width, next, prev, mode&twinNegative != 0 || signs != nil && twinMarked(signs, i))
			prev = next
		}
		return
	}

	w := twinByteWidth(d)
	roots := twinMonotone(b[l*w:], d, k)
	_, r := twinMonoSize(d, k)
	marks := twinOnes{b: b[l*w+r:]}
	at, prev, up := 0, -1, 0
	for i := range l {
		p, j := marks.next()-i, i
		if col {
			p, j = k+l-1-p, l-1-i
		}
		if p != prev {
			if p < k {
				up = roots.get(at)
				at++
			} else {
				up = int(twinGet(b[w*(p-k):], w))
			}
			prev = p
		}
		child := int(twinGet(b[w*j:], w))
		dst, src := child, up
		if col {
			dst, src = src, dst
		}
		twinTransfer(v, width, dst, src, mode&twinNegative != 0 || signs != nil && twinMarked(signs, i))
	}
}
