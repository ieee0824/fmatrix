package fmatrix

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
)

// ErrPatchEncoding means the matrix did not fit the requested lossless
// format, the encoded left side was no smaller than FP32, or an input was
// unsuitable for the Pi's normal-float / signed-zero arithmetic.
var ErrPatchEncoding = errors.New("fmatrix: input unsuitable for patch encoding")

// PackPatchConsensus prepares a reusable left operand directly from A.
// Three disjoint parts nominate scale-equivalent prototypes. A small set
// of witnesses votes independently at each coordinate. Every candidate
// is verified against the original row before a code is emitted.
//
// referenceBits may be 8, 16, or 0 for the narrowest supported format.
// The returned object owns its data. No full dictionary of row codes is
// retained, and a failed encoding does not make a dense fallback copy.
func PackPatchConsensus(a []float32, m, k, width, referenceBits int) (*PatchLeft, bool) {
	if !shape(a, m, k) {
		return nil, false
	}
	p, err := buildConsensus(m, k, width, referenceBits, func(start, w int) ([]float32, int, error) {
		return a[start:], k, nil
	})
	return p, err == nil
}

// ReadPatchConsensus reads an FP32 row-major little-endian left operand.
// Only one group of m*min(k,width) floats is staged. Each input byte is
// read once on success, even if automatic selection needs wide references.
// The reader must present a stable view of the input for the whole call.
func ReadPatchConsensus(r io.ReaderAt, m, k, width, referenceBits int) (*PatchLeft, error) {
	if r == nil {
		return nil, ErrPatchEncoding
	}
	var tile []float32
	var buf []byte
	return buildConsensus(m, k, width, referenceBits, func(start, w int) ([]float32, int, error) {
		if tile == nil {
			tile = make([]float32, m*w)
			buf = make([]byte, 4*w)
		}
		for i := range m {
			n, err := r.ReadAt(buf[:4*w], int64(4*(i*k+start)))
			if n != 4*w {
				if err == nil || err == io.EOF {
					err = io.ErrUnexpectedEOF
				}
				return nil, 0, err
			}
			if err != nil && err != io.EOF {
				return nil, 0, err
			}
			for j := range w {
				tile[i*w+j] = math.Float32frombits(binary.LittleEndian.Uint32(buf[4*j:]))
			}
		}
		return tile[:m*w], w, nil
	})
}

// PatchLayout describes the exact number of terms in each output column
// of a PatchLeft product. BasisProducts counts products forming the tables.
type PatchLayout struct {
	Groups, Batches, Prototypes, MaxPrototypes int
	BasisProducts, References, Corrections     int
}

// Layout inspects only group headers and does not reconstruct A.
func (p *PatchLeft) Layout() PatchLayout {
	a, c := p.split()
	v := PatchLayout{Corrections: len(c) / 8}
	var batch rowBatch
	for rest := a.data; len(rest) > 0; {
		rest = batch.readFormat(rest, p.m, p.narrow)
		v.Batches++
		v.Groups += batch.num
		for _, g := range batch.groups[:batch.num] {
			v.Prototypes += g.count
			v.MaxPrototypes = max(v.MaxPrototypes, g.count)
			v.BasisProducts += g.width * g.count
		}
	}
	v.References = v.Groups * p.m
	return v
}

const sampleLimit = 256

// A signature indexes both a few source rows and a chain of matching
// prototypes. Store one-based links so zero indicates the end of a chain.
type consensusBucket struct {
	seen    uint16
	witness [3]uint16
	head    uint8
}
type consensusSegment struct {
	first, end int
	index      map[uint64]int
	buckets    []consensusBucket
}

func (s *consensusSegment) init(first, end int) {
	s.first, s.end = first, end
	if s.index == nil {
		s.index = make(map[uint64]int)
	} else {
		clear(s.index)
	}
	s.buckets = s.buckets[:0]
}
func (s *consensusSegment) locate(x []float32, create bool) *consensusBucket {
	h := signature(x[s.first:s.end], true)
	id, ok := s.index[h]
	if !ok {
		if !create {
			return nil
		}
		id = len(s.buckets)
		s.index[h] = id
		s.buckets = append(s.buckets, consensusBucket{})
	}
	return &s.buckets[id]
}

type prototypeIndex struct {
	parts               [3]consensusSegment
	next                [128][3]uint8
	safe                [128]bool
	rows, proposal      []float32
	scratch             []code
	deltas              []uint64
	count, lanes, width int
}

