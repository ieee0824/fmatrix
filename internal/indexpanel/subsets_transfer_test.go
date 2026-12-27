//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func templateRow(rng *rand.Rand, n int, grid bool) uint64 {
	var mask uint64
	if grid {
		for _, side := range []int{4, 6, 6} {
			for {
				layer := uint64(0)
				for i, j := range rng.Perm(side) {
					layer |= 1 << (6*i + j)
				}
				if layer&mask == 0 {
					mask |= layer
					break
				}
			}
		}
		return mask
	}
	width := transferPattern(n).width
	for i := range n / width {
		d := 2
		if width == 6 && i < 4 {
			d = 3
		}
		for _, x := range rng.Perm(width)[:d] {
			mask |= 1 << (i*width + x)
		}
	}
	return mask
}

func templateColumns(m, n int, grid, dirty bool) []byte {
	rng := rand.New(rand.NewPCG(uint64(m), uint64(n)))
	image := rng.Perm(256)[:n]
	cols := make([]byte, 0, m*16)
	for i := range m {
		x := templateRow(rng, n, grid)
		if dirty && i%12 == 0 {
			x = 0
			for _, j := range rng.Perm(n)[:16] {
				x |= 1 << j
			}
		}
		for ; x != 0; x &= x - 1 {
			cols = append(cols, byte(image[bits.TrailingZeros64(x)]))
		}
		slices.Sort(cols[16*i:])
	}
	return cols
}

func TestTransferTables(t *testing.T) {
	for _, tc := range []struct {
		n, q    int
		entries [3]int
	}{{32, 30, [3]int{764, 800, 800}}, {36, 32, [3]int{970, 1960, 1960}}, {40, 36, [3]int{3700, 3700, 4000}}} {
		n := tc.n
		for _, grid := range []bool{false, true} {
			if grid && n != 36 {
				continue
			}
			const m = 4099
			cols := templateColumns(m, n, grid, false)
			live, index, _ := activeMap(cols, m, 256, 16, 40)
			_, route := detectSubsetGroups(projectionInput{m: m, k: 256, d: 16, cols: cols}, live, &index)
			if grid && route != "grid" || !grid && route != "equal" {
				t.Fatalf("route %d %v: %q", n, grid, route)
			}
			p, ok := TryTransferSubsets(cols, m, 256, TransferOptions{})
			if !ok || p.Rewrites() != 0 || p.Entries() != tc.entries || p.Width() != tc.q {
				t.Fatal("template", n, grid, ok)
			}
			checkSubsetProduct(t, p, cols, 256, 16)
			grouped, ok := TryGroupedSubsets(cols, m, 256)
			if !ok {
				t.Fatal("grouped")
			}
			checkSubsetProduct(t, grouped, cols, 256, 16)
			q, ok := TryTransferSubsets(cols, m, 256, TransferOptions{UsedOnly: true})
			if !ok || q.Bytes() > p.Bytes() || q.WorkLen4() > p.WorkLen4() {
				t.Fatal("compaction")
			}
			checkSubsetProduct(t, q, cols, 256, 16)
		}
	}
}

func TestTransferAllSingleExchanges(t *testing.T) {
	for _, n := range []int{32, 36, 40} {
		for _, noMove := range []bool{true, false} {
			l := transferPattern(n)
			if noMove {
				l.moving = -1
			}
			rng := rand.New(rand.NewPCG(uint64(n), 0))
			var table [3]transferCodes
			var bit [256]uint64
			var parts [3]subsetPart
			order := make([]byte, n)
			for i := range n {
				order[i] = byte(i)
			}
			for j := range 3 {
				table[j] = l.build(j, &parts[j], order, &bit)
			}
			test := func(x uint64, required bool) {
				var row uint64
				for z := x; z != 0; z &= z - 1 {
					row |= bit[bits.TrailingZeros64(z)]
				}
				ids, ok := l.assign(&table, row)
				if !ok {
					if required {
						t.Fatal("missed one exchange", n, x)
					}
					return
				}
				var decoded uint64
				for j, id := range ids {
					part := parts[j]
					code := part.recipes[id]
					mask := int(code&255) | int(code>>8)<<(len(part.cols)/2)
					for ; mask != 0; mask &= mask - 1 {
						c := part.cols[bits.TrailingZeros(uint(mask))]
						if decoded&(1<<c) != 0 {
							t.Fatal("duplicated column")
						}
						decoded |= 1 << c
					}
				}
				if decoded != x&^(1<<l.pivot) {
					t.Fatalf("mismatch %d %x %x", n, x, decoded)
				}
			}
			for range 40 {
				x := templateRow(rng, n, false)
				test(x, true)
				for a := x; a != 0; a &= a - 1 {
					for b := uint64(1)<<n - 1 - x; b != 0; b &= b - 1 {
						test(x^(a&-a)^(b&-b), true)
					}
				}
			}
			for range 1000 {
				test(rng.Uint64()&(1<<n-1), false)
			}
		}
	}
}

