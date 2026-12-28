//go:build !armprobe || (maskprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// TritSkip stores a dense signed four-column mask or a list of nonempty
// signed subsets. The leading 0xff is impossible in a dense mask because
// the positive and negative nibbles must be disjoint.
type TritSkip struct {
	data []byte
	m    int
	half bool
}

func (p *TritSkip) Bytes() int        { return len(p.data) }
func (p *TritSkip) BackingBytes() int { return cap(p.data) }
func (p *TritSkip) WorkLen4() int {
	if p.half {
		return 512
	}
	return 1024
}

// PackTritSkip uses four lists per sparse row and one 4 KiB right table.
func PackTritSkip(a []int8, m, k int) (*TritSkip, error) {
	return packTritSkip(a, m, k, false)
}

// PackTritSkip2 stores all low halves first, then all high halves. The
// second half starts exactly where the first sweep ends, with no index.
func PackTritSkip2(a []int8, m, k int) (*TritSkip, error) {
	return packTritSkip(a, m, k, true)
}

// size returns the retained bytes and whether to use the sparse layout.
// The four-bit jumps encode 15-count. A full list of 16 uses dense masks.
func tritSkipSize(groups int, counts [4]int) (int, bool) {
	h := 1 + groups/16
	for _, n := range counts {
		if n > 15 {
			return groups, false
		}
		h += n
	}
	if h > groups {
		return groups, false
	}
	return (h + 3) &^ 3, true
}

// Count once for exact allocation, then encode. The only data-dependent
// allocation is the retained stream. Validation precedes allocation.
func packTritSkip(a []int8, m, k int, half bool) (*TritSkip, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m {
		return nil, ErrShape
	}
	groups, passes := 32, 1
	if half {
		groups, passes = 16, 2
	}
	total := 0
	for pass := range passes {
		for i := range m {
			at := 128*i + 64*pass
			var counts [4]int
			for j := range groups {
				var pos, neg byte
				for _, v := range a[at+4*j : at+4*j+4] {
					if uint8(v+1) > 2 {
						return nil, ErrShape
					}
					pos |= uint8(v+1) >> 1
					neg |= uint8(v) >> 7
				}
				bank := j >> 4
				counts[2*bank] += int(pos)
				counts[2*bank+1] += int(neg)
			}
			n, _ := tritSkipSize(groups, counts)
			total += n
		}
	}
	data := make([]byte, total)
	pos := 0
	for pass := range passes {
		for i := range m {
			at := 128*i + 64*pass
			pos += tritSkipWrite(data[pos:], a[at:at+4*groups], groups)
		}
	}
	return &TritSkip{data: data, m: m, half: half}, nil
}

// Encode one validated 64- or 128-column slice into zeroed storage.
func tritSkipWrite(data []byte, a []int8, groups int) int {
	var counts [4]int
	var masks [32]byte
	for j := range groups {
		var mask byte
		for z, x := range a[4*j : 4*j+4] {
			mask |= (uint8(x) & 1) << (z + 4*int(uint8(x)>>7))
		}
		masks[j] = mask
		if mask&15 != 0 {
			counts[2*(j>>4)]++
		}
		if mask>>4 != 0 {
			counts[2*(j>>4)+1]++
		}
	}
	n, sparse := tritSkipSize(groups, counts)
	row := data[:n]
	if !sparse {
		copy(row, masks[:groups])
		return n
	}
	row[0] = 0xff
	off := 1 + groups/16
	for bank := range groups / 16 {
		p, neg := off, off+counts[2*bank]
		row[1+bank] = byte(15-counts[2*bank]) | byte(15-counts[2*bank+1])<<4
		for j, x := range masks[16*bank : 16*bank+16] {
			if x&15 != 0 {
				row[p] = byte(j<<4) | (x & 15)
				p++
			}
			if x>>4 != 0 {
				row[neg] = byte(j<<4) | (x >> 4)
				neg++
			}
		}
		off = neg
	}
	return n
}

// Mul4 rebuilds only the right table. Half mode holds the first 64-column
// result as two packed words per row in the high half of dst.
func (p *TritSkip) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || p.m > 4096 || len(p.data) == 0 ||
		len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeSkip(dst, b, w) {
		p.skipGo(dst, b, w)
	}
	return nil
}

func (p *TritSkip) skipGo(dst []int32, b []int8, w []uint32) {
	groups, passes := 32, 1
	if p.half {
		groups, passes = 16, 2
	}
	at := 0
	saved := dst[2*p.m:]
	for pass := range passes {
		tritSubsetsGo(w, b[256*pass:256*pass+16*groups])
		for i := range p.m {
			var pos, neg uint64
			row := p.data[at:]
			if row[0] != 0xff {
				for j, x := range row[:groups] {
					pos = roundAdd(pos, roundEntry(w, 16*j+int(x&15)), false)
					neg = roundAdd(neg, roundEntry(w, 16*j+int(x>>4)), false)
				}
				at += groups
			} else {
				off := 1 + groups/16
				for bank := range groups / 16 {
					tag := row[1+bank]
					for range 15 - int(tag&15) {
						pos = roundAdd(pos, roundEntry(w, 256*bank+int(row[off])), false)
						off++
					}
					for range 15 - int(tag>>4) {
						neg = roundAdd(neg, roundEntry(w, 256*bank+int(row[off])), false)
						off++
					}
				}
				at += (off + 3) &^ 3
			}
			v := roundAdd(pos, tritMinus(neg), false)
			if p.half && pass == 0 {
				saved[2*i] = int32(v)
				saved[2*i+1] = int32(v >> 32)
				continue
			}
			if pass != 0 {
				prev := uint64(uint32(saved[2*i])) | uint64(uint32(saved[2*i+1]))<<32
				v = roundAdd(v, prev, false)
			}
			projectStore(dst[4*i:], v)
		}
	}
}
