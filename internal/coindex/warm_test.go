package coindex

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestWarmWeights(t *testing.T) {
	for _, weights := range [][]uint32{weights32[:], weights64[:]} {
		b := len(weights)
		pow := func(x, e int) *big.Int {
			return new(big.Int).Exp(big.NewInt(int64(x)), big.NewInt(int64(e)), nil)
		}
		den := new(big.Int).Sub(pow(b+1, b), pow(b, b))
		total := uint64(0)
		for i, w := range weights {
			j := i + 1
			a := new(big.Int).Mul(pow(b+1, j), pow(b, b-j))
			a.Sub(a, pow(b, b))
			a.Lsh(a, 32)
			a.Add(a, den)
			a.Sub(a, big.NewInt(1))
			a.Div(a, den)
			total += uint64(w)
			if total != a.Uint64() || w == 0 {
				t.Fatal(b, j, w, total, a)
			}
		}
		if total != 1<<32 {
			t.Fatal(total)
		}
	}
}

func TestWarmHistory(t *testing.T) {
	rng := rand.New(rand.NewPCG(1452, 345))
	for _, b := range []int{32, 64} {
		for _, m := range []int{1, 73, 4093, int(^uint(0) >> 1)} {
			var f fence
			var all []int
			weights := weights32[:]
			if b == 64 {
				weights = weights64[:]
			}
			lastMean := 0
			for i := range 5 * b {
				v := rng.IntN(m) + 1
				if i >= 4*b {
					v = m
				}
				f.observe(v, b)
				all = append(all, v)
				slices.Sort(all)
				sum := big.NewInt(0)
				for j := range b {
					want := 0
					if j < len(all) {
						want = all[len(all)-1-j]
					}
					if f.ends[b-1-j] != want {
						t.Fatal(b, i, j, want, f)
					}
					sum.Add(sum, new(big.Int).Mul(big.NewInt(int64(want)), big.NewInt(int64(weights[j]))))
				}
				sum.Add(sum, big.NewInt(0xffffffff))
				sum.Rsh(sum, 32)
				p := f.mean(b)
				if p != int(sum.Int64()) || p < lastMean || p < f.ends[0] || p > f.ends[b-1] {
					t.Fatal(b, i, p, lastMean, sum)
				}
				lastMean = p
			}
			if lastMean != m || f.ends[0] != m {
				t.Fatal(b, m, lastMean)
			}
		}
	}
}

func TestWarmExtendsFromAnyPrefix(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 1349))
	for n := 3; n <= 16; n++ {
		m := 385
		rows := make([]byte, n*m)
		for i := range rows {
			rows[i] = byte(rng.IntN(30))
			if i >= n && rng.IntN(2) == 0 {
				rows[i] = rows[i-n]
			}
		}
		var full witnessSearch
		full.start(rows, n, 16, Operations)
		full.small()
		full.buildParents(ParentTwo)
		var p warmSearch
		p.start(rows, n, 16, Operations)
		p.small()
		for j := 0; j <= m; j++ {
			p.extend(j)
			p.extend(j)
			if p.extensions != j || !slices.Equal(p.parents, full.parents[:j]) {
				t.Fatal(n, j, p.extensions)
			}
		}
		if p.candidates != full.candidates {
			t.Fatal(n, p.candidates, full.candidates)
		}
	}
}

func TestWarmDirectSequence(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 871))
	for pass := range 24 {
		n := 1 + pass%12
		m := []int{1, 256, 257, 813, 1844, 1175}[pass%6]
		rows := make([]byte, n*m)
		for i := range rows {
			if i >= n && rng.IntN(3) == 0 {
				rows[i] = rows[i-n]
			} else {
				rows[i] = byte(rng.IntN(2 + pass%10))
			}
		}
		obj := Operations
		if pass%2 == 0 {
			obj = Storage
		}
		ref, st, ok := SolveParents(rows, n, obj, ParentTwo)
		if !ok {
			t.Fatal(pass)
		}
		for mode := WarmPlain; mode <= WarmMean64; mode++ {
			p, z, ok := SolveWarm(rows, n, obj, mode)
			if !ok || ref != p || st.FrontierStats != z.FrontierStats || z.Hashed < st.Hashed || z.Hashed > st.RawRows || z.Candidates > st.Candidates {
				t.Fatal(pass, mode, st, z)
			}
			if mode == WarmPlain && (z.Hashed != st.RawRows || z.Built != 0) {
				t.Fatal(pass, z)
			}
			if mode == WarmTwo && z.ParentStats != st {
				t.Fatal(pass, z, st)
			}
			if mode >= WarmAll32 && (st.Queries <= 1 || n < 3) && z.Built != 0 {
				t.Fatal(pass, z)
			}
		}
	}
	for _, v := range []struct {
		a    []byte
		n    int
		mode WarmRule
	}{{nil, 8, WarmPlain}, {[]byte{1, 2}, 3, WarmMean32}, {[]byte{1}, 1, WarmMean64 + 1}} {
		if _, _, ok := SolveWarm(v.a, v.n, Operations, v.mode); ok {
			t.Fatal(v)
		}
	}
}
