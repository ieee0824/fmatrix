package indexpanel

import (
	"math/rand/v2"
	"testing"
)

// Independent 2-state dynamic program. In each column choose the sum
// of the covering prefix signs, and pay for change and residual.
func turnCosts(a []int8) (int, int) {
	u, v := 0, 1
	regular := 0
	for i := len(a) - 1; i >= 0; i-- {
		b := int(a[i])
		u, v = min(u, v+1)+b, min(u+1, v)+1-b
		if b == 1 && (i == len(a)-1 || a[i+1] == 0 || (i > 0 && a[i-1] == 0)) {
			regular++
		}
	}
	return min(u, v), regular
}

func TestTurns(t *testing.T) {
	rng := rand.New(rand.NewPCG(65535, 93))
	for k := 1; k <= 128; k++ {
		m := 1 << k
		if k > 13 {
			m = 90
		}
		a := make([]int8, m*k)
		b := make([]int8, 4*k)
		for i := range b {
			b[i] = [...]int8{-128, 127, int8(i), int8(rng.Uint32())}[i%4]
		}
		var exp [4]int
		for i := range m {
			row := a[i*k : (i+1)*k]
			comp := make([]int8, k)
			for j := range row {
				switch {
				case k <= 13:
					row[j] = int8(i>>j) & 1
				case i <= 1:
					row[j] = int8(i)
				case i < 6:
					row[j] = int8(j+i) & 1
					if i >= 4 && j == 30 {
						row[j] ^= 1
					}
				case i < 10:
					if j/32 == i-6 {
						row[j] = 1
					}
				default:
					row[j] = int8(rng.IntN(2))
				}
				comp[j] = row[j] ^ 1
			}
			f, c := turnCosts(row)
			q, d := turnCosts(comp)
			h := min(c, d)
			if h*2 > 3*min(f, q) || f > c || f > (k+1)/2 || h > k/2 {
				t.Fatalf("k=%d row=%v", k, row)
			}
			exp[TurnSigned] += 2 + f
			exp[TurnOrder] += 1 + f
			exp[TurnPlain] += 1 + c
			exp[TurnFlip] += 1 + h
		}
		want := reference(a, b, m, k)
		for mode := TurnSigned; mode <= TurnFlip; mode++ {
			p, e := PackTurns(a, m, k, mode)
			if e != nil || p.Bytes() != exp[mode] {
				t.Fatalf("k=%d mode=%d size want=%d err=%v", k, mode, exp[mode], e)
			}
			check(t, p, b, want)
		}
	}
}

func TestTurnsReject(t *testing.T) {
	a := make([]int8, 128)
	for _, v := range [][3]int{{1, 0, 0}, {0, 128, 0}, {1, 129, 1}, {1, 128, 4}, {2, 128, 0}, {-1, 1, 0}} {
		if _, e := PackTurns(a, v[0], v[1], TurnMode(v[2])); e == nil {
			t.Fatal(v)
		}
	}
	for k := 1; k <= 128; k++ {
		for mode := TurnSigned; mode <= TurnFlip; mode++ {
			a[k-1] = -1
			if _, e := PackTurns(a[:k], 1, k, mode); e == nil {
				t.Fatal(k, mode)
			}
			a[k-1] = 0
		}
	}
}
