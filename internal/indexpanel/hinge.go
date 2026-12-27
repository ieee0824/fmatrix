//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe)

package indexpanel

import "encoding/binary"

// Two neighboring groups refer to the empty sum at the same origin.
// All other entries use the 255 nonzero displacements on their own side.
type HingeMode byte

const (
	HingeRoom HingeMode = iota
	HingeFixed
	HingeFit
	HingeByte
	HingeJoin
)

type hingeOrder struct {
	ids                [16]int
	base, pitch, words int
}

// The first and last arms are outside the regular gaps. For fixed
// endpoints each inner gap contains one disjoint pair of arms.
func hingePlace(q []int, ids [16]int) hingeOrder {
	h := hingeOrder{ids: ids, base: q[ids[0]], pitch: 1}
	for i := 1; i+1 < len(q); i += 2 {
		h.pitch = max(h.pitch, 1+q[ids[i]]+q[ids[i+1]])
	}
	h.words = h.base + 1 + (len(q)/2-1)*h.pitch + q[ids[len(q)-1]]
	return h
}

// Try unordered endpoint pairs in input order. Pair the remaining
// extremes to minimize their largest sum. Reversing the whole sequence
// doesn't change the footprint. q contains the nonzero counts only.
func hingeChoose(q []int, mode HingeMode) hingeOrder {
	var ids [16]int
	n := len(q)
	for i := range n {
		ids[i] = i
	}
	if mode == HingeRoom {
		return hingeOrder{ids, 255, 512, n * 256}
	}
	if mode == HingeFixed {
		return hingePlace(q, ids)
	}
	for i := 1; i < n; i++ {
		for j := i; j > 0 && q[ids[j-1]] > q[ids[j]]; j-- {
			ids[j-1], ids[j] = ids[j], ids[j-1]
		}
	}
	best := hingeOrder{words: 1 << 30}
	for x := 0; x < n-1; x++ {
		for y := x + 1; y < n; y++ {
			var order [16]int
			order[0], order[n-1] = x, y
			j := 0
			for _, g := range ids[:n] {
				if g == x || g == y {
					continue
				}
				if 2*j < n-2 {
					order[1+2*j] = g
				} else {
					order[2*(n-2-j)] = g
				}
				j++
			}
			h := hingePlace(q, order)
			if h.words < best.words || h.words == best.words && h.pitch < best.pitch {
				best = h
			}
		}
	}
	return best
}

type HingePlan struct {
	m         int
	bytesOnly bool
	data      []byte
}

// The head plus two bytes per group keeps the row stream word aligned.
// After the stream, nonempty masks appear in increasing address order.
const hingeHead = 8

func PackHinge(a []int8, m, k int, mode HingeMode) (*HingePlan, error) {
	if k != 128 || mode > HingeJoin {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	var d stripCodes
	n, ranks := 16, src.rows
	if mode == HingeJoin {
		tmp := make([]byte, 8*m)
		if d.rank(src.rows, tmp, m, 8) {
			ok := true
			for j := range 8 {
				if d.counts[j] == 256 && d.masks[j][0] != 0 {
					ok = false
				}
			}
			if ok {
				n, ranks = 8, tmp
			}
		}
	}
	if n == 16 && !d.rank(src.rows, ranks, m, 16) {
		return nil, ErrShape
	}
	var q [16]int
	head := hingeHead + 2*n
	at := head + m*n
	end := at
	for g := range n {
		q[g] = d.counts[g]
		if d.masks[g][0] == 0 {
			q[g]--
		}
		end += q[g] * (16 / n)
	}
	order := hingeChoose(q[:n], mode)
	data := make([]byte, end)
	data[0], data[1] = byte(n), byte(order.base)
	binary.LittleEndian.PutUint16(data[2:], uint16(order.pitch))
	binary.LittleEndian.PutUint16(data[4:], uint16(order.words))
	for j, g := range order.ids[:n] {
		pos := hingeHead + 2*j
		data[pos], data[pos+1] = byte(g), byte(q[g])
		skip := d.counts[g] - q[g]
		for _, mask := range d.masks[g][skip:d.counts[g]] {
			data[at] = byte(mask)
			at++
			if n == 8 {
				data[at] = byte(mask >> 8)
				at++
			}
		}
		for i := range m {
			code := int(ranks[n*i+g]) + 1 - skip
			if j%2 == 0 && code != 0 {
				code = q[g] + 1 - code
			}
			data[head+i*n+j] = byte(code)
		}
	}
	return &HingePlan{m, mode == HingeByte, data}, nil
}

func (p *HingePlan) Groups() int { return int(p.data[0]) }
func (p *HingePlan) Bytes() int  { return len(p.data) }
func (p *HingePlan) Pitch() int  { return int(binary.LittleEndian.Uint16(p.data[2:])) }
func (p *HingePlan) WorkLen4() int {
	return 1024/p.Groups() + 2*int(binary.LittleEndian.Uint16(p.data[4:]))
}

func (p *HingePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != p.m*4 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeHinge(dst, b, w) {
		return nil
	}
	n, pitch, base := p.Groups(), p.Pitch(), int(p.data[1])
	head := hingeHead + 2*n
	at := head + p.m*n
	tmp, table := w[:1024/n], w[1024/n:]
	for j := range n {
		pos := hingeHead + 2*j
		g, q := int(p.data[pos]), int(p.data[pos+1])
		ptr := base + (j/2)*pitch
		if j%2 == 0 {
			putRoundEntry(table, ptr, 0)
			ptr -= q
		} else {
			ptr++
		}
		if q == 0 {
			continue
		}
		for h := range 32 / n {
			var terms [4]uint64
			for d := range 4 {
				terms[d] = codeInput(b, g*(128/n)+4*h+d, false)
			}
			roundBlockGo(tmp[32*h:], 0, terms[:], false)
		}
		for i := range q {
			var v uint64
			for h := range 16 / n {
				k := int(p.data[at])
				at++
				v = roundAdd(v, roundEntry(tmp, 32*h+(k&15)), false)
				v = roundAdd(v, roundEntry(tmp, 32*h+16+(k>>4)), false)
			}
			putRoundEntry(table, ptr+i, v)
		}
	}
	for i := range p.m {
		var v uint64
		for j := 0; j < n; j += 2 {
			k := head + i*n + j
			ptr := base + (j/2)*pitch
			v = roundAdd(v, roundEntry(table, ptr-int(p.data[k])), false)
			v = roundAdd(v, roundEntry(table, ptr+int(p.data[k+1])), false)
		}
		projectStore(dst[4*i:], v)
	}
	return nil
}
