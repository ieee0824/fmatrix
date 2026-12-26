//go:build arm && armprobe && columns && !indexprobe

package main

import (
	"fmatrix/internal/worddot"
	"fmatrix/lowbit"
	"fmatrix/tools/armprobe/wire"
)

// Internal COL1 stream. Each case has a length in bytes, m,k,n,w and
// method count (uint32), ASCII method codes (uint32), row-major left
// and right bytes, padding to a multiple of four and int32 answers.
const columnMagic = 0x314c4f43

type byteJob struct {
	m, k, n, w int
	a, x       []int8
	want       []int32
}

func loadBytes(pos uintptr, h []uint32) (byteJob, []uint32, bool) {
	m, k, n, w, count := int(h[1]), int(h[2]), int(h[3]), int(h[4]), int(h[5])
	j := byteJob{m: m, k: k, n: n, w: w}
	if m <= 0 || k <= 0 || n <= 0 || worddot.PanelLen(w) == 0 || count <= 0 || count > 32 ||
		m > (wire.MaxOutput/4-1)/n || m > wire.MaxInput/k || n > wire.MaxInput/k || k > 0x7fffffff>>(w+6) {
		return j, nil, false
	}
	start := 24 + 4*count
	bottom := (start + m*k + k*n + 3) &^ 3
	if bottom+4*m*n != int(h[0]) {
		return j, nil, false
	}
	ids := region[uint32](pos+24, count)
	j.a = region[int8](pos+uintptr(start), m*k)
	j.x = region[int8](pos+uintptr(start+m*k), k*n)
	j.want = region[int32](pos+uintptr(bottom), m*n)
	limit := 1 << (w - 1)
	for _, v := range j.a {
		if int(v) < -limit || int(v) >= limit {
			return j, nil, false
		}
	}
	return j, ids, true
}

