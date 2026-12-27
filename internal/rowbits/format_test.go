package rowbits

import (
	"math/big"
	"math/bits"
	"testing"
)

// Independently verify the 42-to-one count used for the byte lower bounds
// in ROWS23 §1. Each retained pair gets exactly one of each rank digit.
func TestPairDigits(t *testing.T) {
	for a := 0; a < 128; a++ {
		for b := a + 1; b < 128; b++ {
			v := 255 - a - b
			rho := v - 3*((171*v)>>9)
			var digits uint64
			for c := 0; c < 128; c++ {
				if c == a || c == b {
					continue
				}
				s := 0
				if c > a {
					s++
				}
				if c > b {
					s++
				}
				if (a+b+c)%3 != s {
					continue
				}
				z := (c - s) / 3
				if z >= 42 || digits&(1<<z) != 0 {
					t.Fatalf("pair (%d,%d) with omitted %d: bad digit %d", a, b, c, z)
				}
				digits |= 1 << z
				h := 3*z + rho
				if h >= a {
					h++
				}
				if h >= b {
					h++
				}
				if h != c {
					t.Fatalf("pair (%d,%d) digit %d: got %d want %d", a, b, z, h, c)
				}
			}
			if digits != 1<<42-1 {
				t.Fatalf("pair (%d,%d) has incomplete digits %042b", a, b, digits)
			}
		}
	}
}

// Check the public round trips on every possible row in each format.
// The raw four-row path, the group of three, and both members of a folded
// pair followed by an unpaired triple in the eight-row path are all exercised.
func TestAllRows(t *testing.T) {
	const pair = 8128
	const triple = 341376
	var pairs, triples int
	check := func(row [3]byte) {
		raw := [4][3]byte{row, {0, 1}, row, {0, 1}}
		group := [4][3]byte{row, {0, 64}, row, row}
		eight := [8][3]byte{row, {1, 2}, row, {1, 2}, {1, 2}, row, {1, 2}, {1, 2}}
		if row[2] == 0 {
			pairs++
			group = [4][3]byte{{3, 4, 5}, row, {3, 4, 5}, {3, 4, 5}}
		} else {
			triples++
		}
		b4, n := Encode4(raw)
		if back, used := Decode4(b4[:n]); n == 0 || used != n || back != raw {
			t.Fatalf("ordinary row %v: %x -> %v (%d/%d)", row, b4, back, used, n)
		}
		b4, n = Encode4(group)
		if back, used := Decode4(b4[:n]); n != 9 || used != n || back != group {
			t.Fatalf("three-digit row %v: %x -> %v (%d/%d)", row, b4, back, used, n)
		}
		b8, n := Encode8(eight)
		if back, used := Decode8(b8[:n]); n == 0 || used != n || back != eight {
			t.Fatalf("paired row %v: %x -> %v (%d/%d)", row, b8, back, used, n)
		}
	}
	for a := 0; a < 128; a++ {
		for b := a + 1; b < 128; b++ {
			check([3]byte{byte(a), byte(b), 0})
			for c := b + 1; c < 128; c++ {
				check([3]byte{byte(a), byte(b), byte(c)})
			}
		}
	}
	if pairs != pair || triples != triple || pairs+triples != 349504 {
		t.Fatalf("%d pairs, %d triples", pairs, triples)
	}
}

