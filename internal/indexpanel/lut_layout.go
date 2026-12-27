//go:build !armprobe || (cutsprobe && pitchprobe)

package indexpanel

// LUTLayout selects a fixed bijection of the 256 keys within each table.
// The row loop can use the same addresses and instructions as BinaryLUT
// after the left side has been packed in that coordinate system.
type LUTLayout uint8

const (
	LayoutZero LUTLayout = iota
	LayoutCommon
	LayoutStep
	LayoutCode
	LayoutReverse
	LayoutSignZero
	LayoutSignCode
)

// Each entry selects a 32-byte line (four packed outputs). Tables g and
// g+1 with g even already occupy different halves of the 128 cache sets.
var lineColors = [...][8]uint8{
	{},
	{7, 7, 7, 7, 7, 7, 7, 7},
	{0, 1, 2, 3, 4, 5, 6, 7},
	{0, 25, 42, 51, 52, 45, 30, 7},
	{7, 30, 45, 52, 51, 42, 25, 0},
}

type LayoutPlan struct {
	m      int
	rows   []byte
	color  LUTLayout
	signed bool
}

func PackLayout(a []int8, m, k int, mode LUTLayout) (*LayoutPlan, error) {
	if k != 128 || mode > LayoutSignCode {
		return nil, ErrShape
	}
	q, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	p := &LayoutPlan{m: m, rows: q.rows, color: mode, signed: mode >= LayoutSignZero}
	switch mode {
	case LayoutSignZero:
		p.color = LayoutZero
	case LayoutSignCode:
		p.color = LayoutCode
	}
	for i := range p.rows {
		p.rows[i] ^= lineColors[p.color][(i&15)>>1] << 2
	}
	return p, nil
}

func (p *LayoutPlan) Bytes() int    { return len(p.rows) }
func (p *LayoutPlan) WorkLen4() int { return 16 * 256 * 2 }

// Build in logical key order. Moving the zero entry, both indices of
// each table update and the selectors gives exactly the same sum.
func permutedBlock(w []uint32, c int, terms *[8]uint64) {
	putRoundEntry(w, c, 0)
	for j, d := range terms {
		for i := range 1 << j {
			next := roundAdd(roundEntry(w, i^c), d, false)
			putRoundEntry(w, (i|1<<j)^c, next)
		}
	}
}

// In physical key order y, a selected bit of x=y XOR c contributes
// c_j*b_j + y_j*(1-2*c_j)*b_j. Use 16-bit lanes throughout so negating
// -128 is exact. The same instructions are used for zero and mixed c.
func signedBlock(w []uint32, c int, terms *[8]uint64) {
	var seed uint64
	for j, x := range terms {
		mask := uint64(0) - uint64((c>>j)&1)
		seed = roundAdd(seed, x&mask, false)
		terms[j] = roundAdd(x^mask, mask&0x0001000100010001, false)
	}
	roundBlockGo(w, seed, terms[:], false)
}

func (p *LayoutPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*128 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	for g := range 16 {
		var terms [8]uint64
		for j := range terms {
			terms[j] = codeInput(b, 8*g+j, false)
		}
		block := w[g*512 : (g+1)*512]
		c := int(lineColors[p.color][g>>1]) << 2
		if p.signed {
			signedBlock(block, c, &terms)
		} else {
			permutedBlock(block, c, &terms)
		}
	}
	if cutLUTNative(dst, w, p.rows, 8) {
		return nil
	}
	for i := range p.m {
		var sum uint64
		for g, key := range p.rows[i*16 : i*16+16] {
			sum = roundAdd(sum, roundEntry(w, 256*g+int(key)), false)
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
