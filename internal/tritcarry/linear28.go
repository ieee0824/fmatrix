package tritcarry

// Linear28 reuses a Lookup28 plan. A pair of five-row streams can
// bypass lookup only if every byte is eligible. The optional bitmap
// is allocated only for mixed plans.
type Linear28 struct {
	core *Plan
	mask []byte
	fast int
}

// The 37 exceptions in the validated 243-symbol alphabet.
// Code 64 needs -128, which fits. The code -64 would need +128.
var low28Exception = func() (v [256]bool) {
	for _, x := range []int8{33, 39, 52, 61, 67, 71, 80, 89, 90, 92, 95, 99, 108, 109, 117, 118, 120, 123} {
		v[byte(x)], v[byte(-x)] = true, true
	}
	v[256-64] = true
	return v
}()

func linear28OK(z []int8) bool {
	for _, x := range z {
		if low28Exception[byte(x)] {
			return false
		}
	}
	return true
}

// CheckLinear28 reads just the compressed left. Its contents and the
// Lookup28 plan stay unchanged. The returned plan is safe to reuse.
func (p *WidePlan) CheckLinear28() (Linear28, error) {
	return p.checkLinear28(scalar28Check)
}

// ScanLinear28 uses a small bitset to test packed bytes in batches on
// ARM64. It returns the identical plan and preserves the packed source.
func (p *WidePlan) ScanLinear28() (Linear28, error) {
	return p.checkLinear28(vector28Check)
}

type checker28 uint8

const (
	scalar28Check checker28 = iota
	vector28Check
	nibble28Check
)

func (p *WidePlan) checkLinear28(kind checker28) (Linear28, error) {
	if p == nil || p.core == nil || p.code != Lookup28 || p.core.k < 128 {
		return Linear28{}, ErrShape
	}
	q := p.core
	v := Linear28{core: q}
	step := 2 * q.k
	groups := len(q.data) / step
	var initial bool
	for i := 0; i < groups; i++ {
		z := q.data[i*step : (i+1)*step]
		var ok bool
		switch kind {
		case vector28Check:
			ok = scan28OK(z)
		case nibble28Check:
			ok = nibble28OK(z)
		default:
			ok = linear28OK(z)
		}
		if i == 0 {
			initial = ok
		}
		if ok != initial && v.mask == nil {
			v.mask = make([]byte, (groups+7)/8)
			if initial {
				for j := 0; j < i/8; j++ {
					v.mask[j] = 0xff
				}
				v.mask[i/8] = byte((1 << uint(i%8)) - 1)
			}
		}
		if ok {
			v.fast++
			if v.mask != nil {
				v.mask[i/8] |= 1 << uint(i%8)
			}
		}
	}
	return v, nil
}

func (v *Linear28) Bytes() int        { return v.core.Bytes() + len(v.mask) }
func (v *Linear28) BackingBytes() int { return v.core.BackingBytes() + cap(v.mask) }

// Blocks counts ten-row groups including a possible overlapping one.
func (v *Linear28) Blocks() (fast, total int) { return v.fast, len(v.core.data) / (2 * v.core.k) }

func (v *Linear28) eligible(i int) bool {
	if v.mask == nil {
		return v.fast != 0
	}
	return v.mask[i/8]&(1<<uint(i%8)) != 0
}

// Mul overwrites a disjoint m*n output. The right is k*n row-major.
// Neighboring groups using the same code path share one call. There
// is no data-dependent check within the inner product.
func (v *Linear28) Mul(dst []int32, b []int8, n int) error {
	return v.apply(dst, b, n, true)
}

// MulLookup keeps exactly the same run boundaries but uses lookup in
// every run. It separates the choice of projections from the cost of
// shorter runs when neighboring panels have different eligibility.
func (v *Linear28) MulLookup(dst []int32, b []int8, n int) error {
	return v.apply(dst, b, n, false)
}

func (v *Linear28) apply(dst []int32, b []int8, n int, linear bool) error {
	if v == nil || v.core == nil || (n != 1 && n != 2) {
		return ErrShape
	}
	q := v.core
	if len(dst) != q.m*n || len(b) != q.k*n {
		return ErrShape
	}
	groups := q.m / 10
	for i := 0; i < groups; {
		ok := v.eligible(i)
		j := groups
		if v.mask != nil {
			j = i + 1
			for j < groups && v.eligible(j) == ok {
				j++
			}
		}
		linear28Run(dst[10*i*n:10*j*n], q.data[2*i*q.k:2*j*q.k], b, (j-i)*10, q.k, n, linear && ok)
		i = j
	}
	if 10*groups == q.m {
		return nil
	}
	if len(q.last) > 0 {
		return q.streamRemainder(dst[groups*10*n:], b, n)
	}
	// PackColumns repeated the final one or two rows of the bulk.
	linear28Run(dst[(q.m-10)*n:], q.data[2*groups*q.k:], b, 10, q.k, n, linear && v.eligible(groups))
	return nil
}

func linear28Run(dst []int32, z, b []int8, m, k, n int, ok bool) {
	if !ok {
		Lookup28.streamBlocks(dst, z, b, m, k, n, 40)
		return
	}
	if !linear28Stream(dst, z, b, m, k, n) {
		streamProjectGo(dst, z, b, m, k, n, projectLinear28, recoverLinear28)
	}
}

func projectLinear28(p int8) [5]int8 {
	return [5]int8{p, 3 * p, 9 * p, 27 * p, 82 * p}
}

func recoverLinear28(p, q, r, s, u int32) [5]int32 {
	// Modular arithmetic gives 256 times the exact output. Its final
	// magnitude fits in signed int32 by MaxInner, before shifting.
	return [5]int32{(p + r + 3*u) >> 8, (u - p - 3*s) >> 8, (3*r - s) >> 8, (3*q - r) >> 8, (3*p - q) >> 8}
}
