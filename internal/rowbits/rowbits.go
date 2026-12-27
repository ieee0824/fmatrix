// Package rowbits encodes blocks of rows of a 128-column binary matrix.
// A row lists two or three distinct column numbers in increasing order,
// with zero in the third byte for a two-column row. The two block formats
// are separate. Each is self-delimiting, MSB first, with zero padding.
//
// See tools/exploration/rivals/seventeenth/graph/ROWS23.md for the format.
package rowbits

import "math/bits"

// Encode4 returns a 7- to 10-byte block in data[:n], or n == 0 for bad rows.
func Encode4(rows [4][3]byte) (data [10]byte, n int) {
	n = encode(data[:], rows[:])
	return data, n
}

// Encode8 returns a 14- to 19-byte block in data[:n], or n == 0 for bad rows.
func Encode8(rows [8][3]byte) (data [19]byte, n int) {
	n = encode(data[:], rows[:])
	return data, n
}

// Decode4 reads one block, leaving src[n:] for the caller. Truncated or
// noncanonical encodings return zero rows and n == 0.
func Decode4(src []byte) (rows [4][3]byte, n int) {
	n = decode(rows[:], src)
	if n == 0 {
		return [4][3]byte{}, 0
	}
	return rows, n
}

// Decode8 reads one block, leaving src[n:] for the caller. Truncated or
// noncanonical encodings return zero rows and n == 0.
func Decode8(src []byte) (rows [8][3]byte, n int) {
	n = decode(rows[:], src)
	if n == 0 {
		return [8][3]byte{}, 0
	}
	return rows, n
}

// Fold only a group of three in the four-row format. In the eight-row
// format fold consecutive pairs of triples, excluding any unpaired last one.
func foldedRows(size int, triples byte) byte {
	t := bits.OnesCount8(triples)
	if size == 4 {
		if t == 3 {
			return triples
		}
		return 0
	}
	if t%2 != 0 {
		triples &^= 1 << (bits.Len8(triples) - 1)
	}
	return triples
}

func encode(dst []byte, rows [][3]byte) int {
	var arcs [8]arc
	var triples byte
	for i, row := range rows {
		p, ok := makeArc(row)
		if !ok {
			return 0
		}
		arcs[i] = p
		if row[2] != 0 {
			triples |= 1 << i
		}
	}

	w := writer{dst: dst}
	folded := foldedRows(len(rows), triples)
	if len(rows) == 4 {
		w.header4(triples)
		if folded != 0 {
			z := 0
			for m := folded; m != 0; m &= m - 1 {
				z = 3*z + arcs[bits.TrailingZeros8(m)].fold3()
			}
			w.put(z, 5)
		}
	} else {
		w.header8(triples)
		for m := folded; m != 0; {
			i := bits.TrailingZeros8(m)
			m &= m - 1
			j := bits.TrailingZeros8(m)
			m &= m - 1
			w.put(11*arcs[i].fold11()+arcs[j].fold11(), 7)
		}
	}

	// All high digits precede the per-row fields, in order of occurrence.
	for i, p := range arcs[:len(rows)] {
		switch {
		case triples&(1<<i) == 0:
			w.put(p.i<<6|p.x, 13)
		case folded&(1<<i) == 0:
			w.put(p.i<<12|p.x<<6|p.y, 19)
		case len(rows) == 4:
			w.put(p.i<<10|(p.x&31)<<5|(p.y&31), 17)
		default:
			w.put(p.i<<8|(p.x&15)<<4|(p.y&15), 15)
		}
	}
	return w.finish()
}

func decode(rows [][3]byte, src []byte) int {
	r := reader{src: src}
	var triples byte
	var ok bool
	if len(rows) == 4 {
		triples, ok = r.header4()
	} else {
		triples, ok = r.header8()
	}
	if !ok || r.short {
		return 0
	}
	folded := foldedRows(len(rows), triples)
	var high [8]int
	if len(rows) == 4 && folded != 0 {
		z := r.get(5)
		if z >= 27 {
			return 0
		}
		for m := folded; m != 0; {
			i := bits.Len8(m) - 1
			high[i], z = z%3, z/3
			m &^= 1 << i
		}
	} else if len(rows) == 8 {
		for m := folded; m != 0; {
			z := r.get(7)
			if z >= 121 {
				return 0
			}
			high[bits.TrailingZeros8(m)] = z / 11
			m &= m - 1
			high[bits.TrailingZeros8(m)] = z % 11
			m &= m - 1
		}
	}

	for i := range rows {
		triple := triples&(1<<i) != 0
		var p arc
		switch {
		case !triple:
			v := r.get(13)
			p = arc{v >> 6, v & 63, 0}
		case folded&(1<<i) == 0:
			v := r.get(19)
			p = arc{v >> 12, v >> 6 & 63, v & 63}
		case len(rows) == 4:
			v := r.get(17)
			p = arc{v >> 10, v >> 5 & 31, v & 31}
			p.unfold3(high[i])
		default:
			v := r.get(15)
			p = arc{v >> 8, v >> 4 & 15, v & 15}
			p.unfold11(high[i])
		}
		rows[i], ok = p.row(triple)
		if !ok || r.short {
			return 0
		}
	}
	return r.finish()
}
