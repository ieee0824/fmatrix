//go:build !armprobe

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"slices"
)

// JointOptions selects independent controls. Natural splits the input
// row in consecutive halves. Separate builds a dictionary for each side.
// Missing represents a subset by subtracting holes from its component.
// Ring encodes an unordered pair in one fewer bit using circular distance.
// Scalar disables the native kernels, without changing storage.
type JointOptions struct {
	Natural, Separate, Missing, Ring, Scalar bool
	Sample, MaxPatches                       int
}

type jointKey [8]byte
type jointGroups struct {
	id      [128]byte
	size    [128]byte
	natural bool
	half    int
}

func jointPartition(cols []byte, m, k, half, sample int, natural bool) jointGroups {
	g := jointGroups{natural: natural, half: half}
	if natural {
		return g
	}
	// Integer co-occurrence only. Form connected components of pairs
	// present together in at least 1/3 of each column's sampled rows.
	// A bad estimate can only force patches or rejection.
	var hits [128][128]int
	for i := range sample {
		off := int(int64(i)*int64(m)/int64(sample)) * 2 * half
		row := cols[off : off+2*half]
		for j, v := range row {
			for _, u := range row[:j+1] {
				hits[v][u]++
			}
		}
	}
	for i := range k {
		g.id[i] = byte(i)
	}
	for i := range k {
		for j := range i {
			if hits[i][j] == 0 || 3*hits[i][j] < max(hits[i][i], hits[j][j]) {
				continue
			}
			x, y := g.id[i], g.id[j]
			if x == y {
				continue
			}
			lo, hi := min(x, y), max(x, y)
			for v := range k {
				if g.id[v] == hi {
					g.id[v] = lo
				}
			}
		}
	}
	for j := range k {
		g.size[g.id[j]]++
	}
	return g
}

func (g *jointGroups) split(row []byte) ([2]jointKey, bool) {
	var keys [2]jointKey
	h := g.half
	if g.natural {
		copy(keys[0][:], row[:h])
		copy(keys[1][:], row[h:])
		return keys, true
	}
	// Half 0 always has the smaller component representative, even
	// when that particular column is missing from the input row.
	a := g.id[row[0]]
	b := byte(255)
	j, z := 0, 0
	for _, v := range row {
		x := g.id[v]
		if x == a {
			if j == h {
				return keys, false
			}
			keys[0][j] = v
			j++
		} else {
			if b == 255 {
				b = x
			}
			if x != b || z == h {
				return keys, false
			}
			keys[1][z] = v
			z++
		}
	}
	if a > b {
		keys[0], keys[1] = keys[1], keys[0]
	}
	return keys, true
}

func (g *jointGroups) book(dst []byte, freq map[jointKey]int, k int, missing bool) ([]byte, map[jointKey]byte) {
	keys := make([]jointKey, 0, len(freq))
	for key := range freq {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(x, y jointKey) int {
		if freq[x] != freq[y] {
			return freq[y] - freq[x]
		}
		return bytes.Compare(x[:], y[:])
	})
	keys = keys[:min(256, len(keys))]
	slices.SortFunc(keys, func(x, y jointKey) int {
		a, b := g.id[x[0]], g.id[y[0]]
		if missing && a != b {
			return int(a) - int(b)
		}
		return bytes.Compare(x[:], y[:])
	})
	index := make(map[jointKey]byte, len(keys))
	for i, key := range keys {
		index[key] = byte(i)
	}
	h := g.half
	for i := 0; i < len(keys); {
		end := len(keys)
		which := g.id[keys[i][0]]
		if missing {
			end = i + 1
			for end < len(keys) && g.id[keys[end][0]] == which {
				end++
			}
		}
		n, width := end-i, int(g.size[which])
		if !missing || width+(width-h)*n >= h*n {
			dst = append(dst, byte(n-1), 0)
			for _, x := range keys[i:end] {
				dst = append(dst, x[:h]...)
			}
		} else {
			dst = append(dst, byte(n-1), byte(width))
			start := len(dst)
			for col := range k {
				if g.id[col] == which {
					dst = append(dst, byte(col))
				}
			}
			group := dst[start : start+width]
			for _, x := range keys[i:end] {
				for _, col := range group {
					if !slices.Contains(x[:h], col) {
						dst = append(dst, col)
					}
				}
			}
		}
		i = end
	}
	return dst, index
}

