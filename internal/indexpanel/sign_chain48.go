//go:build !armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// SignChain48 shares seven endpoints per 48-bit sweep. It accepts
// exactly the same packed stream as SignShift48. Corrections and
// temporary output operate in four independent copies of Z/(2^16).
type SignChain48 SignShift48

func PackSignChain48(a []int8, m, k int) (*SignChain48, error) {
	p, e := PackSignShift48(a, m, k)
	return (*SignChain48)(p), e
}

func (p *SignChain48) Bytes() int    { return len(p.data) }
func (p *SignChain48) WorkLen4() int { return 2 * 505 }

func (p *SignChain48) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeChain48(dst, b, w) {
		return nil
	}
	return (*SignShift48)(p).mulShift48Go(dst, b, w, true)
}

// Rank zero is -sum(B). Replace it with the previous endpoint
// (zero for the first table), carrying the inverse shift. The Go
// reference recomputes the common entry. ARM writes it only once.
func chain48Tables(w []uint32, b []int8, pass int, fix uint64) (uint64, [8]int) {
	var starts [8]int
	var edge uint64
	for j := range starts {
		start := 63 * j
		starts[j] = start
		signsTable(w[2*start:], b, signsPass{col: 48*pass + 6*j, groups: 1, width: 6})
		shift := roundAdd(edge, tritMinus(roundEntry(w, start)), false)
		fix = roundAdd(fix, tritMinus(shift), false)
		for i := start; i <= start+63; i++ {
			putRoundEntry(w, i, roundAdd(roundEntry(w, i), shift, false))
		}
		edge = roundEntry(w, start+63)
	}
	return fix, starts
}
