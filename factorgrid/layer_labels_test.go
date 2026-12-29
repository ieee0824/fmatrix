package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func layerMasks(k, r int) []int {
	var masks []int
	for x := range 1 << k {
		if bits.OnesCount(uint(x)) == r {
			masks = append(masks, x)
		}
	}
	return masks
}

func plantedLayer(rng *rand.Rand, k, r int, q int64, mextra, nextra int) ([]int64, []int, []int) {
	masks := layerMasks(k, r)
	u := copyLabels(rng, len(masks), mextra)
	v := copyLabels(rng, len(masks), nextra)
	a := make([]int64, len(u)*len(v))
	for i, x := range u {
		for j, y := range v {
			z := int64((i%5 + 1) * (j%7 + 1))
			if i%3 == 1 {
				z = -z
			}
			if j%4 == 2 {
				z = -z
			}
			for range bits.OnesCount(uint(masks[x] &^ masks[y])) {
				z *= q
			}
			a[i*len(v)+j] = z
		}
	}
	return a, u, v
}

func TestLayerRecovery(t *testing.T) {
	rng := rand.New(rand.NewPCG(229, 3))
	count := 0
	for k := 2; k <= 11; k++ {
		for r := 1; r <= k/2; r++ {
			masks := layerMasks(k, r)
			for rep := range 4 {
				a, x, y := plantedLayer(rng, k, r, int64(2+rep), rep, 2*rep)
				v, _ := source(a, len(x), len(y))
				p, ok := v.pairMetric()
				if !ok {
					t.Fatal(k, r)
				}
				b, ok := layerShape(p)
				if !ok || b.k != k || b.r != r {
					t.Fatal(k, r, b)
				}
				rank, h, u, ok := p.identify(v, b)
				if !ok || h[u] != 1 || rank[0] != 0 {
					t.Fatal("rank", k, r)
				}
				for i, j := range x {
					code := masks[rank[p.row[i]]]
					if bits.OnesCount(uint(masks[j]&^masks[x[0]])) != h[p.row[i]] {
						t.Fatal("distance")
					}
					for col, z := range y {
						d := bits.OnesCount(uint(masks[j] &^ masks[z]))
						if d != bits.OnesCount(uint(code&^masks[rank[p.col[col]]])) {
							t.Fatal(k, r, i, col)
						}
					}
				}
				count++
			}
		}
	}
	t.Log("permuted layers", count)
}

func TestLayer120(t *testing.T) {
	for _, v := range []struct {
		k, r       int
		size, freq []int
	}{
		{120, 1, []int{120, 1}, []int{1, 119}},
		{16, 2, []int{120, 14, 1}, []int{1, 28, 91}},
		{10, 3, []int{120, 28, 6, 1}, []int{1, 21, 63, 35}},
	} {
		p := pairing{rr: make([]int, 120)}
		for i, a := range v.freq {
			for range a {
				p.count = append(p.count, v.size[i])
			}
		}
		b, ok := layerShape(p)
		if !ok || b.k != v.k || b.r != v.r {
			t.Fatal(b)
		}
		p.count[1] = 2
		if _, ok := layerShape(p); ok {
			t.Fatal("wrong frequencies")
		}
	}
}