// Enumerate the entire raw code space, independently of makeArc. The
// minimum start in a shortest covering arc breaks ties for a given row.
func TestCanonicalArcs(t *testing.T) {
	n2, n3 := 0, 0
	for i := range 128 {
		for x := range 64 {
			p := arc{i, x, 0}
			if row, ok := p.row(false); ok {
				n2++
				if row[0] >= row[1] || row[1] >= 128 || row[2] != 0 {
					t.Fatalf("pair %v became %v", p, row)
				}
				if q, valid := makeArc(row); !valid || q != p {
					t.Fatalf("noncanonical pair %v -> %v -> %v", p, row, q)
				}
			}
			for y := range 64 {
				p := arc{i, x, y}
				row, ok := p.row(true)
				if !ok {
					continue
				}
				n3++
				if row[0] >= row[1] || row[1] >= row[2] || row[2] >= 128 {
					t.Fatalf("triple %v became %v", p, row)
				}
				if q, valid := makeArc(row); !valid || q != p {
					t.Fatalf("noncanonical triple %v -> %v -> %v", p, row, q)
				}
				for _, start := range row {
					span := 0
					for _, end := range row {
						span = max(span, (int(end)-int(start))&127)
					}
					length := x + y + 2
					if span < length || span == length && int(start) < i {
						t.Fatalf("shorter arc or better tie for %v, %v from %d", p, row, start)
					}
				}
			}
		}
	}
	if n2 != 8128 || n3 != 341376 {
		t.Fatalf("accepted %d pair codes and %d triple codes", n2, n3)
	}
}

// The reference transforms flip bits in the affected sub-squares. Check
// injectivity and all unused slots independently of the decoder thresholds.
func TestFoldImages(t *testing.T) {
	var m3 [3][32][32]bool
	var m11 [11][16][16]bool
	for x := range 64 {
		for y := range 64 {
			missing := 128 - (x + 1) - (y + 1)
			if max(x+1, y+1) > missing {
				continue
			}
			u, v := x, y
			if x&32 != 0 && y&32 != 0 {
				u, v = x^63, y^31
			}
			tag := u/32*2 + v/32
			p := arc{0, x, y}
			z := p.fold3()
			if z != tag || p.x != u || p.y != v || m3[tag][u%32][v%32] {
				t.Fatalf("three-state collision or wrong image at (%d,%d)", x, y)
			}
			m3[tag][u%32][v%32] = true

			u, v = x, y
			if x/16 == 3 && y/16 == 1 {
				u, v = x^15, y^31
			}
			if x/16 == 1 && y/16 == 3 {
				u, v = x^31, y^15
			}
			tag = u/16*3 + v/16
			if v/16 == 3 {
				tag = 10
			}
			p = arc{0, x, y}
			z = p.fold11()
			if z != tag || p.x != u || p.y != v || m11[tag][u%16][v%16] {
				t.Fatalf("eleven-state collision or wrong image at (%d,%d)", x, y)
			}
			m11[tag][u%16][v%16] = true
		}
	}
	// Start zero always wins a tie, so the legality test is independent of
	// all other fields in a block.
	for z := range m3 {
		for x := range 32 {
			for y := range 32 {
				p := arc{0, x, y}
				p.unfold3(z)
				if _, ok := p.row(true); ok != m3[z][x][y] {
					t.Fatalf("wrong three-state acceptance: z=%d low=(%d,%d) -> %v", z, x, y, p)
				}
			}
		}
	}
	for z := range m11 {
		for x := range 16 {
			for y := range 16 {
				p := arc{0, x, y}
				p.unfold11(z)
				if _, ok := p.row(true); ok != m11[z][x][y] {
					t.Fatalf("wrong eleven-state acceptance: z=%d low=(%d,%d) -> %v", z, x, y, p)
				}
			}
		}
	}
	for w := 0; w < 121; w++ {
		if (93*(w+1))>>10 != w/11 {
			t.Fatalf("base 11 shortcut failed at %d", w)
		}
	}
}

