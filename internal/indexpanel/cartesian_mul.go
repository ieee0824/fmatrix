//go:build !armprobe || cartesianprobe

package indexpanel

type cartVec [4]int32

func cartLoad(b []int8, id byte) cartVec {
	x := b[int(id)*4:][:4]
	return cartVec{int32(x[0]), int32(x[1]), int32(x[2]), int32(x[3])}
}

func (x cartVec) plus(y cartVec) cartVec {
	return cartVec{x[0] + y[0], x[1] + y[1], x[2] + y[2], x[3] + y[3]}
}
func (x cartVec) minus(y cartVec) cartVec {
	return cartVec{x[0] - y[0], x[1] - y[1], x[2] - y[2], x[3] - y[3]}
}

func cartSpreadGo(dst, src []int32, d cartVec) {
	for len(dst) > 0 {
		_ = src[3]
		_ = dst[3]
		dst[0], dst[1], dst[2], dst[3] = src[0]+d[0], src[1]+d[1], src[2]+d[2], src[3]+d[3]
		dst, src = dst[4:], src[4:]
	}
}

func cartDirect(dst []int32, b []int8, common, groups []byte, pivot int, native bool) {
	var base cartVec
	have := false
	for _, id := range common {
		if !have {
			base = cartLoad(b, id)
			have = true
		} else {
			base = base.plus(cartLoad(b, id))
		}
	}
	var seeds []byte
	step := 1
	pitch := 1
	i := 0
	for g := groups; len(g) > 0; i++ {
		n := int(g[0])
		if i == pivot {
			seeds, pitch = g[1:n+1], step
		} else if !have {
			base = cartLoad(b, g[1])
			have = true
		} else {
			base = base.plus(cartLoad(b, g[1]))
		}
		step *= n
		g = g[n+1:]
	}
	// One output per pivot choice. All faster and slower digits
	// are initially zero. No output permutation or index vector.
	for j, id := range seeds {
		z := base.plus(cartLoad(b, id))
		copy(dst[j*pitch*4:], z[:])
	}
	step, i = 1, 0
	for g := groups; len(g) > 0; i++ {
		n := int(g[0])
		if i != pivot {
			reps := 1
			if i < pivot {
				reps = len(seeds)
			}
			ref := cartLoad(b, g[1])
			for j := 1; j < n; j++ {
				d := cartLoad(b, g[1+j]).minus(ref)
				for z := range reps {
					src := 4 * z * pitch
					out := src + 4*j*step
					to, from := dst[out:out+4*step], dst[src:src+4*step]
					if native && cartNativeSpread(to, from, d) {
						continue
					}
					cartSpreadGo(to, from, d)
				}
			}
		}
		step *= n
		g = g[n+1:]
	}
}

func cartHalf(w []uint32, b []int8, common, groups []byte) {
	var base uint64
	for _, c := range common {
		base = roundAdd(base, codeInput(b, int(c), false), false)
	}
	for p := groups; len(p) > 0; p = p[1+int(p[0]):] {
		base = roundAdd(base, codeInput(b, int(p[1]), false), false)
	}
	putRoundEntry(w, 0, base)
	step := 1
	for g := groups; len(g) > 0; {
		n := int(g[0])
		first := cutNeg(codeInput(b, int(g[1]), false))
		for j := 1; j < n; j++ {
			diff := roundAdd(codeInput(b, int(g[1+j]), false), first, false)
			for z := range step {
				putRoundEntry(w, j*step+z, roundAdd(roundEntry(w, z), diff, false))
			}
		}
		step *= n
		g = g[1+n:]
	}
}

func cartCrossGo(dst []int32, left, right []uint32) {
	for i := 0; i < len(left)/2; i++ {
		x := roundEntry(left, i)
		for j := 0; j < len(right)/2; j++ {
			projectStore(dst, roundAdd(x, roundEntry(right, j), false))
			dst = dst[4:]
		}
	}
}

// Mul4 uses the destination as temporary storage in Expand mode. Split
// forms two smaller, ordered halfword tables in w. The three arguments
// and the backing plan must not overlap.
func (p *CartesianPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m == 0 || len(dst) != p.m*4 || len(b) != p.k*4 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.fallback != nil {
		return p.fallback.Mul4(dst, b, w)
	}
	first := cartHeader + int(p.data[1])
	common, groups := p.data[cartHeader:first], p.data[first:]
	if p.mode == CartesianExpand || p.mode == CartesianExpandGo {
		cartDirect(dst, b, common, groups, int(p.data[3]), p.mode == CartesianExpand)
		return nil
	}
	off := 2 * p.span()
	right, left := w[:off], w[off:p.WorkLen4()]
	split := int(p.data[4])
	cartHalf(right, b, nil, groups[:split])
	cartHalf(left, b, common, groups[split:])
	if p.mode == CartesianSplit && cartNativeCross(dst, left, right) {
		return nil
	}
	cartCrossGo(dst, left, right)
	return nil
}
