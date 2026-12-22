package lowbit

// One lane consumes at most one 16-bit word. The stream has a final
// zero word so that a refill can also be implemented with a masked read.
type ansCursor struct {
	state ansState
	words []uint16
}

// Decode a whole number of strips. Each strip size is a multiple of
// four, so lane zero always starts the next call. Look up all four
// slots before consuming any refill words.
func (d *ansCursor) decodeGo(out []int8, t *ansTable) {
	x, y, z, w := d.state[0], d.state[1], d.state[2], d.state[3]
	next := 0
	for len(out) >= 4 {
		a, b, c, e := t[x&ansMask], t[y&ansMask], t[z&ansMask], t[w&ansMask]
		out[0], out[1], out[2], out[3] = int8(a>>24), int8(b>>24), int8(c>>24), int8(e>>24)
		x = ansInverse(x, a)
		y = ansInverse(y, b)
		z = ansInverse(z, c)
		w = ansInverse(w, e)
		if x < ansBase {
			x = x<<16 | uint32(d.words[next])
			next++
		}
		if y < ansBase {
			y = y<<16 | uint32(d.words[next])
			next++
		}
		if z < ansBase {
			z = z<<16 | uint32(d.words[next])
			next++
		}
		if w < ansBase {
			w = w<<16 | uint32(d.words[next])
			next++
		}
		out = out[4:]
	}
	d.state = ansState{x, y, z, w}
	d.words = d.words[next:]
}

func ansInverse(x, entry uint32) uint32 {
	f := (entry>>ansBits)&ansMask + 1
	return (x>>ansBits)*f + entry&ansMask
}
