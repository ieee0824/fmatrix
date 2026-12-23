package cyclic

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Enumerate the image of *all* descriptors before testing all binary
// strings, so both acceptance and rejection are checked independently.
func TestDetectExhaustive(t *testing.T) {
	total, hit := 0, 0
	for k := 1; k <= 18; k++ {
		set := make([]bool, 1<<k)
		for a := range k {
			for b := range k {
				for u := 0; u <= k; u++ {
					code := 0
					for j := range k {
						if (a*j+b)%k < u {
							code |= 1 << j
						}
					}
					set[code] = true
				}
			}
		}
		values := make([]int32, k)
		for code, want := range set {
			for j := range k {
				values[j] = math.MinInt32
				if code>>j&1 != 0 {
					values[j] = math.MaxInt32
				}
			}
			x, ok := Detect(values)
			if ok != want {
				t.Fatal(k, code, x, ok, want)
			}
			total++
			if ok {
				hit++
				for j, v := range values {
					if got := value(x, j, k); got != v {
						t.Fatal(k, code, x, j, got, v)
					}
				}
			}
		}
	}
	t.Log(total, hit, total-hit)
}

func TestDetectStrided(t *testing.T) {
	rng := rand.New(rand.NewPCG(33977, 6103))
	nonunit := 0
	for trial := range 10000 {
		k, step := 2+rng.IntN(2047), 1+rng.IntN(5)
		src := Pulse{int32(rng.Uint32()), int32(rng.Uint32()), int32(rng.IntN(k + 1)), -8964, 8746}
		if gcd(residue(src.Step, uint32(k)), uint32(k)) > 1 {
			nonunit++
		}
		input := make([]int32, 1+(k-1)*step)
		for j := range k {
			input[j*step] = value(src, j, k)
		}
		x, ok := detect(input, k, step)
		if !ok {
			t.Fatal(trial, k, src, step)
		}
		for j := range k {
			if value(x, j, k) != input[j*step] {
				t.Fatal(k, src, x, j)
			}
		}
	}
	t.Log(nonunit)
	for _, v := range [][]int32{nil, {0, 1, 2}, {1, 1, 0, 0, 1, 1, -1}} {
		if _, ok := Detect(v); ok {
			t.Fatal(v)
		}
	}
	if a := testing.AllocsPerRun(100, func() { _, _ = Detect([]int32{1, 0, 1, 0, 1, 0}) }); a != 0 {
		t.Fatal(a)
	}
}