func TestTransferPatch(t *testing.T) {
	// Keep samples clean here. Stress actual rewrites away from all
	// eight windows rather than relying on a particular fit outcome.
	const m = 8193
	for _, n := range []int{32, 36, 40} {
		cols := templateColumns(m, n, false, false)
		active, _, _ := activeMap(cols, m, 256, 16, 40)
		rng := rand.New(rand.NewPCG(uint64(n), 22))
		for i := 64; i < 940; i++ {
			row := cols[16*i : 16*i+16]
			for j, k := range rng.Perm(n)[:16] {
				row[j] = active[k]
			}
			slices.Sort(row)
		}
		for _, o := range []TransferOptions{{MaxRewrites: 1000}, {MaxRewrites: 1000, NoMove: true}, {MaxRewrites: 1000, UsedOnly: true}} {
			raw := slices.Clone(cols)
			p, ok := TryTransferSubsets(raw, m, 256, o)
			if !ok || p.Rewrites() == 0 || p.Rewrites() > 876 {
				t.Fatal(n, "expected patches", ok)
			}
			clear(raw)
			checkSubsetProduct(t, p, cols, 256, 16)
			o.MaxRewrites = p.Rewrites() - 1
			if _, ok := TryTransferSubsets(cols, m, 256, o); ok {
				t.Fatal("exceeded budget")
			}
		}
		grouped, ok := TryGroupedSubsets(cols, m, 256)
		if !ok || grouped.Rewrites() != 0 {
			t.Fatal("grouped")
		}
		checkSubsetProduct(t, grouped, cols, 256, 16)
	}
}

func TestTransferMergedPilot(t *testing.T) {
	// Adversarial pilot: three groups have equal signatures, and one
	// true partner falls outside the first six ranked neighbors.
	base := uint64(0x33333333)
	var rows []uint64
	for range 7 {
		rows = append(rows, base, base^0xffffffff)
	}
	for j := range 8 {
		for _, xy := range []uint64{5, 9, 6} {
			x := base ^ (xy << (4 * j))
			rows = append(rows, x, x)
		}
	}
	rows = append(rows, base^1<<4^1<<10, base^1<<8^1<<2)
	var cols []byte
	for _, row := range rows {
		for ; row != 0; row &= row - 1 {
			cols = append(cols, byte(bits.TrailingZeros64(row)))
		}
	}
	live, index, _ := activeMap(cols, 64, 32, 16, 40)
	order, route := detectSubsetGroups(projectionInput{m: 64, k: 32, d: 16, cols: cols}, live, &index)
	if route != "split" || !slices.Equal(order, live) {
		t.Fatal(route, order)
	}
	p, ok := TryTransferSubsets(cols, 64, 32, TransferOptions{})
	if !ok {
		t.Fatal("missed two exchanges")
	}
	checkSubsetProduct(t, p, cols, 32, 16)
}

func TestTransferDecline(t *testing.T) {
	for _, n := range []int{28, 32, 36, 40, 41} {
		raw := observedFixture(n, 16, 63)
		if _, ok := TryTransferSubsets(raw, 63, 256, TransferOptions{}); ok {
			t.Fatal(n, "short")
		}
		if _, ok := TryGroupedSubsets(raw, 63, 256); ok {
			t.Fatal(n, "short grouped")
		}
		raw = observedFixture(n, 16, 1024)
		if _, ok := TryTransferSubsets(raw, 1024, 256, TransferOptions{MaxRewrites: -1}); ok {
			t.Fatal(n, "negative budget")
		}
		if _, ok := TryTransferSubsets(raw, 1024, 256, TransferOptions{}); ok {
			t.Fatal(n, "undetected structure")
		}
	}
}
