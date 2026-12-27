//go:build !armprobe || localpatchprobe

package indexpanel

import "encoding/binary"

// LocalPatchPlan stores one directory per 256 rows. The main stream
// and all correction records are independent of the scheduling field.
type LocalPatchPlan struct {
	plan *CodePlan
}

func (q *LocalPatchPlan) Bytes() int    { return q.plan.Bytes() }
func (q *LocalPatchPlan) WorkLen4() int { return q.plan.WorkLen4() }

func (q *LocalPatchPlan) layout() (CodeMode, int) {
	v := q.plan.data[0]
	return CodeMode(v & 15), int(v>>4) * 256
}

// Counts gives the number of one-column and two/three-column fixes.
func (q *LocalPatchPlan) Counts() (int, int) {
	mode, _ := q.layout()
	if mode == CodeWide {
		return 0, 0
	}
	tail := q.plan.data[1+codePayload(mode, q.plan.m):]
	single, other := 0, 0
	for len(tail) > 0 {
		a, b := localSizes(tail)
		single += a / 2
		other += b / 4
		tail = tail[4+a+b:]
	}
	return single, other
}

func localSizes(tail []byte) (int, int) {
	return 2 * int(binary.LittleEndian.Uint16(tail)), 4 * int(binary.LittleEndian.Uint16(tail[2:]))
}

// PackLocalPatch permits windows of one to fifteen 256-row groups.
// Zero finishes the entire regular scan before applying any corrections.
// The size in bytes does not change with the window.
func PackLocalPatch(a []int8, m, k int, mode CodeMode, blocks, maxPatches int) (*LocalPatchPlan, error) {
	if (mode != Code16Side && mode != Code24) || blocks < 0 || blocks > 15 {
		return nil, ErrShape
	}
	src, err := PackCode16(a, m, k, mode, maxPatches)
	if err != nil {
		return nil, err
	}
	if src.Mode() == CodeWide {
		return &LocalPatchPlan{src}, nil
	}
	regular := codePayload(mode, m)
	f, p := src.Patches()
	patches := src.data[9+regular+4*f:]
	fixes := src.data[9+regular : 9+regular+4*f]
	// Count raw singleton records. For an uncovered set containing
	// column 127, move that value to the primary bias. This avoids
	// recycling slot 255 while subsequent tiles still need its sum.
	short := 0
	for at := 0; at < len(patches); at += 9 {
		if patches[at+7] >= 127 {
			short++
		}
	}
	data := make([]byte, 1+regular+4*((m+255)/256)+2*(f+short)+4*(p-short))
	data[0] = byte(mode) | byte(blocks)<<4
	copy(data[1:], src.data[9:9+regular])
	tail := data[1+regular:]
	var big [4 * 256]byte
	for base := 0; base < m; base += 256 {
		counts := tail[:4]
		tail = tail[4:]
		n1, n3 := 0, 0
		single := func(row int, col byte) {
			tail[0], tail[1] = byte(row), col
			n1++
			tail = tail[2:]
		}
		for len(fixes) > 0 {
			tag := binary.LittleEndian.Uint32(fixes)
			row := int(tag >> 1)
			if row-base >= 256 {
				break
			}
			single(row, 1+126*byte(tag&1))
			fixes = fixes[4:]
		}
		for len(patches) > 0 {
			row := int(binary.LittleEndian.Uint32(patches))
			if row-base >= 256 {
				break
			}
			cols := patches[4:9]
			x, y := suffixIndex(cols[0]), suffixIndex(cols[1])
			x, y = min(x, y), max(x, y)
			// There are at least 3 real columns. If the third is Z
			// the set is already representable as the ordered pair
			// of the first two singleton slots, so it cannot occur.
			if cols[2] >= 127 {
				panic("covered triple in residual stream")
			}
			if cols[3] == 127 || cols[4] == 127 {
				if mode == Code16Side {
					x, y = y, x
				} else {
					data[1+2*m+row] = 1
				}
			}
			data[1+2*row], data[2+2*row] = x, y
			if cols[3] >= 127 {
				single(row, cols[2])
			} else {
				last := byte(246)
				if cols[4] < 127 {
					last = suffixIndex(cols[4])
				}
				pos := 4 * n3
				big[pos], big[pos+1], big[pos+2], big[pos+3] = byte(row), suffixIndex(cols[2]), suffixIndex(cols[3]), last
				n3++
			}
			patches = patches[9:]
		}
		binary.LittleEndian.PutUint16(counts, uint16(n1))
		binary.LittleEndian.PutUint16(counts[2:], uint16(n3))
		copy(tail, big[:4*n3])
		tail = tail[4*n3:]
	}
	if len(fixes)+len(patches)+len(tail) != 0 {
		panic("incorrect patch length")
	}
	return &LocalPatchPlan{&CodePlan{m, data}}, nil
}

func localScanGo(dst []int32, w []uint32, rows, bias []byte) {
	for i := 0; i < len(rows)/2; i++ {
		x, y := int(rows[2*i]), int(rows[2*i+1])
		b := 0
		if len(bias) > 0 {
			b = int(bias[i])
		} else if x > y {
			b = 1
		}
		sum := roundAdd(roundEntry(w, x), roundEntry(w, y), false)
		projectStore(dst[4*i:], roundAdd(sum, roundEntry(w, 256+b), false))
	}
}

func localAddGo(dst []int32, b []int8, w []uint32, one, many []byte) {
	for i := 0; i < len(one); i += 2 {
		row, col := 4*int(one[i]), 4*int(one[i+1])
		for j := range 4 {
			dst[row+j] += int32(b[col+j])
		}
	}
	for i := 0; i < len(many); i += 4 {
		row := 4 * int(many[i])
		v := uint64(0)
		for _, slot := range many[i+1 : i+4] {
			v = roundAdd(v, roundEntry(w, int(slot)), false)
		}
		for j := range 4 {
			dst[row+j] += int32(int16(v >> (16 * j)))
		}
	}
}

func (q *LocalPatchPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.plan == nil || len(dst) != 4*q.plan.m || len(b) != 512 || len(w) < q.WorkLen4() {
		return ErrShape
	}
	mode, size := q.layout()
	if mode == CodeWide {
		return q.plan.Mul4(dst, b, w)
	}
	m := q.plan.m
	if size == 0 {
		size = m
	}
	rows := q.plan.data[1 : 1+2*m]
	tail := q.plan.data[1+codePayload(mode, m):]
	var flags []byte
	if mode == Code24 {
		flags = q.plan.data[1+2*m : 1+3*m]
	}
	native := codeBuildNative(w, b, mode)
	if !native {
		codeBuildGo(w, b, false)
	}
	for lo := 0; lo < m; lo += size {
		hi := min(lo+size, m)
		out, main := dst[4*lo:4*hi], rows[2*lo:2*hi]
		var bias []byte
		if flags != nil {
			bias = flags[lo:hi]
		}
		if !native || !localScanNative(out, w, main, bias) {
			localScanGo(out, w, main, bias)
		}
		for offset := lo; offset < hi; offset += 256 {
			a, c := localSizes(tail)
			one, many := tail[4:4+a], tail[4+a:4+a+c]
			tail = tail[4+a+c:]
			if a+c != 0 {
				group := dst[4*offset : 4*min(offset+256, hi)]
				if !native || !localAddNative(group, b, w, one, many) {
					localAddGo(group, b, w, one, many)
				}
			}
		}
	}
	return nil
}
