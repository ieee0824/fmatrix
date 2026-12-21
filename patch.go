package fmatrix

import (
	"encoding/binary"
	"math"
)

// Patch encodes A in fixed-width blocks, allowing sparse, exactly
// representable corrections to a shared scaled row. For each output row
// the corrections and dictionary terms form one stream of dot products.
func Patch(a []float32, m, k, width int) *Dictionary {
	if !shape(a, m, k) || width <= 0 {
		panic("fmatrix: invalid compression shape")
	}
	d := &Dictionary{m: m, k: k}
	if len(a) == 0 {
		return d
	}
	if uint64(len(a)) >= 1<<31 {
		d.raw = append([]float32(nil), a...)
		return d
	}
	// Each short hash nominates a representative. Two disjoint signatures
	// tolerate a changed sampled position. Verification never trusts a hash.
	streams := make([][]code, m)
	capacity := 1 + (k-1)/width
	arena := make([]code, m*capacity)
	for i := range streams {
		streams[i] = arena[i*capacity : i*capacity : (i+1)*capacity]
	}
	for start := 0; start < k; {
		w := min(width, k-start)
		g := group{width: w}
		var safe []bool
		seeds := make(map[uint64]*vote)
		// Construct a representative from three agreeing signatures. This
		// prevents a single corrupted example from causing m duplicate patches.
		for i := 0; i < m; i++ {
			x := a[i*k+start : i*k+start+w]
			key := signature(x[:(w+1)/2], true)
			v := seeds[key]
			if v == nil {
				v = &vote{}
				seeds[key] = v
			}
			if v.n < 3 {
				v.rows[v.n] = x
				v.n++
			}
		}
		var keys [2]map[uint64]int
		for j := range keys {
			keys[j] = make(map[uint64]int)
		}
		for i := 0; i < m; i++ {
			x := a[i*k+start : i*k+start+w]
			var hashes [2]uint64
			found := -1
			for j := range keys {
				sample := x[j*(w/2) : min(w, j*(w/2)+(w+1)/2)]
				hashes[j] = signature(sample, true)
			}
			for j := range keys {
				id, ok := keys[j][hashes[j]]
				if !ok {
					continue
				}
				y := g.rows[id*w : (id+1)*w]
				s := scaleAt(x[j*(w/2):], y[j*(w/2):])
				if safe[id] && safeScale(s) && fastMatch(x, y, s) {
					streams[i] = append(streams[i], code{uint32(d.count + id), s})
					found = id
					break
				}
				if out, ok := corrections(streams[i], x, y, start, s); ok {
					streams[i] = append(out, code{uint32(d.count + id), s})
					found = id
					break
				}
			}
			if found < 0 {
				found = len(g.rows) / w
				seed := seeds[hashes[0]]
				y := x
				if seed.n == 3 && &x[0] == &seed.rows[0][0] {
					prototype := seed.prototype()
					if out, ok := corrections(streams[i], x, prototype, start, 1); ok {
						streams[i] = out
						y = prototype
					}
				}
				safe = append(safe, safeRow(y))
				g.rows = append(g.rows, y...)
				streams[i] = append(streams[i], code{uint32(d.count + found), 1})
			}
			for j := range keys {
				if _, ok := keys[j][hashes[j]]; !ok {
					keys[j][hashes[j]] = found
				}
			}
		}
		d.count += len(g.rows) / w
		d.groups = append(d.groups, g)
		start += w
	}
	size := 0
	for _, row := range streams {
		size += len(row)
	}
	d.codes = make([]code, 0, size)
	d.offsets = make([]uint32, m+1)
	for i, row := range streams {
		d.codes = append(d.codes, row...)
		d.offsets[i+1] = uint32(len(d.codes))
	}
	if d.Bytes() >= 4*len(a) {
		return &Dictionary{m: m, k: k, raw: append([]float32(nil), a...)}
	}
	return d
}

const original uint32 = 1 << 31

