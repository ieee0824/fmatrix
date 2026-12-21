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
	return d.visitPanels(out, b, n, nil)
}

// PiRightPanelBytes returns the exact number of bytes per consecutive
// eight-column panel of B, including a possible short final panel. It
// does not retain the compressed or original right operand. Use it with
// the combined Pi formats after checking that the left encoding fits.
func (d *Dictionary) PiRightPanelBytes(b []float32, n int) ([]int, bool) {
	if n < 1 || n > 8192 || len(d.groups) == 0 || !shape(b, d.k, n) {
		return nil, false
	}
	for _, g := range d.groups {
		if len(g.rows)/g.width > 128 {
			return nil, false
		}
	}
	sizes := make([]int, (n+nr-1)/nr)
	d.visitPanels(nil, b, n, sizes)
	return sizes, true
}

func (d *Dictionary) visitPanels(out []byte, b []float32, n int, sizes []int) []byte {
	// Use the same maximal prefix rule as fused.h. Each B value is sent
	// exactly once, including for a joined group wider than 64 columns.
	var groups [16]rowGroup
	for first, p := 0, 0; first < len(d.groups); {
		last, _, depth := d.batchEnd(first)
		for j, g := range d.groups[first:last] {
			groups[j].width = g.width
		}
		out = visitRightBatch(out, b, n, sizes, p, groups[:last-first])
		first = last
		p += depth
	}
	return out
}

// Read each entry of the current depth slab once in the order shared
// by the Pi unpacker and the Go workspace.
func visitRightBatch(out []byte, b []float32, n int, sizes []int, p int, groups []rowGroup) []byte {
	var buf [kr * nr]float32
	var rec [257]byte
	for j := 0; j < n; j += nr {
		w := min(nr, n-j)
		pos := p
		for _, g := range groups {
			for z := 0; z < g.width; z += kr {
				h := min(kr, g.width-z)
				for l := 0; l < h; l++ {
					copy(buf[l*w:(l+1)*w], b[(pos+z+l)*n+j:])
				}
				for l := 0; l < h*w; l += 64 {
					values := buf[l:min(l+64, h*w)]
					if sizes != nil {
						sizes[j/nr] += adaptiveRecord(nil, 0, values)
					} else {
						used := adaptiveRecord(rec[:], 0, values)
						out = append(out, rec[:used]...)
					}
				}
			}
			pos += g.width
		}
	}
	return out
}
