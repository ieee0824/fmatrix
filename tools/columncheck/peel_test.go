package main

import (
	"math/big"
	"testing"
)

// Compare the balanced integer product to exhaustive compositions.
func TestPeelBox(t *testing.T) {
	for m := 1; m <= 5; m++ {
		for _, f := range [][2]int{{1, 0}, {2, 1}, {12, 1}} {
			c, u := f[0], f[1]
			var visit func(int, int, int64)
			for s := 0; s <= 20; s++ {
				var best int64
				visit = func(n, r int, v int64) {
					if r == 1 {
						best = max(best, v*int64(n*c+u))
						return
					}
					for i := range n + 1 {
						visit(n-i, r-1, v*int64(i*c+u))
					}
				}
				visit(s, m, 1)
				if maxBox(num(s), m, num(c), num(u)).Cmp(big.NewInt(best)) != 0 {
					t.Fatal(s, m, c, u, best)
				}
				if best > 1 && totalBudget(big.NewInt(best), m, num(c), num(u)).Cmp(num(s)) != 0 {
					t.Fatal("threshold", s, m, c, u, best)
				}
			}
		}
	}
}

func TestPeelBounds(t *testing.T) {
	improved, stronger, depth, tests := 0, 0, 0, 0
	for _, k := range peelLengths {
		for _, v := range peelGrid {
			n, m := v[0], v[1]
			b := peel(k, n, m)
			p := compileDigits(k, n, m, false)
			total := num(0)
			for _, row := range p.matrix {
				for _, x := range row {
					total.Add(total, new(big.Int).Abs(x))
				}
			}
			limit := maxFromSum(b.combined, m)
			if p.lower().Cmp(maxFromSum(b.counting, m)) != 0 || limit.Cmp(p.cost()) > 0 ||
				total.Cmp(b.combined) < 0 || limit.Cmp(p.lower()) < 0 {
				t.Fatal(k, n, m, b.combined, p.cost(), p.lower())
			}
			tests++
			if limit.Cmp(p.lower()) > 0 {
				improved++
			}
			if limit.Cmp(lplus(p.lower(), num(1))) > 0 {
				stronger++
			}
			depth = max(depth, b.layers)
		}
	}
	if improved <= 0 || stronger <= 0 || depth != 2 {
		t.Fatal(improved, stronger, depth)
	}
	t.Log("grid", tests, "above counting", improved, "above by at least two", stronger, "max peel depth", depth)
}

// At a square width the short chain and two long digits meet
// this bound exactly. The counting bound alone also suffices there.
func TestPeelSquare(t *testing.T) {
	for g := 3; g <= 89; g += 2 {
		k := (g*g - 1) / 2
		p := compileDigits(k, 5, 2, false)
		b := peel(k, 5, 2)
		want := num(g*g*g + g + 1)
		if p.cost().Cmp(want) != 0 || maxFromSum(b.combined, 2).Cmp(want) != 0 {
			t.Fatal(g, p.cost(), b.combined)
		}
	}
	for _, v := range [][4]int{{331, 8, 3, 50489}, {512, 5, 2, 32850}, {1024, 5, 2, 92797}, {1024, 7, 3, 26039}} {
		k, n, m, low := v[0], v[1], v[2], v[3]
		if maxFromSum(peel(k, n, m).combined, m).Cmp(num(low)) != 0 {
			t.Fatal(v)
		}
	}
}
