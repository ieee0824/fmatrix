//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe)

package indexpanel

import "testing"

// One bit on each end of each edge. Ends of a graph edge must agree,
// ends of a nonedge must differ. The diagonal is private to its vertex.
func (g *twinGraph) colors() (c [16][16]byte) {
	// Eight rotated Hamilton paths partition K16. Each internal visit
	// uses both colors. Each vertex is an endpoint exactly once.
	for shift := range 8 {
		at := shift
		color := byte(0)
		for k := 1; k <= 15; k++ {
			delta := (k + 1) / 2
			if k%2 != 0 {
				delta = -delta
			}
			next := (shift + delta) & 15
			c[at][next] = color
			if g[at][next] == 0 {
				color ^= 1
			}
			c[next][at] = color
			color ^= 1
			at = next
		}
		c[shift][shift] = 1
		c[at][at] = color
	}
	return c
}

// The hole is zero. Complement pairs of equal frequencies give every
// physical bit the same weight, including bits in different groups.
var balancedValues = [17]byte{1, 0, 2, 253, 4, 251, 8, 247, 16, 239, 32, 223, 64, 191, 128, 127, 254}

// Discard a point off every distinguished line, split each line into
// two colors and append one constant row of each color. Give the class
// losing the discarded point the same name in every column.
func (g *twinGraph) balanced(t *testing.T) []byte {
	c := g.colors()
	const px = 1
	var excluded uint16
	for a := range 16 {
		excluded |= 1 << planeProduct(a, px^a)
		count := byte(0)
		for b, d := range c[a] {
			if b != a && (d == c[b][a]) != (g[a][b] > 0) {
				t.Fatal("agreement", a, b)
			}
			count += d
		}
		if count != 8 {
			t.Fatal("split", a, count)
		}
	}
	py := 0
	for py < 16 && excluded>>py&1 != 0 {
		py++
	}
	if py >= 16 {
		t.Fatal("no private hole")
	}
	rows := make([]byte, 16*257)
	for a := range 16 {
		hole := py ^ planeProduct(a, px^a)
		k := a
		for x := range 16 {
			for y := range 16 {
				if x == px && y == py {
					continue
				}
				v := y ^ planeProduct(a, x^a)
				switch v {
				case 0:
					v = 16 * int(c[a][x^a])
				case hole:
					v = 1
				case 1:
					v = hole
				}
				rows[k] = balancedValues[v]
				k += 16
			}
		}
		rows[k] = balancedValues[0]
		rows[k+16] = balancedValues[16]
	}
	return rows
}

func (g *twinGraph) checkBalanced(t *testing.T) {
	t.Helper()
	rows := g.balanced(t)
	g.check(t, rows, 17, 0)
	// Every pair of base rows already differs on each two-group
	// projection. A base row cannot agree with an appended row in
	// three groups, so every triple has 257 distinct tuples.
	var seen twinSet
	for x := range 255 {
		z := 0
		for _, v := range rows[16*x : 16*x+16] {
			if v == 1 || v == 254 {
				z++
			}
		}
		if z > 2 {
			t.Fatal("concurrent lines", x, z)
		}
	}
	for i := range 16 {
		for j := i + 1; j < 16; j++ {
			if seen.fill(rows[:16*255], i, j) != 255 || rows[16*255+i] == rows[16*256+i] {
				t.Fatal("base", i, j)
			}
		}
		var h [256]int
		for x := range 257 {
			h[rows[16*x+i]]++
		}
		for b := range 8 {
			n := 0
			for _, v := range balancedValues {
				if v>>b&1 != 0 {
					n += h[v]
				}
			}
			if n != 121 {
				t.Fatal("column weight", i, b, n)
			}
		}
		for j, v := range balancedValues {
			want := 16
			if j == 1 {
				want = 15
			}
			if j == 0 || j == 16 {
				want = 9
			}
			if h[v] != want {
				t.Fatal("frequency", i, j, h[v], want)
			}
		}
	}
}

func TestTwinBalancedGraphs(t *testing.T) {
	// Vary ten edges while fixing the other 110 to two opposite values.
	// Also vary interactions outside that induced graph on a fixed seed.
	var state uint32 = 3971
	for mask := range 1 << 10 {
		var g twinGraph
		b := 0
		for j := 1; j < 5; j++ {
			for i := range j {
				g.connect(i, j, byte(mask>>b&1))
				b++
			}
		}
		g.checkBalanced(t)
		for _, value := range []byte{1, 2} {
			for j := 5; j < 16; j++ {
				for i := range j {
					bit := value
					if value == 2 {
						state = 1664525*state + 1013904223
						bit = byte(state >> 31)
					}
					g.connect(i, j, bit)
				}
			}
			g.checkBalanced(t)
		}
	}
}
