//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
)

// Global reference for Emit: keep every extra sum and emit all rows in
// one stage. The body is emit_scan.wire policy C. The header uses the
// Pairs512 dictionary, so no triples or per-stage alignment are needed.
func encodeEmitGlobal(a []int8, m int, r *arbor.Recipe, extra []byte, hint int) ([]byte, error) {
	if m <= 0 || m > 16384 || len(a) != 128*m || !r.Valid(128, arbor.Center) ||
		len(extra) > 512 || len(extra)&1 != 0 || len(extra) != 0 && r.Count() != 127 {
		return nil, ErrShape
	}
	for j := 0; j < len(extra); j += 2 {
		if extra[j] >= extra[j+1] || extra[j+1] == 255 {
			return nil, ErrShape
		}
	}
	d := r.Count() + len(extra)/2
	start := (18 + 2*d + 3) &^ 3
	// Sum ceil(hist[t]/256) over the occupied widths. This is <=192,
	// even when all 129 possible widths occur at m=16384.
	bound := (m + 255*min(m, 129)) / 256
	if hint < 0 || hint > m*128 {
		hint = 0
	}
	var bins [129]emitGlobalBin
	// A bad hint can cause one repeat of the transform. Keep reading
	// after a short reservation to validate all inputs and get the size.
	for pass := 0; pass < 2; pass++ {
		out := make([]byte, start+2*(hint+m+bound)+4)
		ids := out[start : start+2*hint]
		rows := out[start+2*hint : start+2*(hint+m)]
		clear(bins[:])
		actual, ok := stageEmitGlobal(a, m, r, extra, ids, rows, &bins)
		if !ok {
			return nil, ErrShape
		}
		if actual != hint {
			hint = actual
			continue
		}
		binary.LittleEndian.PutUint16(out, uint16(d))
		copy(out[2:18], r[2:18])
		end := 18 + 2*r.Count()
		copy(out[18:end], r[arbor.Header:])
		copy(out[end:], extra)
		groups := placeEmitGlobal(ids, rows, &bins)
		out = out[:start+2*(hint+m+groups)+4]
		finishEmitGlobal(out, rows, groups, &bins)
		return out, nil
	}
	return nil, ErrShape
}

type emitGlobalBin struct {
	at     int
	n, pos uint16
}

// Fill the odd bytes of the final operand area in original row order.
// The final position area temporarily holds width and number of old IDs.
// Old IDs and extra IDs each fit in one byte before adding their base.
func stageEmitGlobal(a []int8, m int, r *arbor.Recipe, extra, ids, rows []byte, bins *[129]emitGlobalBin) (int, bool) {
	var block batch512Block
	at := 0
	for base := 0; base < m; base += 32 {
		n := min(32, m-base)
		if !block.build(a[128*base:], n, r, extra) {
			return 0, false
		}
		for i := range n {
			old := int(block.cursor[i])
			w := old + int(block.high[i])
			bins[w].n++
			rows[2*(base+i)], rows[2*(base+i)+1] = byte(w), byte(old)
			if at+2*w <= len(ids) {
				row := &block.row[i]
				for j := range old {
					ids[at+2*j+1] = row[j]
				}
				for j := old; j < w; j++ {
					ids[at+2*j+1] = row[127-(j-old)]
				}
			}
			at += 2 * w
		}
	}
	return at / 2, true
}

// Stable counting sort into the even bytes. The input and output sets
// are disjoint, regardless of the permutation or the row lengths.
func placeEmitGlobal(ids, rows []byte, bins *[129]emitGlobalBin) int {
	at, groups := 0, 0
	for w := range bins {
		bin := &bins[w]
		bin.at = at
		at += 2 * w * int(bin.n)
		groups += (int(bin.n) + 255) / 256
	}
	src := 1
	for i := 0; i < len(rows); i += 2 {
		w := int(rows[i])
		bin := &bins[w]
		for j := range w {
			ids[bin.at+2*j] = ids[src]
			src += 2
		}
		bin.at += 2 * w
	}
	// All odd bytes are now free. Reuse the same cursors to install the
	// two bases (1..255, 256..511) and scale to byte offsets. At the same
	// time replace the row descriptors by a permutation of positions.
	pos := len(rows) / 2
	for w := range bins {
		bin := &bins[w]
		bin.at -= 2 * w * int(bin.n)
		bin.pos = uint16(pos)
		pos -= int(bin.n)
	}
	for i := 0; i < len(rows); i += 2 {
		w, old := int(rows[i]), int(rows[i+1])
		bin := &bins[w]
		bin.pos--
		binary.LittleEndian.PutUint16(rows[i:], bin.pos)
		row := ids[bin.at : bin.at+2*w]
		for j := 0; j < 2*old; j += 2 {
			binary.LittleEndian.PutUint16(row[j:], (uint16(row[j])+1)*8)
		}
		for j := 2 * old; j < len(row); j += 2 {
			binary.LittleEndian.PutUint16(row[j:], (uint16(row[j])+256)*8)
		}
		bin.at += 2 * w
	}
	return groups
}

// rows[i] gives the destination rank of original row i, counting from
// the low end (thus in reverse scan order). Invert cycles in place.
// Bit 15 marks the later members of the current or a finished cycle;
// every real position is <16384. Clear the bit as the outer loop passes.
func invertEmitGlobal(rows []byte) {
	for i := 0; i < len(rows); i += 2 {
		next := binary.LittleEndian.Uint16(rows[i:])
		if next&0x8000 != 0 {
			rows[i+1] &= 0x7f
			continue
		}
		first := uint16(i / 2)
		prev := first
		for next != first {
			cell := rows[2*int(next):]
			following := binary.LittleEndian.Uint16(cell)
			binary.LittleEndian.PutUint16(cell, prev|0x8000)
			prev, next = next, following
		}
		binary.LittleEndian.PutUint16(rows[i:], prev)
	}
}

func finishEmitGlobal(out, rows []byte, groups int, bins *[129]emitGlobalBin) {
	invertEmitGlobal(rows)
	hi := len(out) - 4
	binary.LittleEndian.PutUint16(out[hi+2:], 1)
	out[hi], out[hi+1] = byte(groups), 0
	// The final positions move upwards by the number of group headers
	// still to be inserted. Go copy handles overlaps within each group.
	end := len(rows)
	for w := range bins {
		for left := int(bins[w].n); left > 0; left -= 256 {
			n := min(left, 256)
			hi -= 2
			out[hi], out[hi+1] = byte(n-1), byte(w)
			hi -= 2 * n
			copy(out[hi:hi+2*n], rows[end-2*n:end])
			end -= 2 * n
		}
	}
}
