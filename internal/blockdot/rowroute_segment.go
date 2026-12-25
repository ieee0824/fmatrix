//go:build chainbench || armprobe

package blockdot

// The distance between two signed bytes is in [-255,255]. The two
// differences fit in a raw word together with a twelve-bit position.
// A segment may instead store all differences with reversed sign. This
// allows -128 in short records and keeps edge costs undirected.
type routeSegment struct {
	near, far, raw, wide int
	flip                 bool
}

func (q routeSegment) words() int { return 6*q.near + 7*q.far + q.raw }
func (q routeSegment) pairs() int { return 8*(q.near+q.far) + q.raw }

// Bits 28..31 are reserved for the routing distance. At most 116 narrow
// slots remain after the rightmost scan, hence at most 14 far octets.
func (q routeSegment) tag() uint32 {
	if q.near > 512 || q.far > 14 || q.raw > 4096 || q.pairs() > 4096 {
		panic("blockdot: route segment size")
	}
	t := uint32(q.near<<17 | q.far<<13 | q.raw)
	if q.flip {
		t |= 1 << 27
	}
	return t
}

func routeValue(row []int8, j int) int32 {
	if j >= len(row) {
		return 0
	}
	return int32(row[j])
}

// Pairs (0,2),(1,3) and so on, including a partial last group.
func routePair(row, parent []int8, u int) (int32, int32) {
	j := 2*(u&^1) + (u & 1)
	return routeValue(row, j) - routeValue(parent, j), routeValue(row, j+2) - routeValue(parent, j+2)
}

func routeNarrow(x, y int32) bool { return uint32(x+128)|uint32(y+128) < 256 }

func routeMeasure(row, parent []int8) routeSegment {
	var plus, minus rightSlots
	pairs, n1, n2, c1, c2 := 0, 0, 0, 0, 0
	for u := naturalSlots(len(row)) - 1; u >= 0; u-- {
		x, y := routePair(row, parent, u)
		if x|y == 0 {
			continue
		}
		pairs++
		if routeNarrow(x, y) {
			n1++
			if plus.take(uint32(u), nil) {
				c1++
			}
		}
		if routeNarrow(-x, -y) {
			n2++
			if minus.take(uint32(u), nil) {
				c2++
			}
		}
	}
	useMinus := n2/8+c2 > n1/8+c1 || n2/8+c2 == n1/8+c1 && n2 > n1
	if useMinus {
		n1, c1 = n2, c2
	}
	return routeSegment{near: c1, far: n1/8 - c1, raw: pairs - 8*(n1/8), wide: pairs - n1, flip: useMinus}
}

func routeBytePair(row, parent []int8, u int, flip bool) uint32 {
	x, y := routePair(row, parent, u)
	if flip {
		x, y = -x, -y
	}
	return uint32(u)<<20 | uint32(uint8(x)) | uint32(uint8(y))<<8
}

// No unpacked delta row or list of selected edges is materialized.
// The 512-byte mask only records the slots assigned to near octets.
func (q routeSegment) emit(out []uint32, row, parent []int8) {
	var used slotMask
	var pending rightSlots
	var slots [8]uint32
	var records [8]uint32
	width := naturalSlots(len(row))
	end := 6 * q.near
	if end > 0 {
		for u := width - 1; u >= 0; u-- {
			x, y := routePair(row, parent, u)
			if q.flip {
				x, y = -x, -y
			}
			if x|y == 0 || !routeNarrow(x, y) || !pending.take(uint32(u), &slots) {
				continue
			}
			for j, p := range slots {
				used[p>>5] |= 1 << (p & 31)
				records[j] = routeBytePair(row, parent, int(p), q.flip)
			}
			end -= 6
			putOctet(out[end:], records[:], true)
		}
		if end != 0 {
			panic("blockdot: route short count")
		}
	}
	if q.far == 0 && q.raw == 0 {
		return
	}
	far := out[6*q.near : 6*q.near+7*q.far]
	tail := out[6*q.near+7*q.far:]
	n := 0
	for u := 0; u < width; u++ {
		if used[u>>5]>>(u&31)&1 != 0 {
			continue
		}
		x, y := routePair(row, parent, u)
		if x|y == 0 {
			continue
		}
		if q.flip {
			x, y = -x, -y
		}
		if len(far) > 0 && routeNarrow(x, y) {
			records[n] = uint32(u)<<20 | uint32(uint8(x)) | uint32(uint8(y))<<8
			n++
			if n == 8 {
				far = putOctet(far, records[:], false)
				n = 0
			}
		} else {
			tail[0] = uint32(u)<<20 | (uint32(x) & 511) | (uint32(y)&511)<<9
			tail = tail[1:]
		}
	}
	if n != 0 || len(far) != 0 || len(tail) != 0 {
		panic("blockdot: route tail count")
	}
}

// A single segment contains at most 8192 signed differences multiplied
// by one signed byte. Its four accumulators cannot overflow int32.
func routeApply(sum *[4]int32, b []int8, u uint32, x, y int32) {
	j := int(2*(u&^1)+(u&1)) * 4
	v := b[j : j+4]
	sum[0] += x * int32(v[0])
	sum[1] += x * int32(v[1])
	sum[2] += x * int32(v[2])
	sum[3] += x * int32(v[3])
	if j+12 <= len(b) {
		w := b[j+8 : j+12]
		sum[0] += y * int32(w[0])
		sum[1] += y * int32(w[1])
		sum[2] += y * int32(w[2])
		sum[3] += y * int32(w[3])
	}
}

func routeDot(sum *[4]int32, b []int8, packed []uint32, tag uint32) []uint32 {
	near, far, raw := int(tag>>17&1023), int(tag>>13&15), int(tag&8191)
	for i := 0; i < near+far; i++ {
		var pos [8]uint32
		if i < near {
			p, r := packed[4], packed[5]
			a := p & 4095
			pos = [8]uint32{a, a + (p >> 26), a + (p >> 19 & 127), a + (p >> 12 & 127),
				a + (r & 255), a + (r >> 8 & 255), a + (r >> 16 & 255), a + (r >> 24)}
		} else {
			p, r, s := packed[4], packed[5], packed[6]
			pos = [8]uint32{p & 4095, p >> 12 & 4095, p>>24 | r<<8&4095, r >> 4 & 4095,
				r >> 16 & 4095, r>>28 | s<<4&4095, s >> 8 & 4095, s >> 20}
		}
		for j, u := range pos {
			w := packed[j/2] >> (16 * (j & 1))
			routeApply(sum, b, u, int32(int8(w)), int32(int8(w>>8)))
		}
		if i < near {
			packed = packed[6:]
		} else {
			packed = packed[7:]
		}
	}
	for _, v := range packed[:raw] {
		routeApply(sum, b, v>>20, int32(v<<23)>>23, int32(v<<14)>>23)
	}
	if tag>>27&1 != 0 {
		for i := range sum {
			sum[i] = -sum[i]
		}
	}
	return packed[raw:]
}
