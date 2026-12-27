package coindex

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRingPascal(t *testing.T) {
	var row [MaxGroups + 1]int
	row[0] = 1
	p := 0
	for n := 0; n <= MaxGroups; n++ {
		for k := n; k > 0; k-- {
			row[k] += row[k-1]
		}
		for k, want := range row {
			if ringChoose(n, k) != want {
				t.Fatal("coefficient", n, k, ringChoose(n, k), want)
			}
			if k <= n/2 {
				if int(ringPascal[p]) != want {
					t.Fatal("packed row", n, k, p)
				}
				p++
			}
		}
	}
	if p != len(ringPascal) {
		t.Fatal("table size", p, len(ringPascal))
	}
}

// Enumerate masks independently of the fixed-size subset iterator and
// rank formula. Visit all possible edges, even those forbidden by Costs.
func TestRingLayout(t *testing.T) {
	for n := 1; n <= MaxGroups; n++ {
		var s ringSolver
		s.prepare(uint16(1<<n - 1))
		var owner [ringWords]int
		written := make(map[uint16]int)
		var singles, pairs [MaxGroups + 1]int
		for k := 0; k <= n; k++ {
			m := (n + k) / 2
			var layer []uint16
			for p := 1<<m - 1; p >= 0; p-- {
				if bits.OnesCount(uint(p)) == k {
					layer = append(layer, uint16(p))
				}
			}
			if k == 8 {
				slices.SortStableFunc(layer, func(a, b uint16) int {
					noTop := func(x uint16) int { return int(x) ^ (1 << (bits.Len16(x) - 1)) }
					return noTop(b) - noTop(a)
				})
			}
			if k == traceLayer {
				clear(owner[traceBase:])
				if len(layer) > 4*(ringWords-traceBase) {
					t.Fatal("trace capacity", n, len(layer))
				}
			}
			mask := uint16(1<<k-1) << (m - k)
			for p, want := range layer {
				rank := len(layer) - 1 - p
				if mask != want || ringRank(mask, m, k) != rank {
					t.Fatal("order", n, k, p, mask, want, rank)
				}
				read := func(child uint16) {
					h := bits.OnesCount16(child)
					pos := s.slot(h, ringRank(child, (n+h)/2, h))
					if owner[pos] != int(child)+1 {
						t.Fatal("overwritten", n, k, mask, child, pos, owner[pos]-1)
					}
					distance := len(written) - written[child]
					if h == k-1 {
						singles[k] = max(singles[k], distance)
					} else {
						pairs[k] = max(pairs[k], distance)
					}
				}
				if mask != 0 {
					rest := mask ^ (1 << (bits.Len16(mask) - 1))
					read(rest)
					for b := rest; b != 0; b &= b - 1 {
						read(rest ^ (b & -b))
					}
				}
				pos := s.slot(k, rank)
				if pos >= ringWidth(k) {
					t.Fatal("write out of ring", n, k, pos)
				}
				owner[pos] = int(mask) + 1
				written[mask] = len(written)
				mask = ringNext(mask, m, k)
			}
			if mask != 0 || max(singles[k], pairs[k]) > ringWidth(k) {
				t.Fatal("span", n, k, mask, singles[k], pairs[k])
			}
		}
		for mask := range written {
			k := bits.OnesCount16(mask)
			if n >= traceLayer && k < traceLayer-1 {
				continue
			}
			if owner[s.slot(k, ringRank(mask, (n+k)/2, k))] != int(mask)+1 {
				t.Fatal("traceback", n, mask)
			}
		}
		if n == 16 {
			wantSingle := [17]int{0, 8, 36, 84, 210, 252, 462, 330, 495, 284, 286, 78, 91, 14, 15, 1, 1}
			wantPair := [17]int{0, 0, 44, 121, 296, 467, 724, 815, 833, 833, 726, 509, 367, 170, 106, 29, 16}
			if singles != wantSingle || pairs != wantPair || len(written) != 2584 {
				t.Fatal("16-group spans", singles, pairs, len(written))
			}
		}
	}
}

func TestRingTraceLayer(t *testing.T) {
	rng := rand.New(rand.NewPCG(833, 286))
	var c Costs
	for i := range MaxGroups {
		for j := i; j < MaxGroups; j++ {
			c[i][j] = uint16(1 + rng.IntN(256))
		}
	}
	s := ringSolver{c: &c, price: 64}
	s.prepare(0xffff)
	s.fill()
	ref := solver{c: &c, n: 16, price: s.price}
	ref.prepare()
	nSeen := 0
	for mask := 0; mask < 1<<13; mask++ {
		if bits.OnesCount(uint(mask)) != traceLayer {
			continue
		}
		rank := ringRank(uint16(mask), 13, traceLayer)
		local := s.buf[traceBase+rank/4] >> (4 * (rank % 4)) & 15
		_, j := ref.best(bits.Reverse16(uint16(mask)))
		if int(s.id[local]) != j {
			t.Fatal("trace choice", mask, rank, s.id[local], j)
		}
		nSeen++
	}
	if nSeen != 286 {
		t.Fatal("trace count", nSeen)
	}
}

func TestSolveRing(t *testing.T) {
	checkBoth := func(c *Costs, n, price int) {
		t.Helper()
		want, valid := Solve(c, n, price)
		if got, ok := SolveRing(c, n, price); ok != valid || got != want {
			t.Fatal(n, price, "got", got, ok, "want", want, valid)
		}
	}
	rng := rand.New(rand.NewPCG(833, 761))
	for n := 1; n <= MaxGroups; n++ {
		for trial := range 8 {
			var c Costs
			for i := range n {
				c[i][i] = 256
				if trial == 2 {
					c[i][i] = 128
				} else if trial >= 3 {
					c[i][i] = uint16(1 + rng.IntN(256))
				}
				for j := i + 1; j < n; j++ {
					switch trial {
					case 0: // no pair
					case 1, 2: // among pairs, or among all partitions at price 0
						c[i][j] = 256
					default:
						c[i][j] = uint16(rng.IntN(257 + 40*(trial-3)))
					}
				}
			}
			for _, price := range []int{0, 1, 64, 512, MinGroups} {
				checkBoth(&c, n, price)
			}
		}
	}
	var c Costs
	checkBoth(nil, 1, 0)
	checkBoth(&c, 1, 0)
	c[0][0] = 257
	checkBoth(&c, 1, 0)
	c[0][0] = 1
	for _, arg := range [][2]int{{0, 0}, {17, 0}, {1, -1}, {1, MinGroups + 1}} {
		checkBoth(&c, arg[0], arg[1])
	}
}