// jointNumber maps two distinct IDs in [0,2^q) to 2q-1 bits.
// For a diameter either orientation is legal. IDs missing from the
// table do not need a separate symbol.
func jointNumber(a, b byte, q int) uint16 {
	x, y := int(a), int(b)
	size := 1 << q
	d := (y - x) & (size - 1)
	if d > size/2 {
		x, d = y, size-d
	}
	return uint16(x | ((d - 1) << q))
}

// TryJoint consumes sorted distinct column IDs of binary rows, each of
// the same even degree in [2,16]. It never needs a partition supplied
// by the caller. A false return requests the ordinary direct kernel.
func TryJoint(cols []byte, m, k, d int, o JointOptions) (*Joint, bool) {
	if k > 128 || d < 2 || d > 16 || d%2 != 0 || !validColumns(cols, m, k, d) ||
		o.Sample < 0 || o.MaxPatches < 0 || o.Separate && o.Ring || o.Missing && o.Natural {
		return nil, false
	}
	sample := min(2048, m)
	if o.Sample != 0 {
		sample = min(m, o.Sample)
	}
	h := d / 2
	g := jointPartition(cols, m, k, h, sample, o.Natural)
	books := 1
	if o.Separate {
		books = 2
	}
	var hist [2]map[jointKey]int
	for side := range books {
		hist[side] = make(map[jointKey]int)
	}
	for i := range sample {
		off := int(int64(i)*int64(m)/int64(sample)) * d
		if keys, ok := g.split(cols[off : off+d]); ok {
			for j, key := range keys {
				hist[j%books][key]++
			}
		}
	}
	if len(hist[0]) == 0 {
		return nil, false
	}
	raw := make([]byte, 8)
	raw[0] = byte(h)
	var ids [2]map[jointKey]byte
	for j := range books {
		raw, ids[j] = g.book(raw, hist[j], k, o.Missing)
		raw[2+j] = byte(len(ids[j]) - 1)
	}
	if books == 1 {
		ids[1] = ids[0]
	} else {
		raw[0] |= 128
	}
	if o.Scalar {
		raw[0] |= 64
	}
	width := 16
	if o.Ring {
		width = 2*bits.Len(uint(len(ids[0])-1)) - 1
	}
	raw[1] = byte(width)
	pos := len(raw)
	if width < 1 || m > (int(^uint(0)>>1)-pos-7)/width {
		return nil, false
	}
	raw = append(raw, make([]byte, (m*width+7)/8)...)
	patches := 0
	for i := range m {
		row := cols[i*d : i*d+d]
		keys, ok := g.split(row)
		x, f := ids[0][keys[0]]
		y, s := ids[1][keys[1]]
		if !ok || !f || !s {
			patches++
			if patches > o.MaxPatches || uint64(i) > 1<<32-1 {
				return nil, false
			}
			raw = binary.LittleEndian.AppendUint32(raw, uint32(i))
			raw = append(raw, row...)
			continue
		}
		if width == 16 {
			raw[pos+2*i] = x
			raw[pos+2*i+1] = y
			continue
		}
		value := uint32(jointNumber(x, y, (width+1)/2)) << (i * width % 8)
		j := pos + i*width/8
		raw[j] |= byte(value)
		if value >= 1<<8 {
			raw[j+1] |= byte(value >> 8)
		}
		if value >= 1<<16 {
			raw[j+2] |= byte(value >> 16)
		}
	}
	binary.LittleEndian.PutUint32(raw[4:8], uint32(patches))
	image := make([]byte, len(raw))
	copy(image, raw)
	return &Joint{m: m, k: k, data: image}, true
}
