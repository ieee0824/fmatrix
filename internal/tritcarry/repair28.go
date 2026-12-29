package tritcarry

// Repair28 reuses a Lookup28 payload. A sparse event names one
// packed byte whose modular projections alone would give a wrong
// result. No right-dependent data is stored in the plan.
type Repair28 struct {
	lookup   WidePlan
	events   []uint32
	fallback bool
}

// Each correction affects at most the first four rows of a five-row
// stream. Reverse all signs for the opposing symbol, except that -64
// overflows and +64 does not.
var repairDelta = [8][4]int32{
	{0, -3, -1, 0}, {0, 3, 1, 0},
	{3, 1, 0, 0}, {-3, -1, 0, 0},
	{1, -3, 2, -1}, {-1, 3, -2, 1},
	{3, -2, -1, 0}, {-3, 2, 1, 0},
}

// Index by the original byte, independently of the right operand.
// The stored value is one plus the index into repairDelta.
var repairClass = func() (c [256]uint8) {
	for i, set := range [][]int8{
		{33, 52, 61, 80, 89, 90, 108, 109, 118},
		{39, 67, 92, 95, 120, 123},
		{71, 99},
		{117},
	} {
		for _, p := range set {
			c[byte(-p)] = uint8(1 + 2*i)
			c[byte(p)] = uint8(2 + 2*i)
		}
	}
	c[256-64] = 3
	return c
}()

// CheckRepair28 limits the additional persistent payload in bytes.
// The cap does not include the fixed Go descriptors. Dense exceptions,
// duplicated tails and left matrices taller than the event row field
// keep the original lookup route without allocating a side list.
func (p *WidePlan) CheckRepair28(maxExtra int) (Repair28, error) {
	if p == nil || p.core == nil || p.code != Lookup28 || maxExtra < 0 {
		return Repair28{}, ErrShape
	}
	v := Repair28{lookup: *p, fallback: true}
	q := p.core
	if p.overlap || q.m > 8192 || q.m < 10 {
		return v, nil
	}
	count := 0
	for _, x := range q.data {
		if repairClass[byte(x)] != 0 {
			count++
			if count > maxExtra/4 {
				return v, nil
			}
		}
	}
	v.fallback = false
	if count == 0 {
		return v, nil
	}
	v.events = make([]uint32, count)
	cursor := 0
	for i := 0; i < q.m/10; i++ {
		for offset, x := range q.data[2*q.k*i : 2*q.k*(i+1)] {
			if code := repairClass[byte(x)]; code != 0 {
				row := 10*i + (offset/8)%2
				col := 8*(offset/16) + offset%8
				v.events[cursor] = uint32(col)<<16 | uint32(row)<<3 | uint32(code-1)
				cursor++
			}
		}
	}
	return v, nil
}

func (v *Repair28) Bytes() int                       { return v.lookup.Bytes() + 4*len(v.events) }
func (v *Repair28) BackingBytes() int                { return v.lookup.BackingBytes() + 4*cap(v.events) }
func (v *Repair28) Events() (count int, lookup bool) { return len(v.events), v.fallback }

// A modular 32-bit recovery followed by an arithmetic right shift
// retains 24 bits. Even very few exceptional symbols can wrap the
// provisional result at large K. Re-center after adding the correction.
func add24(x, y int32) int32 { return (x + y) << 8 >> 8 }

// Mul overwrites all outputs using one uninterrupted stream of five
// projections and corrects its exceptional columns in a second scan.
func (v *Repair28) Mul(dst []int32, b []int8, n int) error {
	if v == nil || v.lookup.core == nil {
		return ErrShape
	}
	if v.fallback {
		return v.lookup.MulStream(dst, b, n, 40)
	}
	q := v.lookup.core
	if (n != 1 && n != 2) || len(dst) != q.m*n || len(b) != q.k*n {
		return ErrShape
	}
	m := 10 * (q.m / 10)
	linear28Run(dst[:m*n], q.data, b, m, q.k, n, true)
	if m != q.m {
		if err := q.streamRemainder(dst[m*n:], b, n); err != nil {
			return err
		}
	}
	if n == 1 {
		for _, e := range v.events {
			row := int(e&65535) >> 3
			c := dst[row:][:7]
			w := int32(b[e>>16])
			d := repairDelta[e&7]
			c[0] = add24(c[0], w*d[0])
			c[2] = add24(c[2], w*d[1])
			c[4] = add24(c[4], w*d[2])
			c[6] = add24(c[6], w*d[3])
		}
	} else {
		for _, e := range v.events {
			row := int(e&65535) >> 3
			c := dst[2*row:][:14]
			d := repairDelta[e&7]
			j := 2 * int(e>>16)
			w, z := int32(b[j]), int32(b[j+1])
			c[0] = add24(c[0], w*d[0])
			c[1] = add24(c[1], z*d[0])
			c[4] = add24(c[4], w*d[1])
			c[5] = add24(c[5], z*d[1])
			c[8] = add24(c[8], w*d[2])
			c[9] = add24(c[9], z*d[2])
			c[12] = add24(c[12], w*d[3])
			c[13] = add24(c[13], z*d[3])
		}
	}
	return nil
}
