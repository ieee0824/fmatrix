//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe && nineprobe && gapprobe && shadeprobe)

package indexpanel

import "encoding/binary"

// ShadeMode selects the left-only line assignment. It assumes a
// 32-byte aligned work buffer when predicting conflicts. Products
// remain exact at any alignment accepted by the original reader.
type ShadeMode uint8

const (
	ShadeRank ShadeMode = iota // stable frequency order, no line moves
	ShadeOne                   // maximize top 1 per set, one table at a time
	ShadeTwo
	ShadeThree
	ShadeFour
	ShadeRawTwo    // top 2, starting from original IDs
	ShadeCycle     // rotate original full lines, no histogram
	ShadeRankCycle // rotate frequency-ranked full lines
	ShadeTwice     // top 2, two sweeps
)

type shadeTable struct {
	labels         [256]byte
	block          shadeBlock
	q, off, width  int
	masks, recipes int
}

// Relabel the active tables of a RelayProfit plan in place, after
// appended terms and all correction rows have already been assigned.
// Skip the donor and never relabel the appended terms themselves.
// Return the certified reduction in unmarked references for top-h.
func shadeOrder(p *RelayPlan, mode ShadeMode, middle bool) uint32 {
	d := p.data
	g, n := p.Groups(), 1+int(d[0]&15)
	pitch := int(binary.LittleEndian.Uint16(d[2:]))
	at := relayHeader + n*relayMeta
	var plans [16]shadeTable
	tables := plans[:g]
	for i := range n {
		h := relayHeader + i*relayMeta
		width, q := (int(d[h])+7)/8, int(d[h+1])+1
		if i < g {
			t := &tables[i]
			t.width, t.q, t.off, t.masks = width, q, int(d[h+2]), at+8*width
		}
		at += (8 + q) * width
	}
	at = (at + 1) &^ 1
	for j := range tables {
		tables[j].recipes = at
		at += 2 * int(d[relayHeader+j*relayMeta+3])
	}
	at = (at + 3) &^ 3
	rows := d[at : at+p.m*g]
	var counts [16][256]uint32
	if mode != ShadeCycle {
		for pos := 0; pos < len(rows); pos += g {
			for j, x := range rows[pos : pos+g] {
				counts[j][x]++
			}
		}
	}

	var weights shadeWeights
	for j := range tables {
		t := &tables[j]
		// Front and back differ by a common whole-line translation.
		origin := j * pitch
		if middle && j >= 5 {
			origin += 32 * (1 + int(d[0]>>4))
		}
		t.block = shadeRange(origin, t.off, t.q)
		if mode == ShadeRawTwo || mode == ShadeCycle {
			for i := range t.labels {
				t.labels[i] = byte(i)
			}
		} else {
			gapRank(&t.labels, &counts[j], t.q, t.off)
		}
		if mode == ShadeCycle || mode == ShadeRankCycle {
			b := t.block
			var slots [64]byte
			shift := b.size * j / g
			for i := range b.size {
				v := i + shift
				if v >= b.size {
					v -= b.size
				}
				slots[i] = byte(v)
			}
			b.compose(&t.labels, &slots)
		} else if mode != ShadeRank {
			// Sum partial lines from adjacent tables into one
			// physical line, including references to added entries.
			for i, v := range t.labels {
				weights[(origin+int(v))/4] += counts[j][i]
			}
		}
	}
	var saved uint32
	if mode != ShadeRank && mode != ShadeCycle && mode != ShadeRankCycle {
		h, sweeps := int(mode), 1
		if mode == ShadeRawTwo || mode == ShadeTwice {
			h = 2
		}
		if mode == ShadeTwice {
			sweeps = 2
		}
		for range sweeps {
			for j := range tables {
				t := &tables[j]
				var slots [64]byte
				if gain := weights.assign(&slots, t.block, h); gain != 0 {
					saved += gain
					t.block.compose(&t.labels, &slots)
				}
			}
		}
	}

	var temp [16 * 256]byte
	for j := range tables {
		t := &tables[j]
		masks := d[t.masks : t.masks+t.q*t.width]
		for old := range t.q {
			next := int(t.labels[t.off+old]) - t.off
			copy(temp[next*t.width:(next+1)*t.width], masks[old*t.width:(old+1)*t.width])
		}
		copy(masks, temp[:len(masks)])
		for k := range int(d[relayHeader+j*relayMeta+3]) {
			i := t.recipes + 2*k
			d[i] = t.labels[t.off+int(d[i])] - byte(t.off)
		}
	}
	for pos := 0; pos < len(rows); pos += g {
		for j, id := range rows[pos : pos+g] {
			rows[pos+j] = tables[j].labels[id]
		}
	}
	return saved
}

// PackShadeRelay preserves the compact one-byte-per-group stream and
// supports all group counts returned by PackRelay, including one.
func PackShadeRelay(a []int8, m, k, start int, mode ShadeMode) (*RelayPlan, error) {
	if mode > ShadeTwice {
		return nil, ErrShape
	}
	p, err := PackRelay(a, m, k, start, RelayProfit)
	if err != nil {
		return nil, err
	}
	shadeOrder(p, mode, false)
	return p, nil
}

// PackShade prepares the same two-base plan as GapAuto. The existing
// product, retained metadata and work-space length are unchanged.
func PackShade(a []int8, m, k, start int, mode ShadeMode) (*GapPlan, error) {
	if mode > ShadeTwice {
		return nil, ErrShape
	}
	p, err := PackRelay(a, m, k, start, RelayProfit)
	if err != nil || p.Groups() != 9 {
		return nil, ErrShape
	}
	shadeOrder(p, mode, binary.LittleEndian.Uint16(p.data[2:]) == 256)
	b, err := nineConvert(p, NinePipe)
	if err != nil {
		return nil, err
	}
	return gapConvert(b, GapAuto)
}
