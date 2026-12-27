//go:build !armprobe || code16probe

package indexpanel

// The high nibble 15 in both bytes selects the 256 corner cases.
// A triple (a,b,c) always occupies six slots a,b,c,bc,ac,ab.
// Bias 1 selects column 127, 2 selects column 1, 3 selects both.
func codeCorner(u int) (a, b int) {
	switch {
	case u < 49:
		return 240 + u/7, 246 + u%7
	case u < 51:
		a = 240 + 7*(u-49)
		return a, a + 3
	case u < 64:
		return 253, 240 + u - 51
	case u < 66:
		return 254 + (u - 64), 243 + 7*(u-64)
	case u < 72:
		return 254, 247 + u - 66
	case u < 77:
		return 255, 241 + u - 72
	case u < 117:
		a = 6 * (u - 77)
		return a, a + 3
	default:
		return u - 117, 253
	}
}

func codeDecode(v uint16) (a, b, bias int) {
	a, b = int(byte(v)), int(v>>8)
	if a&b >= 240 {
		u := (a-240)*8 + (b-240)/2
		bias = b & 1
		if u >= 117 {
			bias += 2
		}
		a, b = codeCorner(u)
	} else if r := b - 6*(a/6); uint(r) < 6 {
		b, bias = 247+r, 2
	} else if a > b {
		bias = 1
	}
	return
}

// The inverse encodes a sorted list of at most five positions.
// Entries after the end of the list are 128. No large inverse table
// is used. A row outside the family can still be stored as a patch.
type codeRow [5]byte

func codeEncode(row codeRow) (uint16, bool) {
	var groups [2]int
	var bits [2]int
	n, aux := 0, 0
	for _, v := range row {
		switch {
		case v == 128:
			continue
		case v < 6:
			aux |= 1 << v
		case v >= 126:
			aux |= 1 << (v - 120)
		default:
			t := int(v-6) / 3
			if n == 0 || groups[n-1] != t {
				if n == 2 {
					return 0, false
				}
				groups[n] = t
				n++
			}
			bits[n-1] |= 1 << ((v - 6) % 3)
		}
	}
	z := aux >> 7
	aux &= 127
	corner := func(u int) (uint16, bool) {
		return uint16(240+u/8) | uint16(240+(u%8)*2+z)<<8, true
	}
	ordered := func(i, j int) (uint16, bool) {
		if z != 0 {
			i, j = j, i
		}
		return uint16(i) | uint16(j)<<8, true
	}
	ix := [8]int{6, 0, 1, 5, 2, 4, 3, 7}
	p, q, r := aux&7, (aux>>3)&7, aux>>6
	x, y := ix[p], ix[q]
	if n == 0 {
		switch {
		case p == 7 && q == 0:
			return corner(49 + 15*r)
		case q == 7 && p == 0:
			return corner(50 + 15*r)
		case p == 7 || q == 7:
			return 0, false
		case r == 0:
			j := y + 1
			if q == 0 {
				j = 0
			}
			return corner(7*x + j)
		case q == 0:
			return corner(51 + x)
		case p == 0:
			return corner(58 + y)
		case p == 1:
			return corner(66 + y)
		case q == 1:
			return corner(71 + x)
		}
		return 0, false
	}
	i := 6*groups[0] + ix[bits[0]]
	if n == 2 {
		if aux != 0 || bits[0] == 7 || bits[1] == 7 {
			return 0, false
		}
		return ordered(i, 6*groups[1]+ix[bits[1]])
	}
	if bits[0] == 7 {
		if aux == 0 {
			return corner(77 + groups[0])
		}
		return 0, false
	}
	switch {
	case aux == 66 && i < 11:
		return corner(117 + i)
	case r == 1:
		switch aux {
		case 64:
			return ordered(i, 253)
		case 65:
			return ordered(i, 254)
		case 72:
			return ordered(i, 255)
		}
	case q == 0 && p != 7:
		return ordered(i, 240+x)
	case p == 0 && q != 7:
		return ordered(i, 247+y)
	case z == 0 && p == 2 && q != 7:
		return uint16(i) | uint16(6*groups[0]+y)<<8, true
	}
	return 0, false
}
