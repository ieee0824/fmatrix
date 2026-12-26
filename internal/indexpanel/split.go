//go:build !armprobe || splitprobe

package indexpanel

// Seven fixes the number of right reads at seven. The right table
// is either the original six-block line or a split seven-cycle.
// The left code is 11 bytes (bundles) or 12 bytes (two windows).
type Seven struct {
	words []uint32
	codes []byte
	split bool
}

const (
	splitEntries = 11977
	splitSingle  = splitEntries - triple7Half - 128
	lineSingle   = triple7Size - triple7Half - 128
)

// Keep the assignment of all columns to triple groups unchanged.
// Physical group order is B,Y,X,C,D,E,F. The pair cycle instead
// visits B,Y,C,D,E,F,X, with A=Y union X in the old line.
type splitLayout struct{ tripleLayout }

func splitNext(g int) int { return [7]int{1, 3, 0, 4, 5, 6, 2}[g] }

func (q *splitLayout) init(columns bool) {
	q.groups, q.total, q.half, q.single = 7, splitEntries, triple7Half, splitSingle
	q.start = [11]int{0, 22, 33, 43, 64, 85, 106, 128}
	q.triples = [10]int{0, 1540, 1705, 2870, 7777, 9107, 10437}
	at := triple7Half
	for g := range 7 {
		a, b := q.start[g], q.start[g+1]
		if columns {
			for x := a; x < b; x++ {
				q.group[x] = byte(g)
			}
		}
		q.inner[g] = at
		at += choose2(b - a)
	}
	for g := range 7 {
		h := splitNext(g)
		q.cross[g] = at
		at += (q.start[g+1] - q.start[g]) * (q.start[h+1] - q.start[h])
	}
}

const (
	splitYYX = 1825 // after C(22,3) + C(11,3) + C(10,3)
	splitYXX = splitYYX + 55*10
)

func (q *splitLayout) rank(v [3]byte) uint32 {
	g, h := q.group[v[0]], q.group[v[2]]
	if g == h {
		return q.triple(v)
	}
	if q.group[v[1]] == g {
		return splitYYX + 55*uint32(v[2]-33) + q.pair(v[0], v[1]) - uint32(q.inner[1])
	}
	return splitYXX + 45*uint32(v[0]-22) + q.pair(v[1], v[2]) - uint32(q.inner[2])
}

func (q *splitLayout) encode(row *[16]byte) [3]uint32 {
	var slots [7][2]byte
	var count [7]int
	var triples [5][3]byte
	var pairs [5]uint32
	var singles [2]byte
	nt, np, ns := 0, 0, 0
	for _, v := range row {
		g := q.group[v]
		if g == 2 {
			g = 1
		}
		if count[g] == 2 {
			triples[nt] = [3]byte{slots[g][0], slots[g][1], v}
			nt++
			count[g] = 0
		} else {
			slots[g][count[g]] = v
			count[g]++
		}
	}
	// Split only the residue of A. The X columns are a suffix.
	for _, v := range slots[1][:count[1]] {
		if v >= 33 {
			slots[2][count[2]] = v
			count[2]++
		}
	}
	count[1] -= count[2]
	start := 0
	for g, n := range count {
		if n == 0 {
			start = g
			break
		}
	}
	pending := false
	var carry byte
	for g, j := start, 0; j <= 7; j++ {
		if count[g] == 0 || j == 7 {
			if pending {
				singles[ns] = carry
				ns++
				pending = false
			}
		} else {
			for _, v := range slots[g][:count[g]] {
				if pending {
					pairs[np] = q.pair(carry, v)
					np++
				} else {
					carry = v
				}
				pending = !pending
			}
		}
		g = splitNext(g)
	}
	// Six reads can always be extended to seven. For YXX it is
	// essential to split off Y: Y-X is absent from the table.
	if nt+np+ns == 6 {
		nt--
		v := triples[nt]
		if q.group[v[0]] == q.group[v[1]] {
			pairs[np], singles[ns] = q.pair(v[0], v[1]), v[2]
		} else {
			pairs[np], singles[ns] = q.pair(v[1], v[2]), v[0]
		}
		np++
		ns++
	}
	var lo, hi [2]uint32
	for i := range ns {
		x, y := q.rank(triples[2+i]), uint32(q.single)+uint32(singles[i])
		if x >= triple7Half {
			x, y = y, x
		}
		lo[i], hi[i] = x, y-triple7Half
	}
	for i := 0; i+1 < np; i += 2 {
		lo[ns+i/2], hi[ns+i/2] = pairs[i], pairs[i+1]-triple7Half
	}
	p := pairs[np-1] - triple7Half
	return [3]uint32{q.rank(triples[0]) | q.rank(triples[1])<<14,
		lo[0] | lo[1]<<13 | p<<26, p>>6 | hi[0]<<6 | hi[1]<<19}
}

