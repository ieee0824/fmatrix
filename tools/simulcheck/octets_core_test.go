package main

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestOctetsCoefficients(t *testing.T) {
	// Regenerate the complete 3 by 8 map from its factors.
	l := [3][3]int{{76, -8, 0}, {1, 76, 0}, {0, 1, 76}}
	d := [3][3]int{{663, 70, 0}, {-9, 663, 0}, {0, -9, 663}}
	p := [3][2]int{{1, -21}, {0, -9}, {0, 0}}
	m := [3]int{1, -76, 5784}
	var sum [8]int
	for i, row := range octetRows {
		weight := 0
		for j, v := range row {
			weight += max(v, -v)
			sum[j] += m[i] * v
			want := 0
			switch {
			case j < 3:
				want = l[i][j]
			case j < 6:
				for h := range 3 {
					want += l[i][h] * d[h][j-3]
				}
			default:
				want = p[i][j-6]
			}
			if v != want {
				t.Fatal(i, j, v, want)
			}
		}
		if weight != [3]int{50582, 50565, 50495}[i] || 331*weight >= 1<<24 {
			t.Fatal(i, weight)
		}
	}
	if sum != [8]int{0, 0, 439584, 0, -9 * 439584, 663 * 439584, 1, 663} {
		t.Fatal(sum)
	}
	// At 332 even the relaxed odd-sum allowance gives too few observations.
	pow := func(v, p int64) *big.Int { return new(big.Int).Exp(big.NewInt(v), big.NewInt(p), nil) }
	want := pow(665, 8)
	for _, tt := range []struct {
		cost     int64
		feasible bool
	}{{((1 << 24) - 1) / 331, false}, {50740, false}, {50741, true}} {
		if (pow(664*tt.cost+1, 3).Cmp(want) >= 0) != tt.feasible {
			t.Fatal(tt)
		}
	}
}

func octetExamples(count int, visit func([8]int)) {
	rng := rand.New(rand.NewPCG(37908, 7784))
	edge := [...]int{-331, -330, -329, -327, -321, -1, 0, 1, 321, 327, 329, 330, 331}
	for i := range count {
		var x [8]int
		u := i
		for j := range x {
			switch {
			case i < 6561:
				x[j] = 331 * (u%3 - 1)
				u /= 3
			case i < count/2:
				x[j] = edge[rng.IntN(len(edge))]
			case i < 3*count/4:
				x[j] = rng.IntN(663) - 331
			default:
				x[j] = rng.IntN(121) - 60
			}
		}
		visit(x)
	}
}

func TestOctetsDecoder(t *testing.T) {
	pass, other := 0, 0
	octetExamples(240000, func(x [8]int) {
		z := octetEncode(x)
		for _, v := range z {
			if max(v, -v) > 16742642 {
				t.Fatal(x, z)
			}
		}
		if got := octetExact(z); got != x {
			t.Fatal(x, z, got)
		}
		if got, ok := octetSmall(z); ok {
			pass++
			if got != x {
				t.Fatal(x, z, got)
			}
		} else {
			other++
		}
	})
	if min(pass, other) == 0 {
		t.Fatal(pass, other)
	}
}
