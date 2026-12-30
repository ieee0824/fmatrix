//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe)

package indexpanel

import "unsafe"

// Reuse the validated byte packer. A full 128-bit row can be written
// straight into four little-endian words, with no intermediate matrix.
func panelRows(a []int8, m, k int) ([]peelMask, peelMask, error) {
	var active peelMask
	one := uint32(1)
	if k != 128 || *(*byte)(unsafe.Pointer(&one)) != 1 {
		return peelRows(a, m, k)
	}
	if m <= 0 || m > 65536 || len(a) != 128*m {
		return nil, active, ErrShape
	}
	rows := make([]peelMask, m)
	dst := unsafe.Slice((*byte)(unsafe.Pointer(&rows[0])), m*16)
	src := unsafe.Slice((*byte)(unsafe.Pointer(&a[0])), len(a))
	n, check := octetPrefix(dst, src, false)
	check |= octetGo(dst[n:], src[8*n:], false)
	if check&0xfefefefe != 0 {
		return nil, active, ErrShape
	}
	for _, x := range rows {
		active[0] |= x[0]
		active[1] |= x[1]
		active[2] |= x[2]
		active[3] |= x[3]
	}
	return rows, active, nil
}

// The first eight consecutive bits have at most 256 different values.
// A single first-occurrence map gives exactly the IDs of eight successive
// one-bit refinements. Inactive columns do not affect the partition.
func panelPrefix(rows []peelMask, code []byte, k, j int) int {
	var seen [256]uint16
	n := 0
	word, shift := j>>5, j&31
	other, split := ((j+7)%k)>>5, min(32-shift, k-j)
	for i, x := range rows {
		key := byte(x[word]>>shift | x[other]<<split)
		v := seen[key]
		if v == 0 {
			n++
			v = uint16(n)
			seen[key] = v
		}
		code[i] = byte(v - 1)
	}
	return n
}

func panelTake(rows []peelMask, active peelMask, k, start int) (peelTable, peelMask) {
	code := make([]byte, len(rows))
	d := 0
	for d < k && active.bit((start+d)%k) == 0 {
		d++
	}
	if d == k {
		return peelTable{[]peelMask{{}}, code}, peelMask{}
	}
	q := panelPrefix(rows, code, k, (start+d)%k)
	// Any bits wrapped past the scan end by the first window were
	// inactive before d, so they could not create an extra child.
	for d += 8; d < k && q < 256; d++ {
		j := (start + d) % k
		if active.bit(j) == 0 {
			continue
		}
		n := peelRefine(rows, code, j)
		if n == 0 {
			break
		}
		q = n
	}
	terms := make([]peelMask, q)
	for j := range terms {
		terms[j] = active
	}
	for i, x := range rows {
		t := &terms[code[i]]
		t[0] &= x[0]
		t[1] &= x[1]
		t[2] &= x[2]
		t[3] &= x[3]
	}
	var next peelMask
	for i, x := range rows {
		t := terms[code[i]]
		x[0] ^= t[0]
		x[1] ^= t[1]
		x[2] ^= t[2]
		x[3] ^= t[3]
		rows[i] = x
		next[0] |= x[0]
		next[1] |= x[1]
		next[2] |= x[2]
		next[3] |= x[3]
	}
	return peelTable{terms, code}, next
}

func panelGroups(a []int8, m, k, start int, packed bool, groups *[16]peelTable) (int, error) {
	var rows []peelMask
	var active peelMask
	var err error
	if packed {
		rows, active, err = panelRows(a, m, k)
	} else {
		rows, active, err = peelRows(a, m, k)
	}
	if err != nil {
		return 0, err
	}
	for j := range k / 8 {
		groups[j], active = panelTake(rows, active, k, start)
		if active == (peelMask{}) {
			return j + 1, nil
		}
	}
	return 0, ErrShape
}

// PackPanelPrefix folds the first eight refinement passes together.
// packed also uses multiply-based packing on full-width inputs.
// transform=false retains the small-table plan as a matched control.
func PackPanelPrefix(a []int8, m, k, start int, packed, transform bool) (*MendWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, e := panelGroups(a, m, k, start, packed, &groups)
	if e != nil {
		return nil, e
	}
	if !transform {
		return panelFallback(groups[:n], m, k)
	}
	return panelFit(groups[:n], m, k, start, true)
}
