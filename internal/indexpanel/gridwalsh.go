//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe)

package indexpanel

// GridWalshPlan knows the labels of two specific grid constructions.
// Its per-matrix payload is a shape bit (charged a byte) and two
// interleaved byte indices per row. Fixed legends are part of the code.
type GridWalshPlan struct {
	parity bool
	ids    []byte
}

func PackGridWalsh(a []int8, m int) (*GridWalshPlan, error) {
	g, _, ids, err := readGrid(a, m)
	if err != nil {
		return nil, err
	}
	return &GridWalshPlan{g.parity, ids}, nil
}

func (p *GridWalshPlan) Bytes() int    { return 1 + len(p.ids) }
func (p *GridWalshPlan) WorkLen4() int { return 2 * 512 }

// On each lane H[t] is the sum with signs (-1)^(t dot label).
// (H[0]-H[t])/2 is exactly the sum selected by the parity bits.
// All intermediates are bounded by 128*128 in magnitude before the
// subtraction. The largest actual label sum uses 118 right rows.
func gridTransform(w []uint32, n int) {
	if gridTransformNative(w, n) {
		return
	}
	for stride := 1; stride < n; stride *= 2 {
		for start := 0; start < n; start += 2 * stride {
			for i := start; i < start+stride; i++ {
				x, y := roundEntry(w, i), roundEntry(w, i+stride)
				var delta uint64
				for d := range 4 {
					delta |= uint64(uint16(x>>(16*d))-uint16(y>>(16*d))) << (16 * d)
				}
				putRoundEntry(w, i, roundAdd(x, y, false))
				putRoundEntry(w, i+stride, delta)
			}
		}
	}
	s := roundEntry(w, 0)
	for t := range n {
		h := roundEntry(w, t)
		var v uint64
		for d := range 4 {
			x, y := int32(int16(s>>(16*d))), int32(int16(h>>(16*d)))
			v |= uint64(uint16((x-y)/2)) << (16 * d)
		}
		putRoundEntry(w, t, v)
	}
}

func gridIncrease(w []uint32, t int, x uint64) {
	putRoundEntry(w, t, roundAdd(roundEntry(w, t), x, false))
}

func (p *GridWalshPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.ids) == 0 || len(dst) != 2*len(p.ids) || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	w = w[:p.WorkLen4()]
	clear(w)
	if p.parity {
		var high uint64
		for i, t := range gridShort {
			putRoundEntry(w, int(t), codeInput(b, i, false))
		}
		for i, t := range gridParity {
			x := codeInput(b, i+69, false)
			high = roundAdd(high, x, false)
			putRoundEntry(w, 256+int(t), roundAdd(x, codeInput(b, i+10, false), false))
		}
		gridTransform(w, 128)
		for i := range 128 {
			putRoundEntry(w, i+128, roundAdd(high, roundEntry(w, i), false))
		}
		gridTransform(w[512:], 256)
	} else {
		for side := range 2 {
			table := w[512*side : 512*(side+1)]
			for i, t := range gridGeneral {
				putRoundEntry(table, int(t), codeInput(b, i+54*side, false))
			}
			gridTransform(table, 256)
			for j, e := range gridPairs {
				x := codeInput(b, 30+54*side+j, false)
				gridIncrease(table, e[0], x)
				gridIncrease(table, e[1], x)
			}
			for j, e := range gridMixed {
				gridIncrease(table, e[side], codeInput(b, 108+j, false))
			}
		}
	}
	if gridScanNative(dst, p.ids, w) {
		return nil
	}
	for i := range len(p.ids) / 2 {
		x, y := int(p.ids[2*i]), int(p.ids[2*i+1])
		projectStore(dst[4*i:], roundAdd(roundEntry(w, x), roundEntry(w, 256+y), false))
	}
	return nil
}
