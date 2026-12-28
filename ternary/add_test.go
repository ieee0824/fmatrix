package ternary

import "testing"

func TestVectorAddPanels(t *testing.T) {
	const rows = 17
	const m = 3*rows + 1
	for _, k := range []int{128, 256, 384, 385, 391, 511, 512, 1024} {
		a := values(m*k, true, uint64(k))
		for i := range m {
			row := a[i*k : (i+1)*k]
			switch i / rows {
			case 0:
				clear(row)
			case 1:
				clear(row[:128])
			case 2:
				if k >= 256 {
					clear(row[128:256])
				}
			case 3:
				for j := range row {
					row[j] = -1
				}
			}
		}
		for _, emptyTail := range []bool{false, true} {
			if emptyTail && k%128 != 0 {
				for i := range m {
					clear(a[(i+1)*k-k%128 : (i+1)*k])
				}
			}
			base, err := Pack(a, m, k, Options{Strategy: Vector, Rows: rows})
			if err != nil {
				t.Fatal(err)
			}
			p, err := Pack(a, m, k, Options{Strategy: VectorAdd, Rows: rows})
			if err != nil {
				t.Fatal(err)
			}
			if p.Bytes() != base.Bytes() || p.Tiles() != base.Tiles() {
				t.Fatal("payload changed")
			}
			for i := range p.Tiles() {
				x, _ := p.Tile(i)
				y, _ := base.Tile(i)
				if x != y {
					t.Fatal(i, x, y)
				}
			}
			for _, n := range []int{1, 2, 3, 4, 5, 6, 8, 9} {
				s, e := p.Sizes(n)
				if e != nil {
					t.Fatal(e)
				}
				r, _ := base.Sizes(n)
				switch {
				case n != 2:
					if s != r {
						t.Fatal("other width changed", n, s, r)
					}
				case k%128 == 0 || emptyTail:
					if s != (Sizes{}) {
						t.Fatal("unexpected staging", k, s)
					}
				default:
					if s.Output != 2*rows {
						t.Fatal("tail scratch", k, s)
					}
				}
				product(t, p, a, n)
			}
		}
	}
}