func (g *prototypeIndex) reset(a []float32, m, stride, w int) {
	g.count, g.lanes, g.width = 0, min(3, w), w
	g.rows = g.rows[:0]
	g.deltas = g.deltas[:0]
	g.proposal = slices.Grow(g.proposal[:0], w)[:w]
	g.scratch = slices.Grow(g.scratch[:0], w/8)[:0]
	for l := range g.lanes {
		g.parts[l].init(l*w/g.lanes, (l+1)*w/g.lanes)
	}
	// Deterministic samples spanning the row range, with bounded memory
	// even if almost all the segments are unique.
	n := min(sampleLimit, m)
	for i := range n {
		row := i * m / n
		x := a[row*stride:][:w]
		for l := range g.lanes {
			b := g.parts[l].locate(x, true)
			if b.seen < 3 {
				b.witness[b.seen] = uint16(row)
			}
			b.seen++
		}
	}
}

func normalBits(x float32) bool {
	u := math.Float32bits(x) & 0x7fffffff
	return u == 0 || u >= 1<<23 && u < 0x7f800000
}

// Use the most frequent matching segment to align three witnesses.
// If no two scaled values agree bit for bit, keep the source value.
func (g *prototypeIndex) propose(a, x []float32, stride, l int, b *consensusBucket) []float32 {
	if b == nil || b.seen < 3 {
		return x
	}
	var q [3][]float32
	var scale [3]float32
	lo, hi := g.parts[l].first, g.parts[l].end
	for z, id := range b.witness {
		q[z] = a[int(id)*stride:][:len(x)]
		scale[z] = scaleAt(x[lo:hi], q[z][lo:hi])
	}
	for j, v := range x {
		u0, u1, u2 := scale[0]*q[0][j], scale[1]*q[1][j], scale[2]*q[2][j]
		b0, b1, b2 := math.Float32bits(u0), math.Float32bits(u1), math.Float32bits(u2)
		if b0 == b1 || b0 == b2 {
			v = u0
		} else if b1 == b2 {
			v = u1
		}
		g.proposal[j] = v
	}
	return g.proposal
}

// All accepted scales are signed powers of two. Nonzero products have
// to remain normal, and residuals must also survive VFP11 run-fast mode.
// A whole rejected row never modifies the already emitted corrections.
func (g *prototypeIndex) verify(x, y []float32, scale float32, safe bool) bool {
	g.scratch = g.scratch[:0]
	if safe && safeScale(scale) && fastMatch(x, y, scale) {
		return true
	}
	v, ok := corrections(g.scratch, x, y, 0, scale)
	if !ok {
		return false
	}
	for _, c := range v {
		j := c.index &^ original
		if !normalBits(c.factor) || c.factor == 0 || !normalBits(x[j]) ||
			math.Float32bits(float32(y[j]*scale)+c.factor) != math.Float32bits(x[j]) {
			return false
		}
	}
	g.scratch = v
	return true
}

func (g *prototypeIndex) add(y []float32) int {
	id := g.count
	g.count++
	g.safe[id] = safeRow(y)
	g.rows = append(g.rows, y...)
	for l := range g.lanes {
		b := g.parts[l].locate(y, true)
		g.next[id][l] = b.head
		b.head = uint8(id + 1)
	}
	return id
}

// Link the prototype under its own signatures. A collision or failure
// with one entry must not hide a later candidate sharing the same key.
func (g *prototypeIndex) match(a, x []float32, stride, limit int) (int, float32, bool) {
	var seed *consensusBucket
	lane := 0
	for l := range g.lanes {
		part := &g.parts[l]
		b := part.locate(x, false)
		if b == nil {
			continue
		}
		if seed == nil || b.seen > seed.seen {
			seed, lane = b, l
		}
		for link := b.head; link != 0; {
			id := int(link) - 1
			y := g.rows[id*g.width:][:g.width]
			s := scaleAt(x[part.first:part.end], y[part.first:part.end])
			if g.verify(x, y, s, g.safe[id]) {
				return id, s, true
			}
			link = g.next[id][l]
		}
	}
	if g.count >= limit {
		return 0, 0, false
	}
	for _, v := range x {
		if !normalBits(v) {
			return 0, 0, false
		}
	}
	y := g.propose(a, x, stride, lane, seed)
	if &y[0] != &x[0] && g.verify(x, y, 1, false) {
		valid := true
		for _, v := range y {
			if !normalBits(v) {
				valid = false
				break
			}
		}
		if valid {
			return g.add(y), 1, true
		}
	}
	g.scratch = g.scratch[:0]
	return g.add(x), 1, true
}

// The whole tag stream starts in 16-bit form. It can be narrowed in
// place after the last group. No reread of A is needed if even the
// very last group has a ninth prototype or a wider exponent.
type consensusBook struct {
	data, changes                []byte
	refs                         []uint16
	m, pitch, start, count, rows int
	narrow                       bool
}

