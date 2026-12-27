//go:build !armprobe || streamprobe

package indexpanel

// These modes change only the representation and traversal of a fixed
// pair of tables. Neither the selected width nor the prediction changes.
type StreamLines byte
type StreamPatches byte

const (
	StreamLoad StreamLines = iota + 1
	StreamSigned
	StreamMask
	StreamAtoms
)
const (
	StreamTriples StreamPatches = iota
	StreamWords
	StreamRows
)

type StreamPlan AxisPlan

func (p *StreamPlan) Encoded() bool { return (*AxisPlan)(p).Encoded() }
func (p *StreamPlan) Span() int     { return (*AxisPlan)(p).Span() }
func (p *StreamPlan) Bytes() int    { return (*AxisPlan)(p).Bytes() }
func (p *StreamPlan) WorkLen4() int {
	if p.Encoded() {
		return 0
	}
	return (*AxisPlan)(p).WorkLen4()
}

func linePrefix(d []byte, n int) int {
	i := 0
	for range n {
		i += 1 + int(d[i])
	}
	return i
}

// RecodeStreams accepts an immutable two-axis plan with unit corrections.
// The mode fits the existing one-byte header. No reference to the source
// byte image is retained after a conversion. Direct and LUT fallbacks are
// immutable and may be shared.
func RecodeStreams(z *InsidePlan, kind StreamLines, fix StreamPatches) (*StreamPlan, error) {
	if z == nil || z.p == nil || z.p.m < 1 || z.digits || kind < StreamLoad || kind > StreamAtoms || fix > StreamRows {
		return nil, ErrShape
	}
	v := *z.p
	if !z.Encoded() {
		return (*StreamPlan)(&v), nil
	}
	prefix := 4 + int(v.data[3])
	q := z.Span()
	h := (v.m + q - 1) / q
	d := v.data[prefix:]
	nh := linePrefix(d, h)
	hi, lo := d[:nh], d[nh:]
	nl := linePrefix(lo, q)
	end := lo[nl:]
	lo = lo[:nl]
	if kind >= StreamMask {
		hi = packLineBlocks(hi, h, kind == StreamAtoms)
		lo = packLineBlocks(lo, q, kind == StreamAtoms)
	}
	if len(end) != 0 {
		switch fix {
		case StreamWords:
			end = packPatchWords(end)
		case StreamRows:
			end = packPatchRows(end, v.k)
		}
	}
	b := make([]byte, prefix+len(hi)+len(lo)+len(end))
	copy(b, v.data[:prefix])
	b[0] = 0x40 | byte(kind)<<2 | byte(fix)
	i := prefix + copy(b[prefix:], hi)
	i += copy(b[i:], lo)
	copy(b[i:], end)
	v.data = b
	return (*StreamPlan)(&v), nil
}

func streamFill(w []uint32, base cartVec, b []int8, d []byte, kind StreamLines) []byte {
	if kind >= StreamMask {
		if len(w) >= 8 {
			n := streamNativeBlocks(w, b, d, radixPacked(base), kind == StreamAtoms)
			if n == 0 {
				return lineBlocksGo(w, base, b, d, kind == StreamAtoms)
			}
			d = d[n:]
			w = w[len(w)&^7:]
		}
		if len(w) == 0 {
			return d
		}
	}
	if n := streamNativePlain(w, b, d, radixPacked(base), kind == StreamLoad); n != 0 {
		return d[n:]
	}
	return radixLines(w, base, b, d, true)
}

func streamFix(dst []int32, b []int8, d []byte, kind StreamLines, fix StreamPatches) {
	if len(d) == 0 {
		return
	}
	if streamNativePatch(dst, b, d, kind == StreamLoad, fix) {
		return
	}
	switch fix {
	case StreamWords:
		patchWordsGo(dst, b, d)
	case StreamRows:
		patchRowsGo(dst, b, d)
	default:
		if !radixNativePatch(dst, b, d) {
			axisPatch(dst, b, d)
		}
	}
}

func (p *StreamPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.Encoded() {
		return (*AxisPlan)(p).Mul4(dst, b, w)
	}
	hi, lo := insideTables(dst, p.Span())
	n := 4 + int(p.data[3])
	base := axisAccumulate(cartVec{}, b, p.data[4:n])
	kind := StreamLines(p.data[0] >> 2 & 15)
	fix := StreamPatches(p.data[0] & 3)
	d := streamFill(hi, base, b, p.data[n:], kind)
	d = streamFill(lo, cartVec{}, b, d, kind)
	insideCross(dst, hi, lo, true, true)
	streamFix(dst, b, d, kind, fix)
	return nil
}