// With all low fields zero, every legal high digit describes a canonical
// row starting at column zero. Check the digit order, including unequal
// digits and every reserved value, directly on the input bytes.
func TestGroupedDigits(t *testing.T) {
	for code := range 32 {
		var src [9]byte
		src[0] = byte(code) // header 000, then three trits
		rows, n := Decode4(src[:])
		if code >= 27 {
			if n != 0 {
				t.Fatalf("accepted trit group %d", code)
			}
			continue
		}
		want := [4][3]byte{{0, 1}}
		for j, z := range [3]int{code / 9, code / 3 % 3, code % 3} {
			second := byte(1 + 32*(z/2))
			want[j+1] = [3]byte{0, second, second + 1 + byte(32*(z%2))}
		}
		if n != len(src) || rows != want {
			t.Fatalf("trit group %d: got %v want %v", code, rows, want)
		}
	}
	for code := range 128 {
		var src [19]byte
		src[0], src[1] = byte(code>>3), byte(code<<5) // 0000, then two base-11 digits
		rows, n := Decode8(src[:])
		if code >= 121 {
			if n != 0 {
				t.Fatalf("accepted base-11 group %d", code)
			}
			continue
		}
		for j, z := range [2]int{code / 11, code % 11} {
			x, y := z/3, z%3
			if z == 10 {
				x, y = 0, 3
			}
			want := [3]byte{0, byte(1 + 16*x), byte(2 + 16*(x+y))}
			if n != len(src) || rows[j] != want {
				t.Fatalf("base-11 group %d: row %d got %v want %v", code, j, rows[j], want)
			}
		}
	}
}

// Compare with numerical mask order by counting, without using binomial
// coefficients. Check the ranges of all header prefixes for overlap.
func TestHeaders(t *testing.T) {
	for _, size := range []int{4, 8} {
		var used [1024]bool
		var ordinal [9]int
		for m := 0; m < 1<<size; m++ {
			count := bits.OnesCount(uint(m))
			r := ordinal[count]
			ordinal[count]++
			header, width := 0, 0
			if size == 4 {
				switch count {
				case 0:
					header, width = 8, 4
				case 1:
					header, width = 20+r, 5
				case 2:
					header, width = 24+r, 5
				case 3:
					header, width = 3-r, 3
				case 4:
					header, width = 9, 4
				}
			} else {
				switch count {
				case 0:
					header, width = 92, 7
				case 3:
					header, width = 8+r, 7
				case 6:
					header, width = 64+27-r, 7
				case 7:
					header, width = 93*4+7-r, 9
				case 8:
					header, width = 0, 4
				default:
					header, width = 768+m, 10
				}
			}
			b, _ := pack(size, sample(m))
			top := int(b[0])<<8 | int(b[1])
			if top>>(16-width) != header {
				t.Fatalf("size %d mask %08b: top %016b, expected %b in %d bits", size, m, top, header, width)
			}
			for v := header << (10 - width); v < (header+1)<<(10-width); v++ {
				if used[v] {
					t.Fatalf("size %d: header collision at %010b", size, v)
				}
				used[v] = true
			}
		}
	}
}

// Evaluate the information bound and both Kraft sums with a common
// denominator of 256^19. No logarithms or rounded probabilities enter.
func TestByteBounds(t *testing.T) {
	pairs := new(big.Int).Binomial(128, 2)
	triples := new(big.Int).Binomial(128, 3)
	unit := new(big.Int).Lsh(big.NewInt(1), 8*19)
	for _, size := range []int{4, 8} {
		var actual, subset big.Int
		for k := 0; k <= size; k++ {
			count := new(big.Int).Binomial(int64(size), int64(k))
			for j := range size {
				if j < k {
					count.Mul(count, triples)
				} else {
					count.Mul(count, pairs)
				}
			}
			need := new(big.Int).Sub(count, big.NewInt(1)).BitLen()
			lower := (need + 7) / 8
			_, n := pack(size, sample((1<<k)-1))
			delta := 0
			if size == 8 && (k == 0 || k == 2) {
				delta = 1
			}
			if n != lower+delta {
				t.Fatalf("size %d, %d triples: %d B, lower bound %d B", size, k, n, lower)
			}
			actual.Add(&actual, new(big.Int).Lsh(count, uint(8*(19-n))))
			if size == 8 && (k == 0 || k == 2 || k == 3 || k == 6) {
				subset.Add(&subset, new(big.Int).Lsh(count, uint(8*(19-lower))))
			}
		}
		if actual.Cmp(unit) > 0 {
			t.Fatalf("size %d: Kraft sum exceeds one", size)
		}
		if size == 8 && subset.Cmp(new(big.Int).Lsh(unit, 1)) <= 0 {
			t.Fatal("four classes at their individual bounds should already exceed two")
		}
	}
}
