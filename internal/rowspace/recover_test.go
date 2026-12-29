package rowspace

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Check every true word, even those missing from the observations.
func verify(t *testing.T, b Bounds, truth, table []int8, mode Guarantee) {
	t.Helper()
	k := len(b.Columns)
	if got, err := b.Class(len(table) / k); err != nil || got != mode {
		t.Fatalf("class=%d,%v want %d: %+v", got, err, mode, b)
	}
	before := slices.Clone(table)
	d, err := b.Recover(table)
	if err != nil || !slices.Equal(before, table) || len(d.Basis) != b.Rank || len(d.Forms) != k {
		t.Fatalf("%+v, n=%d, %v, %#v", b, len(table)/k, err, d)
	}
	seen := make([]bool, 1<<b.Rank)
	for i := range 1 << b.Rank {
		u := 0
		for l, j := range d.Basis {
			u |= int(truth[i*k+j]) << l
		}
		if seen[u] {
			t.Fatalf("repeated address %x with basis %v", u, d.Basis)
		}
		seen[u] = true
		for j, f := range d.Forms {
			if got := f.Bit(u); got != truth[i*k+j] {
				t.Fatalf("rank=%d row=%d col=%d got=%d want=%d basis=%v form=%v bounds=%+v", b.Rank, i, j, got, truth[i*k+j], d.Basis, f, b)
			}
		}
	}
}

func TestAllPlanes(t *testing.T) {
	count := 0
	for normal := 1; normal < 8; normal++ {
		for offset := range 2 {
			var truth []int8
			for x := range 8 {
				if bits.OnesCount(uint(normal&x))&1 == offset {
					for j := range 3 {
						truth = append(truth, int8((x>>j)&1))
					}
				}
			}
			// All choices of at most one erasure in each of 3 columns.
			for pattern := range 125 {
				rows := slices.Clone(truth)
				v := pattern
				for j := range 3 {
					if i := v % 5; i < 4 {
						rows[i*3+j] = -1
					}
					v /= 5
				}
				verify(t, Bounds{Rank: 2, Columns: []Column{{0, 1}, {0, 1}, {0, 1}}}, truth, rows, Parity)
				count++
			}
			// Duplicate every possible row. Choose a clean column and
			// all choices of zero or one erasure in the other two.
			for extra := range 4 {
				for clean := range 3 {
					for pattern := range 36 {
						rows := append(slices.Clone(truth), truth[3*extra:3*extra+3]...)
						cols := make([]Column, 3)
						v := pattern
						for j := range 3 {
							if j == clean {
								continue
							}
							cols[j].Erased = 1
							if i := v % 6; i < 5 {
								rows[i*3+j] = -1
							}
							v /= 6
						}
						verify(t, Bounds{Rank: 2, Columns: cols}, truth, rows, Repetitions)
						count++
					}
				}
			}
		}
	}
	if count != 7798 {
		t.Fatal(count)
	}
}

func generate(r int, masks []int, bias []int8) []int8 {
	k := len(masks)
	words := make([]int8, (1<<r)*k)
	for x := range 1 << r {
		for j, c := range masks {
			words[x*k+j] = int8(bits.OnesCount(uint(x&c))&1) ^ bias[j]
		}
	}
	return words
}

func TestTies(t *testing.T) {
	// Rival affine functions disagree exactly on the half with address
	// bit 0 set. The clean fiber of address zero has extra repetitions.
	for r := 2; r <= 9; r++ {
		k, q := r+1, 1<<r
		for flip := range 2 {
			masks := make([]int, k)
			bias := make([]int8, k)
			for j := range r {
				masks[j] = 1 << j
			}
			masks[r] = masks[r-1] ^ flip
			bias[r] = int8(flip)
			truth := generate(r, masks, bias)
			rows := slices.Clone(truth)
			for _, x := range []int{0, 0, 2} {
				rows = append(rows, truth[k*x:k*(x+1)]...)
			}
			cols := make([]Column, k)
			cols[r-1].Erased = 1
			cols[r] = Column{q/4 - 1, 1}
			rows[k+r-1], rows[3*k+r] = -1, -1
			for i := range q/4 - 1 {
				rows[k*(5+2*i)+r] ^= 1
			}
			verify(t, Bounds{Rank: r, Columns: cols}, truth, rows, Repetitions)
		}
	}
}

func TestColumnParityIncludesFlipBudget(t *testing.T) {
	// Forcing total parity to zero would turn the erasure into a
	// second 1, failing the single-flip test.
	truth := generate(3, []int{0, 1, 2, 4}, make([]int8, 4))
	table := slices.Clone(truth)
	table[0], table[4] = -1, 1
	verify(t, Bounds{Rank: 3, Columns: []Column{{1, 1}, {0, 1}, {}, {}}}, truth, table, Parity)
}