func (j *byteJob) execute(which uint32) bool {
	m, k, n, w := j.m, j.k, j.n, j.w
	var l *worddot.Planes
	var a *lowbit.Left
	var sparse *worddot.Sparse
	var masks *worddot.Masks
	var err error
	var retained, size, group, lanes int
	var stats worddot.TreeStats
	mode := worddot.Direct
	reset()
	switch which {
	case 'B', 'P', 'U', 'Q':
		start()
		end()
		retained = len(j.a)
		if which == 'P' || which == 'Q' {
			size = min(k, worddot.PanelLen(w))
		}
		if which == 'U' && n > 2 {
			size = (2*k + 3) / 4
		}
	case 'L', 'V', 'Y':
		if which == 'V' && n != 1 {
			return false
		}
		start()
		a, err = lowbit.PackLeft(j.a, m, k, w)
		end()
		if err != nil {
			return false
		}
		retained = int(a.Bytes())
	case '1', '4', '5', '8', '9':
		g := int(which - '0')
		minimize := g == 5 || g == 9
		if minimize {
			g--
		}
		start()
		masks, err = worddot.PackMasks(j.a, m, k, w, g, minimize)
		end()
		if err != nil {
			return false
		}
		retained, size = masks.Bytes(), masks.WorkLen()
	case 't', 'u', 'v', 'w':
		g := mapGroup(which)
		capacity := 4096
		if which == 'w' {
			capacity = 2048
		}
		start()
		masks, err = worddot.PackMasksLimit(j.a, m, k, w, g, true, capacity)
		end()
		if err != nil {
			return false
		}
		retained, size = masks.Bytes(), 2*masks.WorkLen()
	case 'r':
		if w != 4 {
			return false
		}
		start()
		masks, err = worddot.PackCached(j.a, m, k, 4096)
		end()
		if err != nil {
			return false
		}
		retained, size = masks.Bytes(), masks.WorkLen()
	case 'C':
		start()
		sparse = worddot.SparseRows(j.a, m, k)
		end()
		retained = sparse.Bytes()
	case 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'i', 'j', 'k', 'l', 'R', 'A', 'S', 'D', 'G', 'F', 'M', 'H', 'K', 'I', 'J', 'E', 'X', 'Z':
		group, lanes = 4, 1
		if which == 'c' || which == 'd' {
			group = 8
		}
		if which == 'b' || which == 'd' {
			lanes = 2
		}
		q := worddot.PanelLen(w)
		if which < 'a' {
			group = 8
			switch which {
			case 'A':
				mode = worddot.Anchor
			case 'S':
				mode = worddot.Signed
			case 'D', 'G':
				mode = worddot.Dyadic
			case 'F':
				mode = worddot.First
			case 'M', 'E':
				mode = worddot.Median
			case 'H', 'K', 'I', 'J', 'X':
				mode = worddot.Budget
			}
		}
		if which >= 'e' {
			group, lanes = 8, 2
			switch which {
			case 'e', 'i':
				q = 32
			case 'f', 'j':
				q = 64
			case 'g', 'k':
				q = 96
			}
		}
		if which == 'X' {
			start()
			l, err = worddot.PackExcept(j.a, m, k, w, q)
			end()
		} else if which == 'H' || which == 'I' {
			start()
			l, err = worddot.PackBudget(j.a, m, k, w, q)
			end()
		} else if which == 'K' || which == 'J' {
			start()
			l, err = worddot.PackLevels(j.a, m, k, w, q)
			end()
		} else if mode >= worddot.First {
			start()
			l, err = worddot.PackCentered(j.a, m, k, w, q)
			end()
		} else {
			start()
			l, err = worddot.PackPanel(j.a, m, k, w, q, which >= 'i')
			end()
		}
		if err != nil {
			return false
		}
		retained = l.Bytes()
		size = l.WorkLen(group)
	default:
		return false
	}
	if size < 0 || size > wire.MaxWork/4 {
		return false
	}
	top := allocated()
	buf := region[uint32](workAddr, size+1)
	out := region[int32](outputAddr, m*n+1)
	for i := range buf {
		buf[i] = 0xbcbcbcbc
	}
	for i := range out {
		out[i] = 0x41414141
	}
	dst, work := out[:m*n:m*n], buf[:size:size]
	switch which {
	case 'B':
		start()
		worddot.Bytes(dst, j.a, j.x, m, k, n)
		end()
	case 'U':
		b := region[int8](workAddr, size*4)
		start()
		worddot.Unrolled(dst, j.a, j.x, m, k, n, b)
		end()
	case 'P', 'Q':
		start()
		worddot.BytePairs(dst, j.a, j.x, m, k, n, w, work, which == 'Q')
		end()
	case 'L', 'Y':
		var b *lowbit.Right
		width := 8
		if which == 'Y' {
			width = 2
		}
		start()
		b, err = lowbit.PackRight(j.x, k, n, width)
		if err == nil {
			err = a.Mul(dst, b)
		}
		end()
	case 'V':
		start()
		err = a.MulVec(dst, j.x)
		end()
	case 'C':
		start()
		err = sparse.Mul(dst, j.x, n)
		end()
	case '1', '4', '5', '8', '9', 'r':
		start()
		err = masks.Mul(dst, j.x, n, work)
		end()
	case 't', 'u', 'v', 'w':
		start()
		err = masks.MulTwoPairs(dst, j.x, n, work)
		end()
	case 'I', 'J', 'E', 'X', 'Z':
		start()
		stats, err = l.MulFour(dst, j.x, n, mode, work)
		end()
	case 'R', 'A', 'S', 'D', 'G', 'F', 'M', 'H', 'K':
		start()
		stats, err = l.MulTree(dst, j.x, n, 4, mode, which == 'G', work)
		end()
	default:
		start()
		err = l.Mul(dst, j.x, n, group, lanes, work)
		end()
	}
	delta := allocated() - top
	if err != nil || (which != 'L' && which != 'Y' && delta != 0) || out[m*n] != 0x41414141 || buf[size] != 0xbcbcbcbc {
		return false
	}
	var bad uint32
	for i, x := range j.want {
		if out[i] != x {
			bad = uint32(i + 1)
			break
		}
	}
	put(which)
	put(uint32(retained))
	put(uint32(size * 4))
	put(top)
	put(delta)
	put(bad)
	put(uint32(stats.Together))
	put(uint32(stats.Split))
	put(uint32(stats.Tables))
	put(uint32(stats.Exceptions))
	if masks != nil {
		terms, cuts := masks.Counts()
		put(uint32(terms))
		put(uint32(cuts))
	}
	return bad == 0
}

func mapGroup(which uint32) int {
	if which == 't' {
		return 1
	}
	if which == 'v' {
		return 8
	}
	return 4
}

func cases() bool {
	h := region[uint32](inputAddr, 4)
	if h[0] != columnMagic || h[1] > wire.MaxInput || h[2] == 0 || h[3] > 1 {
		return false
	}
	pos, limit := uintptr(inputAddr+16), uintptr(inputAddr+h[1])
	for id := range h[2] {
		if pos+24 > limit {
			return false
		}
		info := region[uint32](pos, 6)
		if info[0] < 24 || info[0] > wire.MaxInput || pos+uintptr(info[0]) > limit {
			return false
		}
		j, ids, ok := loadBytes(pos, info)
		if !ok {
			return false
		}
		put(id + 1)
		for i := range ids {
			if h[3] != 0 {
				i = len(ids) - 1 - i
			}
			if !j.execute(ids[i]) {
				return false
			}
		}
		pos += uintptr(info[0])
	}
	return pos == limit
}
