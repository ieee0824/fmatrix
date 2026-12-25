package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Exhaust all values of a single byte with every activity pattern
// of its neighbours. In particular 0x80 and 0xff must not carry.
func TestCellVoteLanes(t *testing.T) {
	for pos := range 4 {
		for value := range 256 {
			for other := range 16 {
				var row [4]int8
				for j := range row {
					if other&(1<<j) != 0 {
						row[j] = int8(129 + 41*j)
					}
				}
				row[pos] = int8(value)
				var indices []int
				for j, x := range row {
					if x != 0 {
						indices = append(indices, j)
					}
				}
				want := -1
				if len(indices) == 2 {
					switch indices[0] ^ indices[1] {
					case 1:
						want = 1
					case 2:
						want = 0
					case 3:
						want = 2
					}
				}
				if got := cellVote(readCell(row[:])); got != want {
					t.Fatalf("vote for %v = %d want %d", row, got, want)
				}
			}
		}
	}
}

// Score all three matchings against the original signed matrix, not
// the prepacked word representation. Mask boundaries are in slots.
func TestVoteGaps(t *testing.T) {
	perms := [3][4]int{{0, 1, 2, 3}, {0, 2, 1, 3}, {0, 1, 3, 2}}
	rng := rand.New(rand.NewPCG(35371, 736197))
	for _, k := range []int{1, 2, 3, 4, 7, 13, 51, 63, 64, 65, 132, 317, 8189, 8192} {
		count := (k + 3) / 4
		for trial := range 40 {
			lo := rng.IntN(count + 1)
			hi := lo + rng.IntN(count-lo+1)
			if trial == 0 {
				lo, hi = 0, count
			}
			row := make([]int8, count*4)
			for i := range k {
				if rng.IntN(3) == 0 {
					row[i] = int8(rng.Uint32())
				}
			}
			var mask slotMask
			mask.fill(row[:k], nil)
			v, w := make(cellVotes, count), make(cellVotes, count)
			v.tallyGap(row[:k], &mask, lo*2, hi*2)
			for i := lo; i < hi; i++ {
				var cost [3]int
				for c, perm := range perms {
					for j := range 2 {
						if row[4*i+perm[j]] != 0 || row[4*i+perm[j+2]] != 0 {
							cost[c]++
						}
					}
				}
				w[i] = [2]int{cost[0] - cost[1], cost[0] - cost[2]}
			}
			if !slices.Equal(v, w) {
				t.Fatal(k, lo, hi)
			}
		}
	}
}

func TestVoteTies(t *testing.T) {
	// One extra pair can be saved in a cell, exactly cancelled by
	// the four code bytes. A global change would break another tie.
	v := cellVotes{{1, 0}, {-1, -1}, {0, 0}, {0, 0}}
	q, saved := v.choose()
	if saved != 0 || len(q.codes) != 0 {
		t.Fatal("spurious storage tie", q, saved)
	}
	v[0] = [2]int{1, 1}
	v[1] = [2]int{0, 0}
	q, saved = v.choose()
	if saved != 1 || q.shift != 16 || !slices.Equal(q.codes, []byte{1}) {
		t.Fatal("global and code tie", q, saved)
	}
}
