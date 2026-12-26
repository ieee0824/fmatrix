//go:build !armprobe || repairprobe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// RepairOptions chooses a bounded candidate search. The decision to
// return a plan is always based on a full, exact verification. A zero
// allowance is meaningful. Windows should span the usual row space.
type RepairOptions struct {
	Groups, Windows, RowsPerWindow, MaxExceptions int
	Compact                                       bool
	// Separate uses only the sample of smallest dimension (first on ties).
	// The default intersects all sample spaces.
	Separate bool
	// Rewrite bypasses the one-exchange test for a matched control.
	Rewrite bool
	// Residual stores the exact discrepancy at the original free
	// coordinates. Mutually exclusive with Rewrite.
	Residual bool
}

// Repaired retains the mask of an exact surrogate in each corrected
// position. It never branches on exceptions inside the common scan.
// Queries may run concurrently using separate destinations and work.
type Repaired struct {
	main          *Projection
	patch         []uint32
	rows          []uint32
	raw           []byte
	degree, swaps int
	fast          bool
	dict          *repairDictionary
}

func (p *Repaired) Dimension() int { return p.main.rank }
func (p *Repaired) Bytes() int {
	n := p.main.Bytes() + 4*len(p.patch) + 4*len(p.rows) + len(p.raw)
	if p.dict != nil {
		n += 4 * (len(p.dict.start) + len(p.dict.terms))
	}
	return n
}
func (p *Repaired) WorkLen4() int {
	n := p.main.WorkLen4()
	if p.dict != nil && p.dict.count != 0 {
		// The main table is dead after the initial scan.
		n = max(n, 2*len(p.dict.start))
	}
	return n
}

// Residuals reports corrected rows and distinct corrections under Residual.
func (p *Repaired) Residuals() (rows, distinct int) {
	if p.dict == nil {
		return 0, 0
	}
	return p.dict.count, len(p.dict.start) - 1
}
func (p *Repaired) Repairs() (swaps, rewrites int) { return p.swaps, len(p.rows) }

// Accelerated returns an independent view. On ARM64 it applies the
// differences with signed widening and unrolls 16-position rewrites.
func (p *Repaired) Accelerated() *Repaired {
	q := *p
	q.fast = true
	return &q
}

// A gap is the number of skipped rows since the preceding correction.
// A 65536-row skip has no data columns. Valid exchanges never have
// equal columns. This keeps the usual repair to one 32-bit word even
// above 65536 rows, without any header per unoccupied page.
func (p *Repaired) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.main == nil || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if err := p.main.Mul4(dst, b, w); err != nil {
		return err
	}
	if p.dict != nil {
		p.applyResidual(dst, b, w)
		return nil
	}
	if p.fast && p.correctNative(dst, b) {
		return nil
	}
	row := 0
	for _, code := range p.patch {
		row += int(uint16(code)) + 1
		add, sub := 4*int(byte(code>>16)), 4*int(code>>24)
		if add == sub {
			continue
		}
		x := (*[4]int8)(b[add:])
		y := (*[4]int8)(b[sub:])
		out := (*[4]int32)(dst[4*(row-1):])
		for j := range 4 {
			out[j] += int32(x[j]) - int32(y[j])
		}
	}
	for i, pos := range p.rows {
		var value [4]int32
		for _, col := range p.raw[i*p.degree : (i+1)*p.degree] {
			x := (*[4]int8)(b[4*int(col):])
			for h := range 4 {
				value[h] += int32(x[h])
			}
		}
		*(*[4]int32)(dst[4*int(pos):]) = value
	}
	return nil
}

// Each input row is lifted by a final coordinate 1. The maps always
// cover the union of all columns, including ones absent from the pilot.
func (common *sampleSpace) sample(a projectionInput, index *[256]byte, o RepairOptions) {
	n := common.n
	frames, width := o.Windows, min(a.m, o.RowsPerWindow)
	if a.m == width {
		frames = 1
	}
	for block := 0; block < frames; block++ {
		start := int(uint64(block) * uint64(a.m-width) / uint64(max(1, frames-1)))
		s := sampleSpace{n: n}
		for i := start; i < start+width; i++ {
			var v sampleRow
			for _, j := range a.row(i) {
				v[index[j]] = 1
			}
			v[n] = 1
			s.add(&v)
		}
		if !o.Separate {
			common.constrain(&s)
		} else if block == 0 || n+1-s.rank > common.rank {
			*common = sampleSpace{n: n}
			common.constrain(&s)
		}
	}
}

func (a projectionInput) repairChart(active []byte, index *[256]byte, o RepairOptions) (*smallChart, bool) {
	n := len(active)
	common := sampleSpace{n: n}
	common.sample(a, index, o)
	if common.basis[n][n] != 0 || n-common.rank > min(32, 16*o.Groups) {
		return nil, false
	}
	for i := 0; i < a.m; i++ {
		row := a.row(i)
		if common.anchor(row, index) {
			return common.propose(active, row)
		}
	}
	return nil, false
}

