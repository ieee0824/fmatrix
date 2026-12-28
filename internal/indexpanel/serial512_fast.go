//go:build !armprobe || (positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
)

// serialFast512 keeps the exact PairsSerial byte layout. Like batch512,
// the caller validates the dimensions and dictionary, then fills the
// reserved zero prefix. The hint counts terms after the extension.
func serialFast512(a []int8, m int, r *arbor.Recipe, extra []byte, hint int) ([]byte, error) {
	start := 18 + 2*r.Count() + len(extra)
	var b batch512Block
	var data, dst []byte
	if hint >= 0 && hint <= 128*m {
		data = make([]byte, start+m+2*hint)
		dst = data[start:]
	}
	low := b.serialFastWrite(dst, a, m, r, extra)
	if low < 0 {
		return nil, ErrShape
	}
	end := start + low + m
	if end == len(data) {
		return data, nil
	}
	// A bad estimate cannot affect the returned length or capacity.
	out := make([]byte, end)
	if end < len(data) {
		copy(out[start:start+low], dst[:low])
		copy(out[start+low:], dst[len(dst)-m:])
	} else if b.serialFastWrite(out[start:], a, m, r, extra) != low {
		return nil, ErrShape
	}
	return out, nil
}

// Return the exact number of bytes in the low halfword stream, or -1
// for a non-binary input. Reserve one high byte per remaining row even
// if all the low space is exhausted. On a short write, count the whole
// current block and every later block, without accepting partial output.
func (b *batch512Block) serialFastWrite(dst []byte, a []int8, m int, r *arbor.Recipe, extra []byte) int {
	low, room := 0, len(dst)-m
	for base := 0; base < m; base += 32 {
		n := min(32, m-base)
		if !b.build(a[128*base:], n, r, extra) {
			return -1
		}
		if dst != nil {
			w := b.serialFastEmit(dst[low:len(dst)-base], room-low, n)
			if w >= 0 {
				low += w
				continue
			}
			dst = nil
		}
		for i := range n {
			low += 2 * (int(b.cursor[i]) + int(b.high[i]))
		}
	}
	return low
}

// The two byte banks are already in dictionary order when read
// from opposite ends. No compaction or row-sized uint16 buffer.
func (b *batch512Block) serialFastEmitGo(dst []byte, room, n int) int {
	lo := 0
	for i := range n {
		old, high := int(b.cursor[i]), int(b.high[i])
		if lo+2*(old+high) > room {
			return -1
		}
		dst[len(dst)-1-i] = byte(old + high)
		row := &b.row[i]
		for _, id := range row[:old] {
			binary.LittleEndian.PutUint16(dst[lo:], 8*(uint16(id)+1))
			lo += 2
		}
		for j := range high {
			binary.LittleEndian.PutUint16(dst[lo:], 8*(uint16(row[127-j])+256))
			lo += 2
		}
	}
	return lo
}
