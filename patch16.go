package fmatrix

import (
	"cmp"
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
)

// Patch16 stores both inputs for reuse. It owns its bytes. The left
// operand consists of scaled row references and exact sparse corrections.
// The right operand is compressed in the order in which it is consumed.
type Patch16 struct {
	m, k, n, left int
	data          []byte
}

// Bytes includes the two length words, references, residuals and B.
func (p *Patch16) Bytes() int { return len(p.data) }

// LeftBytes includes both length words and the complete A representation.
func (p *Patch16) LeftBytes() int { return p.left }

// AppendTo appends a compact payload for the Pi's patch16-combined mode.
func (p *Patch16) AppendTo(dst []byte) []byte { return append(dst, p.data...) }

// Unpack recovers both original row-major operands into disjoint slices.
// Use this to retrieve an input after releasing its source. MulPatch16
// does not require or call Unpack.
func (p *Patch16) Unpack(a, b []float32) {
	p.unpack(a, b, false)
}

func (p *Patch16) unpack(a, b []float32, narrow bool) {
	if !shape(a, p.m, p.k) || !shape(b, p.k, p.n) {
		panic("fmatrix: invalid Patch16 destination")
	}
	le := binary.LittleEndian
	end := 8 + int(le.Uint32(p.data))
	left := Row16{p.m, p.k, p.data[8:end]}
	left.unpack(a, narrow)
	for corr := p.data[end:p.left]; len(corr) > 0; corr = corr[8:] {
		id := le.Uint32(corr)
		a[int(id&65535)*p.k+int(id>>16)] += math.Float32frombits(le.Uint32(corr[4:]))
	}
	var batch rowBatch
	var buf [kr * nr]float32
	pos := p.left
	for rest, start := left.data, 0; len(rest) > 0; start += batch.depth {
		rest = batch.readFormat(rest, p.m, narrow)
		for j := 0; j < p.n; j += nr {
			w, first := min(nr, p.n-j), start
			for _, g := range batch.groups[:batch.num] {
				for q := 0; q < g.width; q += kr {
					d := min(kr, g.width-q)
					pos = decodePanel(buf[:d*w], p.data, pos)
					for l := range d {
						copy(b[(first+l)*p.n+j:], buf[l*w:(l+1)*w])
					}
					first += d
				}
			}
		}
	}
}

// PackPatch16 prepares a product from a Patch dictionary and a dense B.
// The dictionary and the original operands may be released afterwards.
// It returns false if the 16-bit references or the Pi limits do not fit.
func (d *Dictionary) PackPatch16(b []float32, n int) (*Patch16, bool) {
	data, left, ok := d.AppendPiPatch16(nil, b, n, true)
	if !ok {
		return nil, false
	}
	return &Patch16{d.m, d.k, n, left, data}, true
}

// AppendPiPatch16 emits a dictionary, a stream of (depth,row,delta) records,
// then B, raw or compact (Pi app v27). Each depth is visited in order and
// never needs to be retrieved from the right operand again.
func (d *Dictionary) AppendPiPatch16(dst []byte, b []float32, n int, compact bool) ([]byte, int, bool) {
	return d.appendPiPatch(dst, b, n, compact, false)
}

func (d *Dictionary) appendPiPatch(dst []byte, b []float32, n int, compact, narrow bool) ([]byte, int, bool) {
	if n < 1 || n > 8192 || !shape(b, d.k, n) {
		return dst, 0, false
	}
	flat, offsets, ok := d.splitPatch()
	if !ok {
		return dst, 0, false
	}
	start := len(dst)
	le := binary.LittleEndian
	out, ok := flat.appendRowsFormat(le.AppendUint64(dst, 0), narrow)
	if !ok {
		return dst, 0, false
	}
	le.PutUint32(out[start:], uint32(len(out)-start-8))
	le.PutUint32(out[start+4:], uint32(len(offsets)))
	for i := range offsets {
		offsets[i].index = bits.RotateLeft32(offsets[i].index, 16)
	}
	slices.SortFunc(offsets, func(a, b code) int { return cmp.Compare(a.index, b.index) })
	out = slices.Grow(out, 8*len(offsets))
	for _, e := range offsets {
		out = le.AppendUint32(out, e.index)
		out = le.AppendUint32(out, math.Float32bits(e.factor))
	}
	left := len(out) - start
	if compact {
		out = flat.appendPanelRight(out, b, n)
	} else {
		out = slices.Grow(out, 4*len(b))
		for _, v := range b {
			out = le.AppendUint32(out, math.Float32bits(v))
		}
	}
	return out, left, true
}

// MulPatch16 writes the product to c without materializing either operand.
// Corrections in a batch are applied before that batch's dictionary terms.
func (w *DictionaryWorkspace) MulPatch16(c []float32, p *Patch16) {
	if !shape(c, p.m, p.n) {
		panic("fmatrix: invalid Patch16 product")
	}
	end := 8 + int(binary.LittleEndian.Uint32(p.data))
	a := Row16{p.m, p.k, p.data[8:end]}
	w.mulRows(c, &a, nil, p.n, p.data[p.left:], p.data[end:p.left], false)
}

// The cursor restarts at each output column panel, then moves forward
// by the batch's total depth. Only internally encoded input reaches here.
func correctPanel(c, right []float32, corr []byte, n, width, first, d int) []byte {
	le := binary.LittleEndian
	for len(corr) > 0 {
		key := le.Uint32(corr)
		l := int(key>>16) - first
		if l >= d {
			break
		}
		i := int(key & 65535)
		delta := math.Float32frombits(le.Uint32(corr[4:]))
		row := c[i*n:][:width]
		for j, x := range right[l*width:][:width] {
			row[j] += delta * x
		}
		corr = corr[8:]
	}
	return corr
}