// Sterbenz's lemma: subtraction is exact when nonzero finite numbers
// have the same sign and their magnitudes differ by at most a factor 2.
// Reject unsafe changes instead of rounding away a residual.
func corrections(dst []code, x, y []float32, start int, s float32) ([]code, bool) {
	limit := len(dst) + len(x)/8
	for j, v := range x {
		z := y[j] * s
		u := math.Float32bits(z)
		if u&0x7fffffff >= 0x7f800000 || s != 1 && (u&0x7fffffff) < 1<<23 && y[j] != 0 {
			return nil, false
		}
		if math.Float32bits(v) == u {
			continue
		}
		if len(dst) >= limit || z == 0 || v == 0 {
			return nil, false
		}
		ratio := float64(v) / float64(z)
		if !(ratio >= .5 && ratio <= 2) {
			return nil, false
		}
		dst = append(dst, code{original | uint32(start+j), v - z})
	}
	return dst, true
}
func scalarPatch(c, t, b []float32, ids []code, offsets []uint32, n int) {
	for i, end := range offsets[1:] {
		row := c[i*n : (i+1)*n]
		clear(row)
		for _, id := range ids[offsets[i]:end] {
			src := t
			if id.index&original != 0 {
				src = b
			}
			j := int(id.index&^original) * n
			for l, v := range src[j : j+n] {
				row[l] += id.factor * v
			}
		}
	}
}

type vote struct {
	n    int
	rows [3][]float32
}

func (v *vote) prototype() []float32 {
	x, y, z := v.rows[0], v.rows[1], v.rows[2]
	a, b := scaleAt(x, y), scaleAt(x, z)
	out := append([]float32(nil), x...)
	for i := range x {
		u := a * y[i]
		if u == b*z[i] {
			out[i] = u
		}
	}
	return out
}

// AppendPiPatch appends a dictionary and a sparse correction stream for
// the Pi's fused kernel. Each correction stores the row and column in one
// word, followed by an FP32 delta. Nothing is appended if unrepresentable.
func (d *Dictionary) AppendPiPatch(dst []byte) ([]byte, bool) {
	flat, corrections, ok := d.splitPatch()
	if !ok {
		return dst, false
	}
	start := len(dst)
	out, ok := flat.AppendPi(binary.LittleEndian.AppendUint32(dst, 0))
	if !ok {
		return dst, false
	}
	binary.LittleEndian.PutUint32(out[start:], uint32(len(out)-start-4))
	for _, c := range corrections {
		out = binary.LittleEndian.AppendUint32(out, c.index)
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(c.factor))
	}
	return out, true
}

// Split each variable-length row into a regular dictionary and an exact
// sparse stream. The legacy wire format stores the row in the high half.
func (d *Dictionary) splitPatch() (Dictionary, []code, bool) {
	if d.offsets == nil || d.m > 8192 || d.k > 8192 || len(d.groups) == 0 {
		return Dictionary{}, nil, false
	}
	refs := make([]code, len(d.groups)*d.m)
	flat := Dictionary{m: d.m, k: d.k, groups: d.groups, codes: refs, count: d.count}
	corrections := make([]code, 0, max(0, len(d.codes)-len(refs)))
	for i := 0; i < d.m; i++ {
		g := 0
		for _, id := range d.codes[d.offsets[i]:d.offsets[i+1]] {
			if id.index&original != 0 {
				u := math.Float32bits(id.factor)
				// The Pi's run-fast mode would flush a subnormal correction to zero.
				if u&0x7fffffff < 1<<23 || u&0x7fffffff >= 0x7f800000 {
					return Dictionary{}, nil, false
				}
				corrections = append(corrections, code{uint32(i)<<16 | (id.index &^ original), id.factor})
			} else {
				if g == len(d.groups) {
					return Dictionary{}, nil, false
				}
				refs[i*len(d.groups)+g] = id
				g++
			}
		}
		if g != len(d.groups) {
			return Dictionary{}, nil, false
		}
	}
	return flat, corrections, true
}
