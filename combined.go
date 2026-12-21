package fmatrix

import "encoding/binary"

// AppendPiCombined stores a dictionary for A and losslessly coded B panels
// in their exact consumption order. The leading word gives the dictionary
// length in bytes. The returned left size excludes that word. Requires
// app v11+ on the Pi. On failure dst is unchanged.
func (d *Dictionary) AppendPiCombined(dst []byte, b []float32, n int) ([]byte, int, bool) {
	return d.appendCombined(dst, b, n, false)
}

func (d *Dictionary) appendCombined(dst []byte, b []float32, n int, row16 bool) ([]byte, int, bool) {
	if !shape(b, d.k, n) || min(d.m, d.k, n) <= 0 || max(d.m, d.k, n) > 8192 {
		return dst, 0, false
	}
	start := len(dst)
	write := d.AppendPi
	if row16 {
		write = d.AppendPiRow16
	}
	out, ok := write(binary.LittleEndian.AppendUint32(dst, 0))
	if !ok {
		return dst, 0, false
	}
	size := len(out) - start - 4
	binary.LittleEndian.PutUint32(out[start:], uint32(size))
	return d.appendPanelRight(out, b, n), size, true
}

// Only call after validating a dictionary against the Pi batch limits.
func (d *Dictionary) appendPanelRight(out []byte, b []float32, n int) []byte {
	// Use the same maximal prefix rule as fused.h. Each B value is sent
	// exactly once, including for a joined group wider than 64 columns.
	var buf [kr * nr]float32
	var rec [257]byte
	for first, p := 0, 0; first < len(d.groups); {
		last, _, depth := d.batchEnd(first)
		for j := 0; j < n; j += nr {
			w := min(nr, n-j)
			pos := p
			for _, g := range d.groups[first:last] {
				for z := 0; z < g.width; z += kr {
					h := min(kr, g.width-z)
					for l := 0; l < h; l++ {
						copy(buf[l*w:(l+1)*w], b[(pos+z+l)*n+j:])
					}
					for l := 0; l < h*w; l += 64 {
						used := adaptiveRecord(rec[:], 0, buf[l:min(l+64, h*w)])
						out = append(out, rec[:used]...)
					}
				}
				pos += g.width
			}
		}
		first = last
		p += depth
	}
	return out
}
