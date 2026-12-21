package fmatrix

import (
	"encoding/binary"
	"math/bits"
	"slices"
)

// PairedBytes encodes two unsigned-byte matrices. Two coordinates
// along the common dimension form one pair. Within a stripe of 32 rows of A
// or columns of B, a set mask bit selects one nonzero pair, in row order.
// Masks and byte pairs have separate contiguous storage.
type PairedBytes struct {
	m, k, n int
	shared  int
	offset  []int
	masks   []uint32
	values  []uint16
	order   []uint16 // wire to original K indices, nil for identity
}

// PackPairedBytes accepts integers 0..255, preserving every input bit.
// When share is true, identical leading stripes in A and B^T are stored
// just once. The incomplete final stripe is eligible only at equal width.
func PackPairedBytes(a, b []float32, m, k, n int, share bool) (*PairedBytes, bool) {
	return packPaired(a, b, m, k, n, share, false)
}

func packPaired(a, b []float32, m, k, n int, share, match bool) (*PairedBytes, bool) {
	if !unsignedPair(a, b, m, k, n) {
		return nil, false
	}
	p := &PairedBytes{m: m, k: k, n: n}
	if share {
		p.shared = matchingPrefix(a, b, m, k, n)
	}
	if match {
		p.order = matchedOrder(a, b, m, k, n, p.shared)
	}
	wire := p.WireDepth()
	groups := (m+31)/32 + (n+31)/32 - p.shared
	p.offset = make([]int, 0, groups+1)
	p.masks = make([]uint32, 0, groups*((wire+1)/2))
	for side, src := range [][]float32{a, b} {
		count, step, stride, start := m, k, 1, 0
		if side == 1 {
			count, step, stride, start = n, 1, n, p.shared*32
		}
		for first := start; first < count; first += 32 {
			p.offset = append(p.offset, len(p.values))
			h := min(32, count-first)
			for l := 0; l < wire; l += 2 {
				lo, hi := p.original(l)*stride, 0
				if l+1 < wire {
					hi = p.original(l+1) * stride
				}
				var mask uint32
				for r := range h {
					i := (first + r) * step
					v := uint16(src[i+lo])
					if l+1 < wire {
						v |= uint16(src[i+hi]) << 8
					}
					if v != 0 {
						mask |= uint32(1) << (31 - r)
						p.values = append(p.values, v)
					}
				}
				p.masks = append(p.masks, mask)
			}
		}
	}
	p.offset = append(p.offset, len(p.values))
	return p, true
}

func matchingPrefix(a, b []float32, m, k, n int) int {
	count := 0
	for first := 0; first < min(m, n); first += 32 {
		h := min(32, m-first)
		if h != min(32, n-first) || !sameStripe(a, b, k, n, first, h) {
			break
		}
		count++
	}
	return count
}

func sameStripe(a, b []float32, k, n, first, h int) bool {
	for r := first; r < first+h; r++ {
		for l := range k {
			if a[r*k+l] != b[l*n+r] {
				return false
			}
		}
	}
	return true
}

// Shared is the number of leading stripes encoded only once.
func (p *PairedBytes) Shared() int { return p.shared }

// Updates counts integer accumulator updates for Mul and MulFull using
// only the masks. One update covers two terms, including any zero lanes.
// It is a work estimate, independent of the device and its clock.
func (p *PairedBytes) Updates() (mirrored, full uint64) {
	depth := (p.WireDepth() + 1) / 2
	left := (p.m + 31) / 32
	right := (p.n + 31) / 32
	for l := range depth {
		var rows, cols, saved uint64
		for i := range left {
			h := uint64(bits.OnesCount32(p.masks[i*depth+l]))
			if i < p.shared {
				// Each earlier shared stripe has one matching
				// off-diagonal tile that does not need to run.
				saved += rows * h
				cols += h
			}
			rows += h
		}
		for j := p.shared; j < right; j++ {
			cols += uint64(bits.OnesCount32(p.masks[p.right(j)*depth+l]))
		}
		full += rows * cols
		mirrored += rows*cols - saved
	}
	return mirrored, full
}

// Bytes counts the shared-stripe count, all masks and nonempty pairs on the wire.
func (p *PairedBytes) Bytes() int { return 4 + 4*len(p.masks) + 2*len(p.values) }