type repairMap struct {
	head, next [256]uint16
	selected   [256]uint32
}

// Hashing accelerates lookup only. Compare all 64 bits and handle
// multiple equal weights when one of the columns is already present.
func bucketRepair(x uint64) byte { return byte((x * 0x9e3779b97f4a7c15) >> 56) }

func (r *repairMap) init(c *smallChart, v *smallCheck) {
	for j := 0; j < c.q; j++ {
		r.selected[c.free[j]] = 1 << j
	}
	for _, b := range c.active {
		t := bucketRepair(v.weight[b])
		r.next[b] = r.head[t]
		r.head[t] = uint16(b) + 1
	}
}

// F(x-a+b)=0 iff weight[b]=weight[a]-F(x). The zero test is valid
// only for binary rows. In particular b must be absent from x.
func (r *repairMap) exchange(row []byte, sum uint64, v *smallCheck) (byte, byte, bool) {
	var present [4]uint64
	for _, col := range row {
		present[col>>6] |= 1 << (col & 63)
	}
	for _, a := range row {
		want := v.weight[a] - sum
		for code := r.head[bucketRepair(want)]; code != 0; {
			b := byte(code - 1)
			if v.weight[b] == want && present[b>>6]&(uint64(1)<<(b&63)) == 0 {
				return a, b, true
			}
			code = r.next[b]
		}
	}
	return 0, 0, false
}

// TryRepairProjection accepts sorted, distinct positions, 1..32 per
// row. A false result is a refusal to compress, never a lossy result.
func TryRepairProjection(cols []byte, m, k, d int, o RepairOptions) (*Repaired, bool) {
	if (o.Residual && o.Rewrite) || o.Groups < 1 || o.Groups > 5 || o.Windows < 1 || o.Windows > m ||
		o.RowsPerWindow < 1 || o.MaxExceptions < 0 || o.MaxExceptions > m || uint64(m) > math.MaxUint32 {
		return nil, false
	}
	live, index, err := activeMap(cols, m, k, d, repairLimit)
	if err != nil {
		return nil, false
	}
	a := projectionInput{m: m, k: k, d: d, cols: cols}
	c, ok := a.repairChart(live, &index, o)
	if !ok {
		return nil, false
	}
	base, v := c.certificate(m, k, o.Groups)
	if base == nil {
		return nil, false
	}
	p := &Repaired{main: base, degree: d}
	var codes repairKeys
	if o.Residual {
		p.dict = &repairDictionary{start: []uint32{0}}
		codes = newRepairKeys(o.MaxExceptions)
	}
	base.paired = true
	q := c.q
	if q != 0 {
		if o.Compact {
			size := projectionBytes(m, q)
			if size < 0 {
				return nil, false
			}
			base.bits = make([]byte, size)
		} else {
			base.words = make([]uint32, m)
		}
	}
	var r repairMap
	r.init(c, &v)
	cursor, at, shift := 0, 0, 0
	var acc uint64
	for i := 0; i < m; i++ {
		row := a.row(i)
		sum := v.seed
		var mask uint32
		for _, x := range row {
			sum += v.weight[x]
			mask |= r.selected[x]
		}
		if sum != 0 && p.dict != nil {
			if p.dict.count >= o.MaxExceptions {
				return nil, false
			}
			id, fresh := codes.intern(sum)
			if id == 0 {
				return nil, false
			}
			if fresh {
				p.dict.add(c.active, base, mask, row)
			}
			p.patch, cursor = appendCorrection(p.patch, cursor, i, id)
			p.dict.count++
		} else if sum != 0 {
			if p.swaps+len(p.rows) >= o.MaxExceptions {
				return nil, false
			}
			var plus, minus byte
			found := false
			if !o.Rewrite {
				plus, minus, found = r.exchange(row, sum, &v)
			}
			if found {
				mask ^= r.selected[plus] | r.selected[minus]
				p.patch, cursor = appendCorrection(p.patch, cursor, i, uint16(plus)|uint16(minus)<<8)
				p.swaps++
			} else {
				p.rows = append(p.rows, uint32(i))
				p.raw = append(p.raw, row...)
			}
		}
		if q == 0 {
			continue
		}
		if !o.Compact {
			base.words[i] = mask
			continue
		}
		acc |= uint64(mask) << shift
		shift += q
		if shift >= 32 {
			binary.LittleEndian.PutUint32(base.bits[at:], uint32(acc))
			acc >>= 32
			at += 4
			shift -= 32
		}
	}
	for ; at < len(base.bits); at++ {
		base.bits[at] = byte(acc)
		acc >>= 8
	}
	return p, true
}
