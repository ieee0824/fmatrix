package indexpanel

import (
	"math/rand"
	"testing"
)

func TestShiftPredecessors(t *testing.T) {
	n := 65535
	values := make([]shiftPrice, n+1)
	v := shiftMinima{leaf: make([]uint64, 1+n/64)}
	r := rand.New(rand.NewSource(20261227))
	for i := n; i >= 0; i-- {
		values[i] = shiftPrice{-i, r.Intn(200)}
		// Both maximally long monotone stacks and many empty blocks.
		if i < 49152 {
			values[i] = shiftPrice{r.Intn(70), r.Intn(300)}
		}
		v.push(values, i)
		if i%193 == 0 || i == 0 {
			best := i
			for j := i; j <= n; j++ {
				if !shiftEndScore(values, best).less(shiftEndScore(values, j)) {
					best = j
				}
				if got := v.end(j); got != best {
					t.Fatalf("start=%d end=%d got=%d want=%d", i, j, got, best)
				}
			}
		}
	}
}

// Compare the two objectives against all endpoint choices. Prefix
// costs are computed by explicit column comparisons rather than by the
// Z algorithm. Count allows both periods, signs, and directions.
func checkShiftAlternating(t *testing.T, x []shiftMask) {
	t.Helper()
	n := len(x)
	price := make([]shiftPrice, n+1)
	count := make([]int, n+1)
	for i := n - 1; i >= 0; i-- {
		price[i] = shiftLiteralPrice(x[i]).plus(price[i+1])
		count[i] = 1 + count[i+1]
		for p := 0; p < i; p++ {
			for f := 0; f < 4; f++ {
				for step := 1; step <= 2; step++ {
					maxLen := checkShiftPrefix(x, i, p, step, f, n)
					for length := step + 1; length <= maxLen; length++ {
						count[i] = min(count[i], 1+count[i+length])
						if p != 0 || f != 0 {
							continue
						}
						c := shiftPrice{size: 5 + step, adds: length}
						for j := 0; j < step; j++ {
							q := min(shiftWeight(x[i+j]), shiftWeight(shiftXor(x[i+j], x[j])))
							c.size += q
							c.adds += q
						}
						z := c.plus(price[i+length])
						if z.less(price[i]) {
							price[i] = z
						}
					}
				}
			}
		}
	}
	a, _ := shiftParse(x, TranslateCount)
	used := 0
	for i := 0; i < n; i += int(a[i].length) {
		used++
	}
	_, b := shiftParse(x, TranslatePrefix)
	if b != price[0] || used != count[0] {
		t.Fatalf("rows=%v got (%d,%v), want (%d,%v)", x, used, b, count[0], price[0])
	}
}

func TestShiftGreedyTrap(t *testing.T) {
	// a b c ap bp cp d ap. Greedy chooses the +p copy of a,b,c
	// at row 3, then two literals. Cutting one row earlier permits
	// a reversed copy of c,b,a with alternating corrections.
	x := []shiftMask{{1}, {2}, {4}, {9}, {10}, {12}, {16}, {9}}
	checkShiftAlternating(t, x)
	s := checkShiftResult(t, x, 5)
	if s[TranslateCount].Records != 5 || s[TranslateCount].Pairs != 1 || s[TranslateSigned].Records != 6 {
		t.Fatal(s)
	}
}

func TestShiftBeyondLongest(t *testing.T) {
	// The longest reference at F0 is +M from S0. The shorter
	// reference from P0 adds a single column. Window candidates
	// must strictly improve on shortening the longest source alone.
	base := shiftAdversary(1)
	p, q := uint64(1<<15), uint64(1<<16)
	m := p | 7<<17
	x := []shiftMask{base[0], base[1], base[2], {base[2][0] | m | q}, {(base[5][0] &^ q) | m | q},
		{base[0][0] | (m &^ p)}, {base[1][0] | (m &^ p)}}
	for i := 6; i < 10; i++ {
		x = append(x, shiftMask{base[i][0] | m})
	}
	checkShiftMatches(t, x)
	checkShiftOptimal(t, x)
	checkShiftAlternating(t, x)
	checkShiftResult(t, x, 20)
	_, a := shiftParse(x, TranslateSigned)
	_, b := shiftParse(x, TranslateDelta)
	_, c := shiftParse(x, TranslateWindow)
	if !(c.size < b.size && b.size < a.size && c.adds < b.adds && b.adds < a.adds) {
		t.Fatalf("greedy=%v shortened=%v window=%v", a, b, c)
	}
}
