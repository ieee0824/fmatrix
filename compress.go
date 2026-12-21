package fmatrix

import (
	"math"
	"sync"
)

// Dictionary represents an immutable, losslessly encoded left operand.
// Mul may be called from multiple goroutines with separate destinations.
type Dictionary struct {
	m, k    int
	groups  []group
	offsets []uint32 // optional row boundaries for variable-length streams
	codes   []code   // row-major: m rows of len(groups) descriptors
	count   int      // total dictionary rows
	raw     []float32
	work    sync.Pool
}
type group struct {
	width int
	rows  []float32
}
type code struct {
	index  uint32
	factor float32
}
type block struct {
	group
	ids []code
}

// Compress finds matching segments up to sign and powers of two. Width is
// the initial column group size, e.g. 32. Neighboring groups may be joined.
// The input can be reused after Compress returns.
func Compress(a []float32, m, k, width int) *Dictionary { return encode(a, m, k, width, true, true) }

// Literal uses ordinary exact tuple matching at a fixed width.
func Literal(a []float32, m, k, width int) *Dictionary { return encode(a, m, k, width, false, false) }

// Scaled uses sign and exponent matching at a fixed width.
func Scaled(a []float32, m, k, width int) *Dictionary { return encode(a, m, k, width, true, false) }

func encode(a []float32, m, k, width int, scaled, merge bool) *Dictionary {
	if !shape(a, m, k) || width <= 0 {
		panic("fmatrix: invalid compression shape")
	}
	d := &Dictionary{m: m, k: k}
	if len(a) == 0 {
		return d
	}
	var blocks []block
	// Binary carries propose joins at successively larger scales.
	for start := 0; start < k; {
		w := min(width, k-start)
		b := encodeBlock(a, m, k, start, w, scaled)
		start += w
		for merge && len(blocks) > 0 {
			x := blocks[len(blocks)-1]
			if x.width != b.width {
				break
			}
			y, ok := join(x, b)
			if !ok {
				break
			}
			blocks = blocks[:len(blocks)-1]
			b = y
		}
		blocks = append(blocks, b)
	}
	words := 2 * m * len(blocks)
	for _, b := range blocks {
		words += len(b.rows)
	}
	if words >= len(a) || uint64(len(a)) > math.MaxUint32 {
		d.raw = append([]float32(nil), a...)
		return d
	}
	d.codes = make([]code, m*len(blocks))
	for g, b := range blocks {
		for i, v := range b.ids {
			v.index += uint32(d.count)
			d.codes[i*len(blocks)+g] = v
		}
		d.groups = append(d.groups, b.group)
		d.count += len(b.rows) / b.width
	}
	return d
}

// A short signature is only a filter. Even a collision must pass a full
// bitwise test. Exponent differences cancel multiplication by 2^s.
func signature(x []float32, scaled bool) uint64 {
	samples := [...]int{0, len(x) / 3, len(x) / 2, len(x) - 1}
	base := uint32(0)
	if scaled {
		// Zero has no exponent to anchor the signature. Pick the first
		// nonzero sample, so proportional rows with leading zeros collide
		// as intended. The full bitwise comparison still checks signed zeros.
		for _, j := range samples {
			if u := math.Float32bits(x[j]); u<<1 != 0 {
				base = u & 0xff800000
				break
			}
		}
	}
	h := uint64(1469598103934665603)
	for _, j := range samples {
		u := math.Float32bits(x[j])
		if scaled {
			if u<<1 == 0 {
				u = 0
			} else {
				u = (u ^ (base & 0x80000000)) - (base & 0x7f800000)
			}
		}
		h = (h ^ uint64(u)) * 1099511628211
	}
	return h
}

func scaleAt(x, y []float32) float32 {
	factor := float32(1)

	for i, v := range x {
		u := math.Float32bits(v)
		if u<<1 == 0 {
			continue
		}
		z := math.Float32bits(y[i])
		ex, ey := int(u>>23&255), int(z>>23&255)
		if ex != 0 && ey != 0 && ex != 255 && ey != 255 && ex-ey >= -126 && ex-ey <= 127 {
			factor = math.Float32frombits((u^z)&0x80000000 | uint32(ex-ey+127)<<23)
		}
		break
	}
	return factor
}

// The SIMD comparison may skip per-element checks only when scaling
// keeps every nonzero entry normal and finite.
func safeRow(y []float32) bool {
	for _, v := range y {
		e := math.Float32bits(v) >> 23 & 255
		if (e <= 32 || e >= 223) && v != 0 {
			return false
		}
	}
	return true
}
func safeScale(f float32) bool {
	e := math.Float32bits(f) >> 23 & 255
	return e >= 95 && e <= 159
}
func match(x, y []float32, scaled, safe bool) (float32, bool) {
	factor := float32(1)
	if scaled {
		factor = scaleAt(x, y)
	}
	if safe && safeScale(factor) && len(x)%16 == 0 && simdCompare {
		return factor, fastMatch(x, y, factor)
	}
	for i, v := range x {
		z := y[i]
		if factor != 1 {
			z *= factor
			// Exclude subnormal results, overflow and NaNs from scaled matches.
			bits := math.Float32bits(z) & 0x7fffffff
			if (bits < 1<<23 && y[i] != 0) || bits >= 0x7f800000 {
				return 0, false
			}
		}
		if math.Float32bits(v) != math.Float32bits(z) {
			return 0, false
		}
	}
	return factor, true
}
func encodeBlock(a []float32, m, k, start, w int, scaled bool) block {
	b := block{group{w, nil}, make([]code, m)}
	heads := make(map[uint64]int)
	var next []int
	var safe []bool
	for i := 0; i < m; i++ {
		x := a[i*k+start : i*k+start+w]
		key := signature(x, scaled)
		head := heads[key]
		for q := head; q != 0; q = next[q-1] {
			j := q - 1
			if s, ok := match(x, b.rows[j*w:(j+1)*w], scaled, safe[j]); ok {
				b.ids[i] = code{uint32(j), s}
				break
			}
		}
		if b.ids[i].factor == 0 {
			b.ids[i] = code{uint32(len(next)), 1}
			b.rows = append(b.rows, x...)
			safe = append(safe, safeRow(x))
			next = append(next, head)
			heads[key] = len(next)
		}
	}
	return b
}

