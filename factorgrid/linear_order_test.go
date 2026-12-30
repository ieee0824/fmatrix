package factorgrid

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLinearOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(301, 303))
	for i := 0; i < 300; i++ {
		values := make([]uint64, i)
		want := make([]int, i)
		mask := []uint64{0, 1, 1 << 63, ^uint64(0), 1<<56 | 7, 0xff33aa10ff55}[i%6]
		for j := range values {
			values[j] = (rng.Uint64() & mask) | 0x8100
			want[j] = j
		}
		a := linearOrder(i, func(j int) uint64 { return values[j] })
		slices.SortStableFunc(want, func(i, j int) int { return cmp.Compare(values[i], values[j]) })
		if !slices.Equal(a, want) {
			t.Fatal(i, a, want)
		}
	}
}
func TestLinearPool(t *testing.T) {
	b := linearBuilder{inputs: 2, limit: 200}
	y := make([]wire, 120)
	for i := range y {
		y[i] = b.scale(wire(1+i%2), []int64{-1 << 63, -5, 3}[i%3])
	}
	p, ok := b.finish(y)
	if !ok || p.stats(false).Coefficients != 3 || p.mult != 120 {
		t.Fatal(ok, p)
	}
	x, out := []int64{1, 4}, make([]int64, len(y))
	if err := p.apply(out, x, 1, make([]int64, p.work), false); err != nil {
		t.Fatal(err)
	}
	for i, v := range out {
		if v != x[i%2]*[]int64{-1 << 63, -5, 3}[i%3] {
			t.Fatal(i, v)
		}
	}
}
