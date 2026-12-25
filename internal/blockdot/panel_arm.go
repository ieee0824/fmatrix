//go:build arm.6 && !purego

package blockdot

import (
	"unsafe"

	"fmatrix/colpair"
)

//go:noescape
func dotCSR4(b *int8, items *uint32, count int, dst *lanes)

//go:noescape
func dotPairs4(b *uint32, items *uint32, count int, dst *lanes)

//go:noescape
func dotDirect4(b *int8, items *uint32, count int, dst *lanes)

//go:noescape
func dotDense4(b *uint32, row *int8, groups int, dst *lanes)

//go:noescape
func tableDense4(src *int8, dst *uint32, n int)

//go:noescape
func tableNear4(x, y *int8, dst *uint32, n int)

//go:noescape
func tableShared4(x *int8, pairs *colpair.Pair, dst *uint32, n int)

func wordAligned(s []int8) bool { return len(s) > 0 && uintptr(unsafe.Pointer(&s[0]))&3 == 0 }

func csrPanel(items []uint32, b []int8) (out lanes) {
	if len(items) > 0 {
		if !wordAligned(b) {
			return scalarCSRPanel(items, b)
		}
		dotCSR4(&b[0], &items[0], len(items), &out)
	}
	return
}
func pairPanel(items, buf []uint32) (out lanes) {
	if len(items) > 0 {
		dotPairs4(&buf[0], &items[0], len(items), &out)
	}
	return
}
func directPanel(items []uint32, b []int8) (out lanes) {
	if len(items) > 0 {
		if len(b) < 8 || !wordAligned(b) {
			return scalarDirectPanel(items, b)
		}
		dotDirect4(&b[0], &items[0], len(items), &out)
	}
	return
}
func densePanel(row []int8, buf []uint32) (out lanes) {
	if !wordAligned(row) {
		return scalarDensePanel(row, buf)
	}
	dotDense4(&buf[0], &row[0], len(row)/16, &out)
	return
}

// Read only bytes of this unaligned four-byte row. In the one-cell case
// a call to the general ARM memmove costs more than packing four words.
func rightWord(row []int8) uint32 {
	_ = row[3]
	return uint32(uint8(row[0])) | uint32(uint8(row[1]))<<8 |
		uint32(uint8(row[2]))<<16 | uint32(uint8(row[3]))<<24
}

// alignedCells takes exactly n complete four-row cells. Their 16*n
// input bytes fit in the second half of the 32*n-byte output table.
// At cell i the gap between read and write cursors is 16*(n-i).
// Both ARM readers store only 16 bytes before loading their other two
// rows. The second store ends no later than the next unread cell.
func alignedCells(b []int8, buf []uint32) []int8 {
	if wordAligned(b) {
		return b
	}
	tail := buf[len(b)/4 : len(b)/2]
	scratch := unsafe.Slice((*int8)(unsafe.Pointer(&tail[0])), len(b))
	if len(b) == 16 {
		_ = tail[3]
		tail[0], tail[1] = rightWord(b), rightWord(b[4:])
		tail[2], tail[3] = rightWord(b[8:]), rightWord(b[12:])
	} else {
		copy(scratch, b)
	}
	return scratch
}

func denseTable(b []int8, buf []uint32) {
	src := alignedCells(b, buf)
	tableDense4(&src[0], &buf[0], len(b)/16)
}
func formPanel(x, y []int8, buf []uint32) {
	if !wordAligned(x) || !wordAligned(y) {
		scalarPairs(x, y, buf)
		return
	}
	tableNear4(&x[0], &y[0], &buf[0], len(x)/4)
}
func gatherPanel(b []int8, pairs []colpair.Pair, buf []uint32) {
	if !wordAligned(b) {
		scalarGatherPanel(b, pairs, buf)
		return
	}
	n := len(pairs)
	if n > 0 && pairs[n-1].Second < 0 {
		n--
	}
	if n > 0 {
		tableShared4(&b[0], &pairs[0], &buf[0], n)
	}
	scalarGatherPanel(b, pairs[n:], buf[4*n:])
}

