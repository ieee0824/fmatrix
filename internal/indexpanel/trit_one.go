//go:build !armprobe || (onecolprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// WorkLen1 and Mul1 read exactly the lists also consumed by Mul4.
// Only TritRaw has the single-column entry point.
func (p *Trit) WorkLen1() int { return 0 }

func (p *Trit) Mul1(dst []int32, b []int8, _ []uint32) error {
	if p == nil || p.mode != TritRaw || p.m < 1 || len(dst) != p.m || len(b) != 128 || len(p.data) < 2*p.m {
		return ErrShape
	}
	if !p.rawOneNative(dst, b) {
		p.rawOneGo(dst, b)
	}
	return nil
}

func (p *Trit) rawOneGo(dst []int32, b []int8) {
	at := 0
	for i := range dst {
		neg, pos := 128-int(p.data[at]), 128-int(p.data[at+1])
		at += 2
		var total int32
		for _, j := range p.data[at : at+neg] {
			total -= int32(b[j])
		}
		at += neg
		for _, j := range p.data[at : at+pos] {
			total += int32(b[j])
		}
		at += pos
		dst[i] = total
	}
}
