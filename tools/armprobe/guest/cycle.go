//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/cyclic"
	"fmatrix/internal/bilevel"
	"fmatrix/internal/intproduct"
	"fmatrix/tools/armprobe/wire"
)

const (
	cycleDense = iota
	cycleBits
	cycleRuns
	cycleAuto
	cyclePulse
	cycleFloors
	cycleBitmap
	cycleWords
	cycleCSA
	cycleFast
	cycleMethods
	cycleMagic = 0x31545943 // CYT1
)

type cycleJob struct {
	m, k, n     int
	a, b        []int32
	left, right []cyclic.Pulse
	want        []int64
}

func readCycle(pos uintptr, h []uint32) (cycleJob, bool) {
	m, k, n := int(h[1]), int(h[2]), int(h[3])
	data := cycleJob{m: m, k: k, n: n}
	if m <= 0 || m > 65536 || n <= 0 || n > 65536 || k <= 0 || m > (wire.MaxOutput/8-1)/n || h[4] == 0 || h[4] > 3 {
		return data, false
	}
	cursor := pos + 32
	if h[4]&1 != 0 {
		// The worst run list needs at most k+1 words per signal.
		if k > (10<<20)/(m+n) {
			return data, false
		}
		data.a = region[int32](cursor, m*k)
		cursor += uintptr(4 * m * k)
		data.b = region[int32](cursor, k*n)
		cursor += uintptr(4 * k * n)
	}
	if h[4]&2 != 0 {
		data.left = region[cyclic.Pulse](cursor, m)
		cursor += uintptr(20 * m)
		data.right = region[cyclic.Pulse](cursor, n)
		cursor += uintptr(20 * n)
	}
	if cursor+uintptr(8*m*n) != pos+uintptr(h[0]) {
		return data, false
	}
	data.want = region[int64](cursor, m*n)
	return data, true
}

// The automatic method tries the left signal family first, and
// discards any partial detection before taking the bitset fallback.
// Compare its end-to-end cost with choosing bitsets from the start.
func (c *cycleJob) run(which int, dst []int64) bool {
	var (
		a, b         *cyclic.Family
		bitsA, bitsB *bilevel.Family
		p            cyclic.Plan
		err          error
	)
	binary := which == cycleBits || which == cycleRuns || which == cycleWords || which == cycleCSA
	put(uint32(which + 1))
	lo := allocated()
	if which != cycleDense {
		start()
		switch which {
		case cyclePulse, cycleFloors:
			a, err = cyclic.NewLeft(c.k, c.left)
			if err == nil {
				b, err = cyclic.NewRight(c.k, c.right)
			}
		case cycleBitmap, cycleFast:
			work := make([]uint32, cyclic.BitmapLen(c.k))
			a, err = cyclic.PackLeftWithBitmap(c.a, c.m, c.k, work)
			if err == nil {
				b, err = cyclic.PackRightWithBitmap(c.b, c.k, c.n, work)
			}
			if err == cyclic.ErrPulse {
				binary = true
			}
		case cycleAuto:
			a, err = cyclic.PackLeft(c.a, c.m, c.k)
			if err == nil {
				b, err = cyclic.PackRight(c.b, c.k, c.n)
			}
			if err == cyclic.ErrPulse {
				binary = true
			}
		}
		if binary && which >= cycleWords {
			bitsA, err = bilevel.PackWords(c.a, c.k, true)
			if err == nil {
				bitsB, err = bilevel.PackWords(c.b, c.k, false)
			}
		} else if binary {
			bitsA, err = bilevel.Pack(c.a, c.k, true, which == cycleRuns)
			if err == nil {
				bitsB, err = bilevel.Pack(c.b, c.k, false, which == cycleRuns)
			}
		} else if err == nil {
			p, err = cyclic.Prepare(a, b)
		}
		end()
		if err != nil {
			return false
		}
	}
	var size int64
	if binary {
		size = bitsA.Bytes() + bitsB.Bytes()
	} else if which != cycleDense {
		size = a.Bytes() + b.Bytes()
	}
	put(uint32(size))
	put(allocated() - lo)
	if (which == cycleAuto || which == cycleBitmap || which == cycleFast) && binary {
		put(1)
	} else {
		put(0)
	}
	before := allocated()
	switch {
	case which == cycleDense:
		start()
		intproduct.Triple(dst, c.a, c.b, c.m, c.k, c.n)
		end()
	case binary && which >= cycleCSA:
		start()
		bilevel.MulGrouped(dst, bitsA, bitsB)
		end()
	case binary:
		start()
		bilevel.Mul(dst, bitsA, bitsB)
		end()
	case which == cycleFloors:
		start()
		err = p.MulTwoSums(dst)
		end()
	default:
		start()
		err = p.Mul(dst)
		end()
	}
	if err != nil || allocated() != before {
		return false
	}
	for i, v := range c.want {
		if v != dst[i] {
			return false
		}
	}
	return true
}

func cycleCases(header []uint32) bool {
	if header[1] > wire.MaxInput || header[3] > 5 {
		return false
	}
	ptr, stop := uintptr(inputAddr+16), uintptr(inputAddr+header[1])
	for i := uint32(1); i <= header[2]; i++ {
		if ptr+32 > stop {
			return false
		}
		h := region[uint32](ptr, 8)
		if h[0] < 32 || h[0] > wire.MaxInput || ptr+uintptr(h[0]) > stop {
			return false
		}
		c, ok := readCycle(ptr, h)
		if !ok {
			return false
		}
		put(i)
		out := region[int64](outputAddr, c.m*c.n+1)
		last := len(out) - 1
		for ix := range cycleMethods {
			which := ix
			if header[3]&1 != 0 {
				which = cycleMethods - 1 - ix
			}
			if header[3]&4 != 0 {
				if c.a == nil || which != cycleBits && which < cycleWords {
					continue
				}
			} else if header[3]&2 != 0 {
				if c.a == nil || which != cycleBits && which != cycleAuto && which != cycleBitmap {
					continue
				}
			} else if which >= cycleBitmap || which < cyclePulse && c.a == nil || which >= cyclePulse && c.left == nil {
				continue
			}
			reset()
			for j, v := range c.want {
				out[j] = ^v
			}
			out[last] = 0x7213
			if !c.run(which, out[:last:last]) || out[last] != 0x7213 {
				return false
			}
		}
		ptr += uintptr(h[0])
	}
	return ptr == stop
}
