//go:build armprobe || chainbench

package blockdot

func refGet(src []byte, w int) (int, []byte) {
	if w == 1 {
		return int(src[0]), src[1:]
	}
	return int(src[0]) | int(src[1])<<8, src[2:]
}

func refCount(src []byte) (int, []byte) {
	n := int(src[0] >> 3)
	if n < 31 {
		return n, src[1:]
	}
	x, rest := refGet(src[1:], 2)
	return x + 1, rest
}

type refVec [4]int32

func refLoad(partial []int32, id int) refVec { return refVec(partial[4*id:]) }
func refStore(dst []int32, v refVec) []int32 {
	*(*refVec)(dst) = v
	return dst[4:]
}

func refAdd(a, b refVec) refVec {
	return refVec{a[0] + b[0], a[1] + b[1], a[2] + b[2], a[3] + b[3]}
}

func refSub(a, b refVec) refVec {
	return refVec{a[0] - b[0], a[1] - b[1], a[2] - b[2], a[3] - b[3]}
}

func refSum(src []byte, partial []int32, n, w int, gap bool) (refVec, []byte) {
	if n == 0 {
		return refVec{}, src
	}
	x, src := refGet(src, w)
	v := refLoad(partial, x)
	for j := 1; j < n; j++ {
		if gap {
			x += int(src[0]) + 1
			src = src[1:]
		} else {
			x, src = refGet(src, w)
		}
		v = refAdd(v, refLoad(partial, x))
	}
	return v, src
}

// Interpret P directly. At every record boundary sum equals the preceding
// output row. No temporary list of decoded references or output readback.
func (p *RefPack4) restore(dst, partial []int32) {
	src := p.program
	switch p.format {
	case refRaw:
		for i := range p.left.m {
			row := refRow(&p.left, i)
			var v refVec
			if len(row) != 0 {
				v = refLoad(partial, int(row[0]))
				for _, x := range row[1:] {
					v = refAdd(v, refLoad(partial, int(x)))
				}
			}
			dst = refStore(dst, v)
		}
		return
	case refByteRows:
		for range p.left.m {
			v, rest := refSum(src, partial, p.left.degree, 1, false)
			dst = refStore(dst, v)
			src = rest
		}
		return
	}

	w := int(p.width)
	var sum refVec
	for len(src) != 0 {
		op := src[0] & 7
		n, tail := refCount(src)
		src = tail
		switch op {
		case refLiteral, refGap:
			sum, src = refSum(src, partial, n, w, op == refGap)
			dst = refStore(dst, sum)
		case refEdit:
			plus, tail := refCount(src)
			src = tail
			for range n {
				x, tail := refGet(src, w)
				src = tail
				sum = refSub(sum, refLoad(partial, x))
			}
			for range plus {
				x, tail := refGet(src, w)
				src = tail
				sum = refAdd(sum, refLoad(partial, x))
			}
			dst = refStore(dst, sum)
		case refRepeat:
			last, tail := refGet(src, 2)
			src = tail
			for range last + 1 {
				dst = refStore(dst, sum)
			}
		case refStrip, refRise, refFall, refSeed:
			last, tail := refGet(src, 2)
			first, tail := refGet(tail, w)
			second, tail := refGet(tail, w)
			src = tail
			id, step := first, second-first
			if op == refStrip {
				var base refVec
				base, src = refSum(src, partial, n, w, false)
				for range last + 1 {
					sum = refLoad(partial, id)
					if n > 0 {
						sum = refAdd(base, sum)
					}
					dst = refStore(dst, sum)
					id += step
				}
			} else {
				if op == refSeed {
					sum = refLoad(partial, id)
					dst = refStore(dst, sum)
					id += step
					last--
				}
				for range last + 1 {
					x := refLoad(partial, id)
					if op == refFall {
						sum = refSub(sum, x)
					} else {
						sum = refAdd(sum, x)
					}
					dst = refStore(dst, sum)
					id += step
				}
			}
		}
	}
}