// LeftBytes includes the common header and all shared data.
func (p *PairedBytes) LeftBytes() int {
	h := (p.m + 31) / 32
	return 4 + 4*h*((p.WireDepth()+1)/2) + 2*p.offset[h]
}

// AppendTo appends the little-endian encoding. Bit 31 selects row 0.
// In the last pair of an odd depth the high byte is zero. A matched
// product uses WireDepth() and the same permutation for both operands.
// Only Unpack needs the original coordinate order, so it stays on the host.
func (p *PairedBytes) AppendTo(dst []byte) []byte {
	dst = slices.Grow(dst, p.Bytes())
	dst = binary.LittleEndian.AppendUint32(dst, uint32(p.shared))
	for _, mask := range p.masks {
		dst = binary.LittleEndian.AppendUint32(dst, mask)
	}
	for _, v := range p.values {
		dst = binary.LittleEndian.AppendUint16(dst, v)
	}
	return dst
}

func (p *PairedBytes) right(j int) int {
	if j < p.shared {
		return j
	}
	return (p.m+31)/32 + j - p.shared
}

// Unpack reconstructs the original A and B as dense row-major matrices.
func (p *PairedBytes) Unpack(a, b []float32) {
	if !shape(a, p.m, p.k) || !shape(b, p.k, p.n) {
		panic("fmatrix: invalid pair destinations")
	}
	d := (p.WireDepth() + 1) / 2
	for side, dst := range [][]float32{a, b} {
		count, step, stride := p.m, p.k, 1
		if side == 1 {
			count, step, stride = p.n, 1, p.n
		}
		clear(dst)
		for start := 0; start < count; start += 32 {
			g := start / 32
			if side == 1 {
				g = p.right(g)
			}
			pos := p.offset[g]
			for l, mask := range p.masks[g*d : (g+1)*d] {
				for mask != 0 {
					r := bits.LeadingZeros32(mask)
					mask ^= uint32(1) << (31 - r)
					v := p.values[pos]
					pos++
					z := (start + r) * step
					dst[z+p.original(2*l)*stride] = float32(byte(v))
					if 2*l+1 < p.WireDepth() {
						dst[z+p.original(2*l+1)*stride] = float32(v >> 8)
					}
				}
			}
		}
	}
}

// Mul accumulates two terms per update in an integer tile. Within the
// shared prefix, matching off-diagonal tiles are computed only once.
func (p *PairedBytes) Mul(c []float32) { p.mul(c, true) }

// MulFull uses the same packed input and computes every tile, even when
// symmetry would permit reusing the off-diagonal results.
func (p *PairedBytes) MulFull(c []float32) { p.mul(c, false) }

func (p *PairedBytes) mul(c []float32, mirror bool) {
	if !shape(c, p.m, p.n) {
		panic("fmatrix: invalid pair output")
	}
	d := (p.WireDepth() + 1) / 2
	var sums [32][32]uint32
	var cols [32]int
	for i := 0; i*32 < p.m; i++ {
		start := 0
		if mirror && i < p.shared {
			start = i
		}
		for j := start; j*32 < p.n; j++ {
			g := p.right(j)
			clear(sums[:])
			x, y := p.offset[i], p.offset[g]
			for l, rows := range p.masks[i*d : (i+1)*d] {
				mask := p.masks[g*d+l]
				if rows == 0 || mask == 0 {
					x += bits.OnesCount32(rows)
					y += bits.OnesCount32(mask)
					continue
				}
				w := 0
				for mask != 0 {
					col := bits.LeadingZeros32(mask)
					mask ^= uint32(1) << (31 - col)
					cols[w] = col
					w++
				}
				values := p.values[y : y+w]
				y += w
				for rows != 0 {
					r := bits.LeadingZeros32(rows)
					rows ^= uint32(1) << (31 - r)
					row := &sums[r]
					v := p.values[x]
					x++
					lo, hi := uint32(byte(v)), uint32(v>>8)
					for q, b := range values {
						row[cols[q]] += lo*uint32(byte(b)) + hi*uint32(b>>8)
					}
				}
			}
			for r := range min(32, p.m-i*32) {
				for q := range min(32, p.n-j*32) {
					v := float32(sums[r][q])
					c[(i*32+r)*p.n+j*32+q] = v
					if mirror && i < j && j < p.shared {
						c[(j*32+q)*p.n+i*32+r] = v
					}
				}
			}
		}
	}
}
