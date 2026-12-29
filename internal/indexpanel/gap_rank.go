//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe)

package indexpanel

// Build an old-to-new map for original terms. Exclude the trailing
// added IDs. Ties follow the original order. The only count that
// exceeds 16 bits (65536) implies all other counts are zero.
func gapRank(dst *[256]byte, counts *[256]uint32, q, offset int) {
	var a, b [256]byte
	var low, high [256]int
	for i := range 256 {
		dst[i] = byte(i)
	}
	for i := range q {
		n := min(counts[i+offset], 65535)
		low[byte(n)]++
		high[byte(n>>8)]++
	}
	lo, hi := 0, 0
	for i := 255; i >= 0; i-- {
		low[i], lo = lo, lo+low[i]
		high[i], hi = hi, hi+high[i]
	}
	for i := range q {
		j := byte(min(counts[offset+i], 65535))
		a[low[j]] = byte(i)
		low[j]++
	}
	for _, i := range a[:q] {
		j := byte(min(counts[offset+int(i)], 65535) >> 8)
		b[high[j]] = i
		high[j]++
	}
	for next, old := range b[:q] {
		dst[offset+int(old)] = byte(offset + next)
	}
}

// Remap original masks, recipe sources and row bytes together, after
// the assignment. Histogram only the observed post-assignment stream.
func gapOrder(p *RelayPlan) {
	d := p.data
	n := 1 + int(d[0]&15)
	masks, recipes := [9]int{}, [9]int{}
	at := relayHeader + n*relayMeta
	for i := range n {
		h := relayHeader + relayMeta*i
		width := (int(d[h]) + 7) / 8
		if i < 9 {
			masks[i] = at + 8*width
		}
		at += width * (9 + int(d[h+1]))
	}
	at = (at + 1) &^ 1
	for i := range 9 {
		h := relayHeader + relayMeta*i
		recipes[i] = at
		at += 2 * int(d[h+3])
	}
	at = (at + 3) &^ 3
	rows := d[at : at+9*p.m]
	var counts [9][256]uint32
	var remap [9][256]byte
	for j := 0; j < len(rows); j += 9 {
		for i, v := range rows[j : j+9] {
			counts[i][v]++
		}
	}
	var buffer [16 * 256]byte
	for i := range 9 {
		h := relayHeader + relayMeta*i
		width, q, off := (int(d[h])+7)/8, int(d[h+1])+1, int(d[h+2])
		gapRank(&remap[i], &counts[i], q, off)
		begin := masks[i]
		data := d[begin : begin+q*width]
		for old := range q {
			dest := (int(remap[i][off+old]) - off) * width
			copy(buffer[dest:dest+width], data[old*width:])
		}
		copy(data, buffer[:len(data)])
		for k := range int(d[h+3]) {
			pos := recipes[i] + k*2
			d[pos] = remap[i][off+int(d[pos])] - byte(off)
		}
	}
	for j := 0; j < len(rows); j += 9 {
		for i, v := range rows[j : j+9] {
			rows[j+i] = remap[i][v]
		}
	}
}

// PackGap keeps the same choices as the two-base reader. The optional
// frequency sort only permutes original entries within each table.
func PackGap(a []int8, m, k, start int, place GapPlace, rank bool) (*GapPlan, error) {
	if place > GapAuto {
		return nil, ErrShape
	}
	p, err := PackRelay(a, m, k, start, RelayProfit)
	if err != nil || p.Groups() != 9 {
		return nil, ErrShape
	}
	if rank {
		gapOrder(p)
	}
	b, err := nineConvert(p, NinePipe)
	if err != nil {
		return nil, err
	}
	return gapConvert(b, place)
}
