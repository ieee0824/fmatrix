//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
)

// Count the two ends separately. Only the low end needs word alignment.
// Skip the row bodies in this pass, including all positions and IDs.
func emitPackedSize(start int, packet []byte, half bool) int {
	lo, highBytes, i := start, 2, 2
	for range int(binary.LittleEndian.Uint16(packet)) {
		delta, groups := int(packet[i]), int(packet[i+1])
		i += 2 + 3*delta
		lo = (lo+3)&^3 + (3*delta+3)&^3
		highBytes += 2 + 2*groups
		for range groups {
			t, n := int(packet[i]), 1+int(packet[i+1])
			i += 2 + (2+t)*n
			if half {
				lo += 2 * t * n
			} else {
				lo += ((t + 3) &^ 3) * n
				if t == 1 || t == 2 {
					continue // position fits inside the word
				}
			}
			highBytes += 2 * n
		}
	}
	return lo + highBytes
}

// encodeEmit takes a validated centered recipe and packet. In both layouts
// the program and operands grow up and the halfword headers grow down.
// A uses padded words of IDs. C (half) uses halfwords of byte offsets.
func encodeEmit(r *arbor.Recipe, packet []byte, half bool) []byte {
	end := arbor.Header + 2*r.Count()
	lo := (end + 3) &^ 3
	data := make([]byte, emitPackedSize(lo, packet, half))
	// In a centered recipe r[1] is zero, so r[:2] is also the LE pair count.
	copy(data, r[:end])
	hi := len(data) - 2
	data[hi], data[hi+1] = packet[0], packet[1]
	i := 2
	for range int(binary.LittleEndian.Uint16(packet)) {
		delta, groups := int(packet[i]), int(packet[i+1])
		hi -= 2
		data[hi], data[hi+1] = byte(groups), byte(delta)
		i += 2
		// Pad before the program and before its rows, never after the
		// last row of the last stage. A zero-length program still aligns.
		lo = (lo + 3) &^ 3
		copy(data[lo:], packet[i:i+3*delta])
		i += 3 * delta
		lo = (lo + 3*delta + 3) &^ 3
		for range groups {
			t, n := int(packet[i]), 1+int(packet[i+1])
			hi -= 2
			data[hi] = packet[i+1]
			i += 2
			if half {
				data[hi+1] = byte(t)
				for range n {
					hi -= 2
					data[hi], data[hi+1] = packet[i], packet[i+1]
					i += 2
					for _, id := range packet[i : i+t] {
						binary.LittleEndian.PutUint16(data[lo:], uint16(id)<<3)
						lo += 2
					}
					i += t
				}
				continue
			}
			data[hi+1] = byte(128 - t)
			if t == 1 || t == 2 {
				for range n {
					data[lo] = packet[i+2]
					if t == 2 {
						data[lo+1] = packet[i+3]
					}
					data[lo+2], data[lo+3] = packet[i], packet[i+1]
					lo += 4
					i += 2 + t
				}
				continue
			}
			stride := (t + 3) &^ 3
			for range n {
				hi -= 2
				data[hi], data[hi+1] = packet[i], packet[i+1]
				i += 2
				lo += stride
				copy(data[lo-t:lo], packet[i:i+t])
				i += t
			}
		}
	}
	return data
}