// Join two code streams without rehashing the rows. A pair of template
// indices and a relative signed exponent identify one concatenated ray.
// Only accept joins that do not increase the dictionary's FMA count.
func join(x, y block) (block, bool) {
	type pair struct {
		l, r  uint32
		delta int
	}
	b := block{group{x.width + y.width, nil}, make([]code, len(x.ids))}
	type entry struct {
		idx   uint32
		scale float32
	}
	seen := map[pair]entry{}
	for i, l := range x.ids {
		r := y.ids[i]
		u, v := math.Float32bits(l.factor), math.Float32bits(r.factor)
		key := pair{l.index, r.index, int(v>>23&255) - int(u>>23&255) + int((u^v)>>31)*512}
		e, ok := seen[key]
		if !ok {
			if len(b.rows)+b.width > len(x.rows)+len(y.rows) {
				return block{}, false
			}
			e = entry{uint32(len(seen)), l.factor}
			seen[key] = e
			for _, z := range x.rows[int(l.index)*x.width : (int(l.index)+1)*x.width] {
				b.rows = append(b.rows, z*l.factor)
			}
			for _, z := range y.rows[int(r.index)*y.width : (int(r.index)+1)*y.width] {
				b.rows = append(b.rows, z*r.factor)
			}
		}
		scale := l.factor / e.scale
		if math.Float32bits(scale)&0x7fffffff < 1<<23 || math.IsInf(float64(scale), 0) {
			return block{}, false
		}
		b.ids[i] = code{e.idx, scale}
	}
	return b, true
}

// Bytes counts the payload (dictionary floats, indices and scales) only.
func (d *Dictionary) Bytes() int {
	size := 4*len(d.offsets) + 4*len(d.raw) + 8*len(d.codes)
	for _, g := range d.groups {
		size += 4 * len(g.rows)
	}
	return size
}

// Groups returns the number of compressed column groups. Zero denotes a dense fallback.
func (d *Dictionary) Groups() int { return len(d.groups) }

// Rows returns the sum of the group vocabulary sizes.
func (d *Dictionary) Rows() int { return d.count }

// ProductsPerColumn counts scalar products for one column of the result.
// The three terms are dictionary coefficients times B, scaled references
// to those partial sums, and individual corrections times B. A dense
// fallback returns (m*k, 0, 0). This is a count of terms in the algebraic
// expression. It excludes setup, decoding, padding and memory traffic.
func (d *Dictionary) ProductsPerColumn() (basis, references, corrections int) {
	if len(d.groups) == 0 {
		return len(d.raw), 0, 0
	}
	for _, g := range d.groups {
		basis += len(g.rows)
	}
	references = d.m * len(d.groups)
	return basis, references, len(d.codes) - references
}

// Mul computes C = A B from the encoded A without materializing A.
// As in other factored products, intermediate sums must fit in float32.
// C must not overlap B.
func (d *Dictionary) Mul(c, b []float32, n int) {
	if !shape(c, d.m, n) || !shape(b, d.k, n) {
		panic("fmatrix: invalid shape")
	}
	if len(c) == 0 {
		return
	}
	if len(d.groups) == 0 {
		Mul(c, d.raw, b, d.m, d.k, n)
		return
	}
	tmp, _ := d.work.Get().(*[]float32)
	if tmp == nil {
		tmp = new([]float32)
	}
	if cap(*tmp) < d.count*n {
		*tmp = make([]float32, d.count*n)
	}
	t := (*tmp)[:d.count*n]
	off, start := 0, 0
	for _, g := range d.groups {
		r := len(g.rows) / g.width
		Mul(t[off:off+r*n], g.rows, b[start:start+g.width*n], r, g.width, n)
		off += r * n
		start += g.width * n
	}
	if d.offsets != nil {
		patchReduce(c, t, b, d.codes, d.offsets, d.m, n)
	} else {
		reduce(c, t, d.codes, d.m, n, len(d.groups))
	}
	d.work.Put(tmp)
}
func scalarReduce(c, t []float32, ids []code, m, n, groups, start int) {
	for i := 0; i < m; i++ {
		for j := start; j < n; j++ {
			var sum float32
			for _, id := range ids[i*groups : (i+1)*groups] {
				sum += id.factor * t[int(id.index)*n+j]
			}
			c[i*n+j] = sum
		}
	}
}