//go:noescape
func dotOffsetCSR4(b, items *uint32, count int, dst *lanes)

//go:noescape
func dotOffsetPairs4(b, items *uint32, count int, dst *lanes)

//go:noescape
func tableCSR4(src *int8, dst *uint32, n int)

func offsetPanel(items, buf []uint32, single bool) (out lanes) {
	if len(items) > 0 {
		if single {
			dotOffsetCSR4(&buf[0], &items[0], len(items), &out)
		} else {
			dotOffsetPairs4(&buf[0], &items[0], len(items), &out)
		}
	}
	return
}

func csrTable4(b []int8, buf []uint32) {
	if !wordAligned(b) {
		scalarCSRTable4(b, buf)
		return
	}
	n := len(b) / 16
	if n != 0 {
		tableCSR4(&b[0], &buf[0], n)
	}
	scalarCSRTable4(b[16*n:], buf[8*n:])
}

//go:noescape
func dotPatch4(b, items *uint32, count int, dst *lanes, row *int8, groups, first int)

func patchPanel(row []int8, items, buf []uint32, first int) (out lanes) {
	if !wordAligned(row) || len(items) == 0 {
		return scalarPatchPanel(row, items, buf, first)
	}
	dotPatch4(&buf[0], &items[0], len(items), &out, &row[0], len(row)/16, first)
	return
}

//go:noescape
func streamRows4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m int)

//go:noescape
func streamSegments4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

func (a *Slice4) stream(dst []int32, buf, extras []uint32) bool {
	row := unsafe.SliceData(a.dense)
	if uintptr(unsafe.Pointer(row))&3 != 0 {
		return false
	}
	if len(a.desc) == a.m {
		streamRows4(&buf[0], &dst[0], &a.desc[0], unsafe.SliceData(a.sparse),
			row, unsafe.SliceData(extras), a.m)
	} else {
		streamSegments4(&buf[0], &dst[0], &a.desc[0], unsafe.SliceData(a.sparse),
			row, unsafe.SliceData(extras), a.m, len(a.desc)/a.m)
	}
	return true
}

//go:noescape
func denseRows4(b *uint32, dst *int32, row *int8, groups, m int)

//go:noescape
func csrRows4(b *int8, dst *int32, items, ends *uint32, m int)

//go:noescape
func indexRows4(b *uint32, dst *int32, items, ends *uint32, m int)

//go:noescape
func offsetRows4(b *uint32, dst *int32, items, ends *uint32, m int)

//go:noescape
func pairRows4(b *uint32, dst *int32, items, ends *uint32, m int)

//go:noescape
func directRows4(b *int8, dst *int32, items, ends *uint32, m int)

func streamDense(dst []int32, buf []uint32, data []int8, stride int) bool {
	if !wordAligned(data) {
		return false
	}
	denseRows4(&buf[0], &dst[0], &data[0], stride/16, len(dst)/4)
	return true
}

func streamRaw(dst []int32, b []int8, items, ends []uint32, direct bool) bool {
	if !wordAligned(b) || direct && len(b) < 8 {
		return false
	}
	if direct {
		directRows4(&b[0], &dst[0], &items[0], &ends[0], len(ends))
	} else {
		csrRows4(&b[0], &dst[0], &items[0], &ends[0], len(ends))
	}
	return true
}

func streamPairs(dst []int32, b, items, ends []uint32) bool {
	pairRows4(&b[0], &dst[0], &items[0], &ends[0], len(ends))
	return true
}

func streamOffsets(dst []int32, b, items, ends []uint32, single bool) bool {
	if single {
		indexRows4(&b[0], &dst[0], &items[0], &ends[0], len(ends))
	} else {
		offsetRows4(&b[0], &dst[0], &items[0], &ends[0], len(ends))
	}
	return true
}
