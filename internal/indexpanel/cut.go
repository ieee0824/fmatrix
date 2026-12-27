//go:build !armprobe || cutsprobe

package indexpanel

// CutMode selects a column tree policy. Every policy falls back to a
// one-bit-per-column lookup plan when a row cannot be encoded exactly.
type CutMode byte

const (
	CutPath   CutMode = iota // given column order, no coordinate flips
	CutPlain                 // minimum disagreement tree, no flips
	CutMean                  // MST with cheaper edge orientations
	CutBound                 // try an exact radius search on that topology
	CutRescue                // then try the complete class of signed stars
	CutUnion                 // MST subtrees plus any three singletons
	CutBlocks                // fixed blocks of up to three columns, with polarities
)

// CutOptions.Width selects a fixed number of bytes per row (2 or 3).
// The two enlarged alphabets require 128 columns and width 3.
// GoOnly is an ablation for the fixed-width tree scan.
type CutOptions struct {
	Mode   CutMode
	Width  int
	GoOnly bool
}

type CutPlan struct {
	m, k     int
	data     []byte
	fallback *BinaryLUT
}

func (p *CutPlan) Bytes() int {
	n := len(p.data)
	if p.fallback != nil {
		n += p.fallback.Bytes()
	}
	return n
}
func (p *CutPlan) WorkLen4() int {
	if p.fallback != nil {
		return p.fallback.WorkLen4()
	}
	return 2 * 258 // 256 signed entries and the two root values
}
func (p *CutPlan) Width() int  { return int(p.data[0] & 15) }
func (p *CutPlan) Route() byte { return (p.data[0] >> 4) & 7 }

// The header contains width, the executed format and a Go-only flag.
// Column and parent bytes follow, then the constant-stride row stream.
// m and k are the common shape, including when falling back to the LUT.
const (
	cutOrdered byte = 1 + iota
	cutAdjusted
	cutStarred
	cutMerged
	cutPartition
)
const cutGo = 128

func PackCut(a []int8, m, k int, opts CutOptions) (*CutPlan, error) {
	width := opts.Width
	if m <= 0 || m > int(^uint(0)>>1)/32 || k < 1 || k > 128 || m > len(a)/k || m*k != len(a) || opts.Mode > CutBlocks ||
		(width != 2 && width != 3) || opts.Mode >= CutUnion && (width != 3 || k != 128) {
		return nil, ErrShape
	}
	for _, x := range a {
		if uint8(x) > 1 {
			return nil, ErrShape
		}
	}
	p := &CutPlan{m: m, k: k}
	if opts.Mode == CutBlocks {
		p.data = cutBlockData(a, m)
	} else {
		var t cutTree
		if opts.Mode == CutPath {
			t = cutPath(k)
		} else {
			t = cutMST(a, m, k, opts.Mode >= CutMean)
		}
		if opts.Mode == CutUnion {
			p.data = t.unionData(a, m)
		} else {
			data := make([]byte, 1+2*k+width*m)
			emit := func(route byte) bool {
				if !t.encode(data[1+2*k:], a, width) {
					return false
				}
				data[0] = byte(width) | (route << 4)
				copy(data[1:1+k], t.col[:k])
				copy(data[1+k:1+2*k], t.parent[:k])
				p.data = data
				return true
			}
			if !emit(cutOrdered) && opts.Mode >= CutBound {
				if !t.repairSigns(a, width) || !emit(cutAdjusted) {
					if opts.Mode == CutRescue {
						star, ok := cutFindStar(a, m, k, width)
						if ok {
							t = star
							emit(cutStarred)
						}
					}
				}
			}
		}
	}
	if p.data == nil {
		f, err := PackBinaryLUT(a, m, k, 8)
		if err != nil {
			return nil, err
		}
		p.data = []byte{0}
		p.fallback = f
	} else if opts.GoOnly {
		p.data[0] |= cutGo
	}
	return p, nil
}

func (t *cutTree) encode(dst []byte, a []int8, width int) bool {
	var y [128]byte
	for off := 0; off < len(a); off += t.k {
		row := a[off : off+t.k]
		v := dst[:width]
		clear(v)
		for j, c := range t.col[:t.k] {
			y[j] = byte(row[c&127]) ^ (c >> 7)
		}
		v[0] = y[0] << 7
		n := 0
		for j := 1; j < t.k; j++ {
			parent := y[t.parent[j]]
			if parent != y[j] {
				if n == width {
					return false
				}
				v[n] = byte(j) | parent<<7
				n++
			}
		}
		dst = dst[width:]
	}
	return true
}

func cutNeg(x uint64) uint64 { return roundAdd(^x, 0x0001000100010001, false) }

// Store a positive and a negative copy, including both spellings
// of zero. Each lane of a partial sum has magnitude at most 128*128.
func cutBuildGo(w []uint32, b []int8, cols, parents []byte) {
	var z uint64
	for v, c := range cols {
		a := codeInput(b, int(c&127), false)
		if c >= 128 {
			z = roundAdd(z, a, false)
			a = cutNeg(a)
		}
		putRoundEntry(w, v, a)
	}
	for v := len(cols) - 1; v > 0; v-- {
		x := roundEntry(w, v)
		parent := int(parents[v])
		putRoundEntry(w, parent, roundAdd(roundEntry(w, parent), x, false))
		putRoundEntry(w, v+128, cutNeg(x))
	}
	putRoundEntry(w, 256, z)
	putRoundEntry(w, 257, roundAdd(z, roundEntry(w, 0), false))
	putRoundEntry(w, 0, 0)
	putRoundEntry(w, 128, 0)
}

func cutScanGo(dst []int32, w []uint32, rows []byte, width int) {
	for i := 0; i < len(dst); i += 4 {
		sum := roundEntry(w, 256+int(rows[0]>>7))
		for _, j := range rows[:width] {
			sum = roundAdd(sum, roundEntry(w, int(j)), false)
		}
		projectStore(dst[i:], sum)
		rows = rows[width:]
	}
}

// Mul4 rebuilds all referenced values, including the two constants.
// Caller-owned buffers must be disjoint.
func (p *CutPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(b) != 4*p.k || len(dst)%4 != 0 || len(dst)/4 != p.m || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.fallback != nil {
		return p.fallback.Mul4(dst, b, w)
	}
	native := p.data[0]&cutGo == 0
	if p.Route() == cutPartition {
		return p.mulBlocks(dst, b, w, native)
	}
	k := p.k
	cols, parents := p.data[1:1+k], p.data[1+k:1+2*k]
	if p.Route() == cutMerged {
		return p.mulUnion(dst, b, w, cols, parents, native)
	}
	rows := p.data[1+2*k:]
	if !native || !cutNativeBuild(w, b, cols, parents) {
		cutBuildGo(w, b, cols, parents)
	}
	if !native || !cutNativeScan(dst, w, rows, p.Width()) {
		cutScanGo(dst, w, rows, p.Width())
	}
	return nil
}