// Encode an existing seven-read plan as 28+12+24+24 bits. A pair
// rank is less than 3584. The top three bits 111 in a bundle thus
// leave exactly 14+7 bits for a triple and a singleton.
func sevenBundle(out []byte, words [3]uint32, single uint32) {
	id := tripleIDs(words[:], 7)
	p := id[4] - triple7Half
	x := words[0] | p<<28
	out[0], out[1], out[2], out[3], out[4] = byte(x), byte(x>>8), byte(x>>16), byte(x>>24), byte(p>>4)
	for j := range 2 {
		a, b := id[2+j], id[5+j]
		var z uint32
		if a < triple7Half {
			z = 0xe00000 | a<<7 | (b - single)
		} else if b >= single+128 {
			z = 0xe00000 | b<<7 | (a - single)
		} else {
			z = (a-triple7Half)<<12 | (b - triple7Half)
		}
		i := 5 + 3*j
		out[i], out[i+1], out[i+2] = byte(z), byte(z>>8), byte(z>>16)
	}
}

func sevenRanks(c []byte, single uint32) (id [7]uint32) {
	x := uint32(c[0]) | uint32(c[1])<<8 | uint32(c[2])<<16 | uint32(c[3])<<24
	id[0], id[1], id[4] = x&16383, x>>14&16383, triple7Half+(x>>28|uint32(c[4])<<4)
	for j := range 2 {
		i := 5 + 3*j
		z := uint32(c[i]) | uint32(c[i+1])<<8 | uint32(c[i+2])<<16
		if z >= 0xe00000 {
			id[2+j], id[5+j] = z>>7&16383, single+(z&127)
		} else {
			id[2+j], id[5+j] = triple7Half+(z>>12), triple7Half+(z&4095)
		}
	}
	return
}

// PackSeven takes sorted distinct position lists. Use PackTriples
// for the original 12-byte line if no width selection is needed.
func PackSeven(cols []byte, m, k, d int, split, compact bool) (*Seven, error) {
	if k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	var q splitLayout
	if split {
		q.init(true)
	} else {
		q.tripleLayout.init(7, true)
	}
	p := &Seven{split: split}
	if compact {
		p.codes = make([]byte, 11*m)
	} else {
		p.words = make([]uint32, 3*m)
	}
	for i := range m {
		row := (*[16]byte)(cols[16*i:])
		var w [3]uint32
		if split {
			w = q.encode(row)
		} else {
			w = q.tripleLayout.encode(row, 7)
		}
		if compact {
			sevenBundle(p.codes[11*i:], w, uint32(q.single))
		} else {
			copy(p.words[3*i:], w[:])
		}
	}
	return p, nil
}

func (p *Seven) Bytes() int { return len(p.codes) + len(p.words)*4 }
func (p *Seven) WorkLen4() int {
	if p.split {
		return 2 * splitEntries
	}
	return 2 * triple7Size
}
