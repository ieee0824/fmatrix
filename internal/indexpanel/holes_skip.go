//go:build !armprobe || holesprobe

package indexpanel

import "math/bits"

// Skips gathers one negative right vector per active column. Each
// omitted column has its own uncompressed byte index in the left record.
type Skips struct {
	m, k         int
	active, data []byte
}

func PackSkips(cols []byte, m, k int) (*Skips, error) {
	active, index, err := activeMap(cols, m, k, 16, 22)
	n := len(active)
	if err != nil || n < 20 {
		return nil, ErrShape
	}
	p := &Skips{m: m, k: k, active: active, data: make([]byte, (n-16)*m)}
	at := 0
	for i := range m {
		mask := uint32(1)<<n - 1
		for _, x := range cols[16*i : 16*i+16] {
			mask &^= 1 << index[x]
		}
		for ; mask != 0; mask &= mask - 1 {
			p.data[at] = byte(bits.TrailingZeros32(mask))
			at++
		}
	}
	return p, nil
}

func (p *Skips) Bytes() int    { return len(p.data) + len(p.active) }
func (p *Skips) WorkLen4() int { return 2 * len(p.active) }
func (p *Skips) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var total quad
	for j, x := range p.active {
		var v quad
		for t := range 4 {
			v[t] = -int64(b[4*int(x)+t])
			total[t] -= v[t]
		}
		putRoundEntry(w, j, v.lanes())
	}
	count := len(p.active) - 16
	seed := total.lanes()
	if skipNative(dst, p.data, w, p.m, count, seed) {
		return nil
	}
	for i := range p.m {
		sum := seed
		for _, x := range p.data[count*i : count*(i+1)] {
			sum = roundAdd(sum, roundEntry(w, int(x)), false)
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
