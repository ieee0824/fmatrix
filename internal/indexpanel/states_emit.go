//go:build !armprobe || statesprobe

package indexpanel

import "math/bits"

func (s *stateStage) bitmap(dst []byte, want byte) []byte {
	at := len(dst)
	dst = append(dst, make([]byte, (s.count+7)/8)...)
	for i, v := range s.seen[:s.count] {
		if v == want {
			dst[at+i/8] |= 1 << (i % 8)
		}
	}
	return dst
}

func (s *stateStage) compact(dst []byte) []byte {
	dst = append(dst, byte(s.op))
	if s.op == 2 || s.op == 4 {
		dst = s.bitmap(dst, 3)
	}
	if s.op == 3 || s.op == 4 {
		dst = s.bitmap(dst, 2-s.flip)
	}
	return dst
}

// The sparse program assigns IDs in allocation order. Only the encoder
// needs the permutation between canonical prefixes and physical IDs.
func (s *stateStage) sparse(dst []byte, perm *[256]byte) []byte {
	dst = append(dst, byte(s.splits), byte(s.extra))
	var next [256]byte
	off, added := 0, 0
	for i, v := range s.seen[:s.count] {
		old := perm[i]
		if v == 3 {
			dst = append(dst, old)
			next[off+int(s.flip)] = old
			next[off+1-int(s.flip)] = byte(s.count + added)
			added++
			off += 2
		} else {
			next[off] = old
			off++
		}
	}
	if s.extra != 0 {
		for i, v := range s.seen[:s.count] {
			if v == 2-s.flip {
				dst = append(dst, perm[i])
			}
		}
	}
	*perm = next
	return dst
}

func (c stateColumns) emit(path statePath, ids []byte, o StateOptions) *StateTables {
	p := &StateTables{m: c.m, k: len(c.col), sparse: o.Sparse, byteRows: o.ByteRows}
	dst := []byte{byte(path.count)}
	codes := make([]uint64, c.m)
	start, width := 0, 0
	var s stateStage
	for _, end := range path.cuts[:path.count] {
		clear(ids)
		var perm [256]byte
		group := path.order[start:int(end)]
		at := len(dst)
		dst = append(dst, byte(len(group)), 0, 0)
		dst = append(dst, group...)
		n := 1
		for i, j := range group {
			if !s.extend(ids, c.col[j], n) {
				panic("infeasible state partition")
			}
			dst[at+3+i] |= s.flip << 7
			if o.Sparse {
				dst = s.sparse(dst, &perm)
			} else {
				dst = s.compact(dst)
			}
			n += s.splits
		}
		dst[at+1] = byte(n - 1)
		p.entries += n
		for i, id := range ids {
			if o.Sparse {
				id = perm[id]
			}
			codes[i] |= uint64(id) << width
		}
		if o.ByteRows {
			width += 8
		} else {
			width += bits.Len(uint(n - 1))
		}
		start = int(end)
	}
	// Give the resident program exactly the declared byte length.
	p.data = make([]byte, len(dst)+(width*c.m+7)/8)
	copy(p.data, dst)
	rows := p.data[len(dst):]
	for i, x := range codes {
		off := i * width
		for x != 0 {
			rows[off/8] |= byte(x << (off % 8))
			take := 8 - off%8
			off += take
			x >>= take
		}
	}
	return p
}