func (d *consensusBook) finish() {
	if d.count == 0 {
		return
	}
	le := binary.LittleEndian
	le.PutUint32(d.data[d.start:], uint32(d.count))
	d.data = slices.Grow(d.data, 2*d.m*d.count+2)
	for i := range d.m {
		for _, ref := range d.refs[i*d.pitch:][:d.count] {
			d.data = le.AppendUint16(d.data, ref)
		}
	}
	if len(d.data)&3 != 0 {
		d.data = le.AppendUint16(d.data, 0)
	}
	d.rows, d.count = 0, 0
}

func (d *consensusBook) push(g *prototypeIndex, refs []uint16) {
	le := binary.LittleEndian
	if d.rows+g.count > 128 || d.count == 16 {
		d.finish()
	}
	if d.count == 0 {
		d.start = len(d.data)
		d.data = le.AppendUint32(d.data, 0)
	}
	d.data = slices.Grow(d.data, 4+4*len(g.rows))
	d.data = le.AppendUint32(d.data, uint32(g.width|g.count<<16))
	for _, v := range g.rows {
		d.data = le.AppendUint32(d.data, math.Float32bits(v))
	}
	for i, ref := range refs {
		d.refs[i*d.pitch+d.count] = ref + uint16(d.rows)
	}
	d.count++
	d.rows += g.count
	// Lexicographic (depth, row) order per group is sufficient because
	// every later group starts strictly after this one.
	slices.Sort(g.deltas)
	d.changes = slices.Grow(d.changes, 8*len(g.deltas))
	for _, delta := range g.deltas {
		d.changes = le.AppendUint32(d.changes, uint32(delta>>32))
		d.changes = le.AppendUint32(d.changes, uint32(delta))
	}
}

func narrowBook(src []byte, m int) []byte {
	dst := src[:0]
	var batch rowBatch
	for len(src) > 0 {
		next := batch.read(src, m)
		header := len(src) - len(next) - (len(batch.refs)+3)&^3
		dst = append(dst, src[:header]...)
		// Each reader advances by two bytes, each writer by one.
		for i := range m {
			for j, g := range batch.groups[:batch.num] {
				row, scale := rowCode(batch.refs[2*(i*batch.num+j):])
				v, ok := byteCode(row-g.base, scale)
				if !ok {
					panic("fmatrix: inconsistent narrow reference")
				}
				dst = append(dst, v)
			}
		}
		for len(dst)&3 != 0 {
			dst = append(dst, 0)
		}
		src = next
	}
	return dst
}

func buildConsensus(m, k, width, referenceBits int, source func(start, w int) ([]float32, int, error)) (*PatchLeft, error) {
	if min(m, k, width) < 1 || max(m, k, width) > 8192 || referenceBits != 0 && referenceBits != 8 && referenceBits != 16 {
		return nil, ErrPatchEncoding
	}
	limit := 128
	if referenceBits == 8 {
		limit = 8
	}
	num := (k + width - 1) / width
	pitch := min(16, num)
	d := consensusBook{m: m, pitch: pitch, refs: make([]uint16, m*pitch), data: make([]byte, 8), narrow: referenceBits != 16}
	var g prototypeIndex
	refs := make([]uint16, m)
	for start := 0; start < k; start += width {
		w := min(width, k-start)
		a, stride, err := source(start, w)
		if err != nil {
			return nil, err
		}
		g.reset(a, m, stride, w)
		for i := range m {
			x := a[i*stride:][:w]
			id, scale, ok := g.match(a, x, stride, limit)
			if !ok {
				return nil, ErrPatchEncoding
			}
			if d.narrow {
				if _, fits := byteCode(id, scale); !fits {
					if referenceBits == 8 {
						return nil, ErrPatchEncoding
					}
					d.narrow = false
				}
			}
			refs[i] = uint16(math.Float32bits(scale)>>16) | uint16(id)
			for _, entry := range g.scratch {
				col := start + int(entry.index&^original)
				g.deltas = append(g.deltas, uint64(col)<<48|uint64(i)<<32|uint64(math.Float32bits(entry.factor)))
			}
		}
		d.push(&g, refs)
		// At most half the bytes in the book can be removed by
		// narrowing. Reject an unprofitable prefix before continuing.
		if len(d.data)/2+len(d.changes) >= 4*m*k {
			return nil, ErrPatchEncoding
		}
	}
	d.finish()
	if d.narrow {
		d.data = d.data[:8+len(narrowBook(d.data[8:], m))]
	}
	n := len(d.data) + len(d.changes)
	if n >= 4*m*k {
		return nil, ErrPatchEncoding
	}
	data := make([]byte, n)
	binary.LittleEndian.PutUint32(data, uint32(len(d.data)-8))
	binary.LittleEndian.PutUint32(data[4:], uint32(len(d.changes)/8))
	copy(data[8:], d.data[8:])
	copy(data[len(d.data):], d.changes)
	return &PatchLeft{m, k, d.narrow, data}, nil
}
