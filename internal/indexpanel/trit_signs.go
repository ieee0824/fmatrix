//go:build !armprobe || (signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "math/bits"

// TritSigns is restricted to full support. A zero is an error, even when
// the caller has already checked that the matrix is ternary.
type TritSigns struct {
	data []byte
	mode int
	m    int
}

func (p *TritSigns) Bytes() int        { return len(p.data) }
func (p *TritSigns) BackingBytes() int { return cap(p.data) }
func (p *TritSigns) WorkLen4() int     { return 512 << (p.mode & 1) }

type signsPass struct {
	at, groups, width, col int
}

// at counts groups in the row. Groups are physically ordered by column,
// even where the displacement reader visits them in a different order.
func signsLayout(mode, start int) signsPass {
	if mode < 2 {
		return signsPass{start, 16 << mode, 4, 4 * start}
	}
	if start < 12 {
		return signsPass{start, min(12-start, 4<<(mode&1)), 6, 6 * start}
	}
	return signsPass{start, 2 << (mode & 1), 7, 72 + 7*(start-12)}
}

func (p *TritSigns) limit() int {
	if p.mode < 2 {
		return 32
	}
	return 20
}

// PackTritSigns plans an m-by-128 left with coefficients -1 or +1.
// Modes 0 and 1 use sign bits (16 bytes/row); 2 and 3 use cyclic byte
// displacements (20 bytes/row). The even/odd modes need 2/4 KiB of work.
func PackTritSigns(a []int8, m, k, mode int) (*TritSigns, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != m*128 || mode < 0 || mode > 3 {
		return nil, ErrShape
	}
	p := &TritSigns{mode: mode, m: m}
	if mode < 2 {
		p.data = make([]byte, m*16)
		for i := range p.data {
			var s byte
			for j, x := range a[8*i : 8*i+8] {
				if x != 1 && x != -1 {
					return nil, ErrShape
				}
				s |= byte((x+1)>>1) << uint(j)
			}
			p.data[i] = s
		}
		return p, nil
	}
	p.data = make([]byte, 20*m)
	if !p.writeDisplacements(a, false) {
		return nil, ErrShape
	}
	return p, nil
}

func (p *TritSigns) writeDisplacements(a []int8, planes bool) bool {
	m, mode := p.m, p.mode
	for start := 0; start < 20; {
		pass := signsLayout(mode, start)
		baseAt, stride := start, 20
		if planes {
			baseAt, stride = start*m, pass.groups
		}
		cur := [2]int{1 << pass.width, 3 << pass.width}
		for i := range m {
			for j := range pass.groups {
				group, ptr := j, 0
				if pass.width == 6 {
					group = 2 * j
					if group >= pass.groups {
						group = 2*pass.groups - 1 - group
					}
				} else {
					ptr = j / 2
				}
				base := 128*i + pass.col + group*pass.width
				s := 0
				for t, x := range a[base : base+pass.width] {
					if x != 1 && x != -1 {
						return false
					}
					s |= int((x+1)>>1) << uint(t)
				}
				// Inverse binary reflected Gray rank.
				s ^= s >> 1
				s ^= s >> 2
				s ^= s >> 4
				pos := (group << pass.width) + s
				d := pos - cur[ptr]
				if d < 0 {
					d = -d
				}
				p.data[baseAt+i*stride+j] = byte(d)
				cur[ptr] = pos
			}
		}
		start += pass.groups
	}
	return true
}

// Mul4 multiplies by an int8[128][4] right and writes int32[m][4] in
// original row order. The second half of dst holds transient 16-bit sums.
func (p *TritSigns) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeSigns(dst, b, w) {
		p.signsGo(dst, b, w)
	}
	return nil
}

func signsTable(w []uint32, b []int8, pass signsPass) {
	for g := range pass.groups {
		var twice [7]uint64
		var v uint64
		for t := range pass.width {
			x := codeInput(b, pass.col+g*pass.width+t, false)
			v = roundAdd(v, tritMinus(x), false)
			twice[t] = roundAdd(x, x, false)
		}
		base := g << pass.width
		putRoundEntry(w, base, v)
		for q := 1; q < 1<<pass.width; q++ {
			j := bits.TrailingZeros(uint(q))
			x := twice[j]
			if q&(2<<j) != 0 {
				x = tritMinus(x)
			}
			v = roundAdd(v, x, false)
			id := q
			if pass.width == 4 {
				id ^= q >> 1
			}
			putRoundEntry(w, base+id, v)
		}
	}
}

func (p *TritSigns) signsGo(dst []int32, b []int8, w []uint32) {
	p.signsGoLayout(dst, b, w, false)
}
func (p *TritSigns) signsGoLayout(dst []int32, b []int8, w []uint32, planes bool) {
	tmp := dst[2*p.m:]
	for start := 0; start < p.limit(); {
		pass := signsLayout(p.mode, start)
		signsTable(w, b, pass)
		cur := [2]int{1 << pass.width, 3 << pass.width}
		for i := range p.m {
			var sum uint64
			if start != 0 {
				sum = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			for j := range pass.groups {
				var slot int
				if pass.width == 4 {
					x := p.data[16*i+(start+j)/2]
					slot = 16*j + int((x>>uint(4*(j&1)))&15)
				} else {
					at := 20*i + start + j
					if planes {
						at = start*p.m + i*pass.groups + j
					}
					d := int(p.data[at])
					c := 0
					if pass.width == 7 {
						c = j / 2
						if j&1 == 0 {
							d = -d
						}
					} else if j == 0 || j > pass.groups/2 {
						d = -d
					}
					cur[c] += d
					slot = cur[c]
				}
				sum = roundAdd(sum, roundEntry(w, slot), false)
			}
			if start+pass.groups == p.limit() {
				projectStore(dst[4*i:], sum)
			} else {
				tmp[2*i], tmp[2*i+1] = int32(sum), int32(sum>>32)
			}
		}
		start += pass.groups
	}
}
