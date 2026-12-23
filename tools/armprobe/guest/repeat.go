//go:build arm && armprobe && !columns

package main

import (
	"unsafe"

	"fmatrix/corner"
	"fmatrix/internal/intproduct"
	"fmatrix/tools/armprobe/wire"
)

// Keep the same prepared left objects live across every right operand.
// All input copies in a suite have been checked for byte equality by
// the host. Only the first A is read on the guest. All later allocations
// are reset to the exact same location before processing a different B.
type fixedLeft struct {
	panels    [wire.Visit48 - wire.Panel24 + 1]*corner.Panels
	stream    *corner.Stream
	pos       *corner.PositionLeft
	intervals *corner.OverlapLeft
	entries   []corner.Entry
	table     []int64
}

func readFixed(pos uintptr, rows, cols, count int, dense bool) (*corner.Matrix, []int32, bool) {
	var matrix *corner.Matrix
	var raw []int32
	var err error
	if dense {
		raw = region[int32](pos, rows*cols)
		start()
		matrix, err = corner.Pack(raw, rows, cols)
		end()
	} else {
		src := region[corner.Entry](pos, count)
		start()
		matrix, err = corner.New(rows, cols, src)
		end()
	}
	return matrix, raw, err == nil && matrix.Count() == count
}

func emitSpace(tag int, size int64, lo uint32) {
	put(uint32(tag))
	put(uint32(size))
	put(allocated() - lo)
}

func (h *fixedLeft) compile(a *corner.Matrix, x []int32, k int, mask uint32) bool {
	for method := range wire.Methods {
		if mask&(1<<method) == 0 {
			continue
		}
		lo := allocated()
		var size int64
		var err error
		switch method {
		case wire.Panel24, wire.Panel48, wire.Panel96, wire.Panel192, wire.Visit48:
			slot := method - wire.Panel24
			limit := panelWidth(method)
			start()
			s, e := corner.PrepareLeftStream(a)
			if e == nil {
				h.panels[slot], e = s.Split(limit)
			}
			end()
			if e != nil {
				return false
			}
			size = h.panels[slot].Bytes()
		case wire.Stream:
			start()
			h.stream, err = corner.PrepareLeftStream(a)
			end()
			if err != nil {
				return false
			}
			size = h.stream.Bytes()
		case wire.Position:
			start()
			h.pos, err = corner.PreparePositionLeft(a)
			end()
			if err != nil {
				return false
			}
			size = h.pos.Bytes()
		case wire.Overlap:
			start()
			h.intervals, err = corner.PrepareOverlapLeft(a)
			end()
			if err != nil {
				return false
			}
			size = h.intervals.Bytes()
		case wire.Left:
			start()
			h.entries = a.Entries(nil)
			end()
			size = int64(cap(h.entries)) * 16
		case wire.Table:
			if len(x) == 0 || len(x) > wire.MaxWork/8 {
				return false
			}
			start()
			h.table = intproduct.Suffixes(x, k)
			end()
			size = int64(cap(h.table)) * 8
		default:
			continue
		}
		emitSpace(method+1, size, lo)
	}
	return true
}

func packetBytes(m, k, z int, dense bool) int {
	if dense {
		if m <= 0 || k <= 0 || m > wire.MaxInput/4/k {
			return -1
		}
		return 4 * m * k
	}
	if z < 0 || z > wire.MaxInput/16 {
		return -1
	}
	return z * 16
}

func repeat(header []uint32) bool {
	var addresses [64]uintptr
	count := int(header[2])
	if count <= 0 || count > len(addresses) {
		return false
	}
	reverse := header[3]&1 != 0
	pos := uintptr(inputAddr + 16)
	limit := uintptr(inputAddr + header[1])
	first := region[uint32](pos, 8)
	m, k, za := int(first[1]), int(first[2]), int(first[4])
	dense := first[7] == wire.DenseInput
	aBytes := packetBytes(m, k, za, dense)
	mask := first[6]
	if m <= 0 || k <= 0 || aBytes < 0 || first[7] > wire.DenseInput || mask == 0 || mask>>wire.Methods != 0 {
		return false
	}
	for i := range count {
		if pos+32 > limit {
			return false
		}
		h := region[uint32](pos, 8)
		n := int(h[3])
		if h[1] != first[1] || h[2] != first[2] || h[4] != first[4] || h[6] != mask || h[7] != first[7] ||
			n <= 0 || m > (wire.MaxOutput/8-1)/n {
			return false
		}
		bBytes := packetBytes(k, n, int(h[5]), dense)
		if bBytes < 0 || int(h[0]) != 32+aBytes+bBytes+8*m*n || pos+uintptr(h[0]) > limit {
			return false
		}
		addresses[i] = pos
		pos += uintptr(h[0])
	}
	if pos != limit {
		return false
	}
	reset()
	a, x, ok := readFixed(addresses[0]+32, m, k, za, dense)
	if !ok {
		return false
	}
	emitSpace(wire.ReadA, a.Bytes(), 0)
	var held fixedLeft
	if !held.compile(a, x, k, mask) {
		return false
	}
	leftTop := allocated()
	for order := range count {
		i := order
		if reverse {
			i = count - 1 - i
		}
		pos = addresses[i]
		h := region[uint32](pos, 8)
		n := int(h[3])
		put(uint32(i + 1))
		*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + leftTop
		b, y, ok := readFixed(pos+32+uintptr(aBytes), k, n, int(h[5]), dense)
		if !ok {
			return false
		}
		emitSpace(wire.ReadB, b.Bytes(), leftTop)
		endAt := pos + uintptr(h[0])
		want := region[int64](endAt-uintptr(8*m*n), m*n)
		j := job{m: m, k: k, n: n, a: a, b: b, x: x, y: y, held: &held}
		dst := region[int64](outputAddr, m*n+1)
		top := allocated()
		for ix := range wire.Methods {
			which := ix
			if reverse {
				which = wire.Methods - 1 - ix
			}
			if mask&(1<<which) == 0 {
				continue
			}
			*(*uint32)(unsafe.Pointer(uintptr(cursor))) = arena + top
			for u := range dst {
				dst[u] = 0x051a051a051a051a
			}
			put(uint32(which + 1))
			mem, ok := j.execute(which, dst[:len(want):len(want)])
			if !ok || dst[len(want)] != 0x051a051a051a051a {
				return false
			}
			for u, value := range want {
				if dst[u] != value {
					return false
				}
			}
			put(mem.retained)
			put(mem.work)
			put(mem.arena)
			if which == wire.Stream || which >= wire.Panel24 && which <= wire.Visit48 {
				put(mem.side[1])
				put(mem.space[1])
			}
		}
	}
	return true
}