func TestInvalidObservation(t *testing.T) {
	b := Bounds{Rank: 2, Columns: make([]Column, 3)}
	never := func(b Bounds, data []int8, want error) {
		t.Helper()
		if _, err := b.Recover(data); err != want {
			t.Fatalf("got %v want %v", err, want)
		}
	}
	never(Bounds{}, nil, ErrInput)
	never(b, make([]int8, 10), ErrInput)
	never(b, nil, ErrInput)
	never(b, make([]int8, 12), ErrInconsistent)
	for _, v := range []int8{2, -2, -128, 127} {
		x := make([]int8, 12)
		x[8] = v
		never(b, x, ErrInput)
	}
	y := make([]int8, 12)
	y[7] = -1
	never(b, y, ErrInconsistent)
	b.Columns[1].Erased = 2
	never(b, y, ErrUncertain)
}

func TestRandomRecovery(t *testing.T) {
	rng := rand.New(rand.NewPCG(238, 3434))
	counts := map[Guarantee]int{}
	for r, ntrials := range []int{0, 100, 200, 400, 400, 300, 150, 95, 64, 32, 8} {
		q, m := 1<<r, (1<<r)/2
		for trial := range ntrials {
			k := r + 1 + rng.IntN(6)
			if r == 8 && trial < 6 {
				k = 128
			}
			mask, bias := make([]int, k), make([]int8, k)
			for j := range k {
				if j < r {
					mask[j] = 1 << j
				} else {
					mask[j] = rng.IntN(q)
				}
				bias[j] = int8(rng.IntN(2))
			}
			if trial%4 == 0 {
				mask[r] = q - 1
			} else {
				rng.Shuffle(k, func(i, j int) { mask[i], mask[j] = mask[j], mask[i] })
			}
			truth := generate(r, mask, bias)
			b := Bounds{Rank: r, Columns: make([]Column, k)}
			costs := make([]int, k)
			mode, dups := CompleteRows, 0
			if r >= 2 && trial%3 != 0 {
				mode = Parity
				costs[0], costs[1] = 1, 1
				a := r
				if trial%3 == 2 {
					mode = Repetitions
					dups = 1 + rng.IntN(m)
					a = 2 + rng.IntN(r-1)
				}
				for i := 0; i < m-2; i += 2 {
					costs[rng.IntN(a)] += 2
				}
				if mode == Parity {
					for j := 2; j < k; j++ {
						costs[j] += rng.IntN(2)
					}
				}
			} else {
				// Charge the combined row and column budget to m-1.
				rem := m - 1
				b.Missing = rng.IntN(rem/3 + 1)
				rem -= b.Missing
				b.Replaced = rng.IntN(rem/4 + 1)
				rem -= 2 * b.Replaced
				b.Inserted = rng.IntN(rem/2 + 1)
				rem -= b.Inserted
				for range rem {
					costs[rng.IntN(k)]++
				}
				dups = rng.IntN(q)
			}
			rng.Shuffle(k, func(i, j int) { costs[i], costs[j] = costs[j], costs[i] })
			for j, v := range costs {
				f := rng.IntN(v/2 + 1)
				b.Columns[j] = Column{f, v - 2*f}
			}
			order := rng.Perm(q)[:q-b.Missing]
			for range dups {
				order = append(order, order[rng.IntN(len(order))])
			}
			n := len(order) + b.Inserted
			table := make([]int8, k*n)
			for i, x := range order {
				copy(table[i*k:], truth[x*k:(x+1)*k])
			}
			for _, i := range rng.Perm(len(order))[:b.Replaced] {
				for j := range k {
					table[i*k+j] = int8(rng.IntN(2))
				}
			}
			for i := len(order) * k; i < len(table); i++ {
				table[i] = int8(rng.IntN(2))
			}
			for j, c := range b.Columns {
				if trial%5 == 0 {
					c.Flips = rng.IntN(c.Flips + 1)
					c.Erased = rng.IntN(c.Erased + 1)
				}
				if c.Erased+c.Flips == 0 {
					continue
				}
				idx := rng.Perm(n)
				for _, i := range idx[:c.Erased] {
					table[i*k+j] = -1
				}
				for _, i := range idx[c.Erased : c.Erased+c.Flips] {
					table[i*k+j] ^= 1
				}
			}
			rng.Shuffle(n, func(a, b int) {
				for j := range k {
					table[a*k+j], table[b*k+j] = table[b*k+j], table[a*k+j]
				}
			})
			verify(t, b, truth, table, mode)
			counts[mode]++
		}
	}
	t.Log("rows, parity, repeats", counts[CompleteRows], counts[Parity], counts[Repetitions])
}
