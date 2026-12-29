package productgrid

import "encoding/binary"

// Packed returns a plan retaining only variable-length integer streams
// for its binary layers. A product decodes one pair at a time and never
// materializes the expanded layers. Packing involves no rounding.
func (p *Flexible) Packed() *Flexible {
	if p.streams != nil || len(p.dual) == 0 {
		return p
	}
	q := *p
	q.dual = make([][]edge, len(p.dual)) // preserve the number of axes
	q.streams = make([][]byte, len(p.dual))
	var tmp []byte
	for h, layer := range p.dual {
		step := 1 << h
		tmp = tmp[:0]
		for b := 0; b < len(layer); b += 2 * step {
			for i := b; i < b+step; i++ {
				a, c := layer[i], layer[i+step]
				tmp = binary.AppendUvarint(tmp, a.a)
				tmp = binary.AppendUvarint(tmp, a.b)
				tmp = binary.AppendUvarint(tmp, c.a)
				tmp = binary.AppendUvarint(tmp, c.b)
			}
		}
		q.streams[h] = make([]byte, len(tmp))
		copy(q.streams[h], tmp)
	}
	return &q
}

// All streams are private and were emitted by Packed.
func take(v []byte) (int64, []byte) {
	if v[0] < 128 {
		return int64(v[0]), v[1:]
	}
	x, n := binary.Uvarint(v)
	return int64(x), v[n:]
}

func packedProduct(v []int64, layer []byte, step int, rev bool) {
	for base := 0; base < len(v); base += step * 2 {
		for i := base; i < base+step; i++ {
			j := i + step
			var a, b, c, d int64
			a, layer = take(layer)
			b, layer = take(layer)
			c, layer = take(layer)
			d, layer = take(layer)
			if rev {
				b, c = c, b
			}
			u, w := v[i], v[j]
			v[i], v[j] = u*a+w*b, u*c+w*d
		}
	}
}
