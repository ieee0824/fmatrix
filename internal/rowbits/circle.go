package rowbits

// An arc starts at i and advances x+1, then (for triples) y+1, mod 128.
// The omitted gap is largest. In a tie, choose the smallest possible i.
type arc struct {
	i, x, y int
}

func makeArc(row [3]byte) (arc, bool) {
	i, j, k := int(row[0]), int(row[1]), int(row[2])
	if i >= j || j >= 128 {
		return arc{}, false
	}
	a := j - i
	if k == 0 {
		if a > 64 {
			return arc{j, 127 - a, 0}, true
		}
		return arc{i, a - 1, 0}, true
	}
	if j >= k || k >= 128 {
		return arc{}, false
	}
	b, c := k-j, 128+i-k
	switch {
	case c >= a && c >= b:
		return arc{i, a - 1, b - 1}, true
	case a >= b:
		return arc{j, b - 1, c - 1}, true
	default:
		return arc{k, c - 1, a - 1}, true
	}
}

// row rejects both impossible gaps and noncanonical rotations of a valid row.
func (p arc) row(triple bool) ([3]byte, bool) {
	i := p.i
	j := (i + p.x + 1) & 127
	if !triple {
		if j < i {
			if p.x == 63 {
				return [3]byte{}, false
			}
			i, j = j, i
		}
		return [3]byte{byte(i), byte(j), 0}, true
	}
	k := (j + p.y + 1) & 127
	a, b := p.x+1, p.y+1
	c := 128 - a - b
	if c < a || c < b || c == a && j < i || c == b && k < i {
		return [3]byte{}, false
	}
	// The two advances together are shorter than a full turn.
	if j < i {
		i, j, k = j, k, i
	} else if k < i {
		i, j, k = k, i, j
	}
	return [3]byte{byte(i), byte(j), byte(k)}, true
}

// Legal triples have 2x+y <= 125 and x+2y <= 125. Reflecting the top
// quadrant changes x+2y to 253-(x+2y), so 128 separates the two cases.
// Three base-3 digits fit in five bits.
func (p *arc) fold3() int {
	if p.x >= 32 && p.y >= 32 {
		p.x, p.y = 63-p.x, 95-p.y
	}
	return 2*(p.x>>5) + (p.y >> 5)
}

func (p *arc) unfold3(z int) {
	p.x |= (z >> 1) << 5
	p.y |= (z & 1) << 5
	if p.x+2*p.y >= 128 {
		p.x, p.y = 63-p.x, 95-p.y
	}
}

// For four low bits, the possible pairs of high digits are the 3x3
// square and (3,0), (3,1), (0,3), (1,3). Fold the second and fourth
// outliers onto the first and third. Two base-11 digits fit in seven bits.
func (p *arc) fold11() int {
	x, y := p.x>>4, p.y>>4
	switch {
	case x == 3:
		if y == 1 {
			p.x, p.y = 111-p.x, 31-p.y
		}
		return 9
	case y == 3:
		if x == 1 {
			p.x, p.y = 31-p.x, 111-p.y
		}
		return 10
	default:
		return 3*x + y
	}
}

func (p *arc) unfold11(z int) {
	switch z {
	case 9:
		p.x |= 48
		if 2*p.x+p.y >= 128 {
			p.x, p.y = 111-p.x, 31-p.y
		}
	case 10:
		p.y |= 48
		if p.x+2*p.y >= 128 {
			p.x, p.y = 31-p.x, 111-p.y
		}
	default:
		p.x |= (z / 3) << 4
		p.y |= (z % 3) << 4
	}
}
