//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkRuns(t *testing.T, p *SubsetTables, cols []byte) {
	t.Helper()
	saved := slices.Clone(p.data)
	compact, full := p.Runs(false), p.Runs(true)
	if !slices.Equal(compact.base.data, full.base.data) || full.Bytes() != p.Bytes() || full.WorkLen4() != p.WorkLen4() {
		t.Fatal("different order or size")
	}
	if !slices.Equal(saved, p.data) || compact.Bytes()+4*compact.WorkLen4() > p.Bytes()+4*p.WorkLen4() {
		t.Fatal("original changed or memory increase")
	}
	for i := range p.parts {
		if len(compact.parts[i].cmd) != 0 {
			compact.parts[i].enumerate(func(at int, r uint16) {
				if r != full.base.parts[i].recipes[at] {
					t.Fatal("mismatch", i, at)
				}
			})
		}
		a, b := slices.Clone(p.parts[i].recipes), slices.Clone(full.base.parts[i].recipes)
		slices.Sort(a)
		slices.Sort(b)
		if !slices.Equal(a, b) {
			t.Fatal("mask lost", i)
		}
	}
	checkSubsetProduct(t, compact, cols, p.k, p.degree)
	checkSubsetProduct(t, full, cols, p.k, p.degree)
}

func TestSubsetRuns(t *testing.T) {
	for _, n := range []int{32, 36, 40} {
		cols := templateColumns(4103, n, false, true)
		for _, o := range []TransferOptions{{MaxRewrites: 1024}, {NoMove: true, MaxRewrites: 1024}, {UsedOnly: true, MaxRewrites: 1024}} {
			p, ok := TryTransferSubsets(cols, 4103, 256, o)
			if !ok {
				t.Fatal(n, o)
			}
			checkRuns(t, p, cols)
			if !o.UsedOnly && !o.NoMove {
				q := p.Runs(false)
				t.Log(n, p.Bytes(), q.Bytes(), p.WorkLen4(), q.WorkLen4(), len(q.parts[0].cmd), len(q.parts[1].cmd), len(q.parts[2].cmd))
				if q.Bytes() >= p.Bytes() {
					t.Fatal("no active run", n)
				}
			}
		}
	}
	for _, n := range []int{7, 8, 15, 16, 22, 27, 32, 36, 40, 43} {
		for _, m := range []int{271, 8195} {
			d := max(1, n/2)
			cols := observedFixture(n, d, m)
			p, err := PackObservedSubsets(cols, m, 256, d)
			if err != nil {
				t.Fatal(n, m, err)
			}
			checkRuns(t, p, cols)
		}
	}
}

func TestSubsetRunOrderOptimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 901))
	for n := 1; n <= 8; n++ {
		for trial := 0; trial < 3; trial++ {
			types := make([]neighbors, n)
			for i := range types {
				types[i] = neighbors{rng.Uint64(), rng.Uint64()}
			}
			order := orderNeighbors(types)
			used := 0
			value := 0
			previous := neighbors{}
			for _, j := range order {
				used |= 1 << j
				value += previous.distance(types[j])
				previous = types[j]
			}
			value += previous.distance(neighbors{})
			if used != 1<<n-1 {
				t.Fatal("permutation")
			}
			var visit func(neighbors, int, int)
			visit = func(last neighbors, mask, total int) {
				if mask == 0 && total+last.distance(neighbors{}) < value {
					t.Fatal("shorter tour")
				}
				for j, x := range types {
					if mask>>j&1 != 0 {
						visit(x, mask^(1<<j), total+last.distance(x))
					}
				}
			}
			visit(neighbors{}, used, 0)
		}
	}
}
