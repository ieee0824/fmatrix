package orbit

import (
	"math/bits"
	"slices"
	"testing"
)

// Return true when x increases the binary row rank. The nonzero
// pivots themselves span all the words inserted so far.
func twinRepeatInsert(table []uint64, x uint64) bool {
	for x != 0 {
		i := bits.TrailingZeros64(x)
		if table[i] == 0 {
			table[i] = x
			return true
		}
		x ^= table[i]
	}
	return false
}

// This finite certificate starts from the signed, permuted matrix.
// It needs no knowledge of the hidden paths or block positions.
// Time exponential in binary rank. Do not run in the compiler.
func TestTwinRepeatOneSidedBound(t *testing.T) {
	if testing.Short() {
		t.Skip("enumerates the 20-dimensional binary row space")
	}
	const n = 40
	for _, signed := range []bool{false, true} {
		a := twinRepeatFixture(n, signed)
		var piv [n]uint64
		var basis []uint64
		for i := range n {
			var x uint64
			for j, v := range a[i*n:][:n] {
				if v == 0 {
					t.Fatal("expected a dense matrix")
				}
				x |= (uint64(v) & 1) << j
			}
			if twinRepeatInsert(piv[:], x) {
				basis = append(basis, x)
			}
		}
		r := len(basis)
		if r != 20 {
			t.Fatal("binary rank", r)
		}
		clear(piv[:])
		var weights []int
		for w := 1; w <= n && len(weights) < r; w++ {
			var x uint64
			for mask := 1; mask < 1<<r; mask++ {
				x ^= basis[bits.TrailingZeros(uint(mask))]
				if bits.OnesCount64(x) == w && twinRepeatInsert(piv[:], x) {
					weights = append(weights, w)
					if len(weights) == r {
						break
					}
				}
			}
		}
		if !slices.Equal(weights, []int{4, 5, 5, 5, 6, 6, 6, 6, 6, 6, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7}) {
			t.Fatal("minimum weight basis", weights)
		}
		lower := (n - r) * 3
		for _, w := range weights {
			lower += 2 * w
			if w < n {
				lower++
			}
		}
		two, err := CompileTwinRepeat(a, n, n, 2)
		if err != nil {
			t.Fatal(err)
		}
		three, err := CompileTwinRepeat(a, n, n, 3)
		if err != nil {
			t.Fatal(err)
		}
		if lower != 330 || twinRepeatPrice(two) >= lower || twinRepeatPrice(three) >= twinRepeatPrice(two) {
			t.Fatal("one-sided lower", lower, "two", twinRepeatPrice(two), "three", twinRepeatPrice(three))
		}
	}
}

// Enumerate both signed axes directly on the isolated 2x2 component.
// This reference uses row arithmetic on a private array only.
func TestTwinRepeatLocalBlocks(t *testing.T) {
	transform := func(a [4]int64, row, col int) [4]int64 {
		apply := func(i, j int, sign int64) {
			a[i] -= sign * a[j]
		}
		if row != 0 {
			i := (row - 1) / 2
			for j := range 2 {
				apply(i*2+j, (1-i)*2+j, int64(2*(row%2)-1))
			}
		}
		if col != 0 {
			j := (col - 1) / 2
			for i := range 2 {
				apply(i*2+j, i*2+1-j, int64(2*(col%2)-1))
			}
		}
		return a
	}
	values := []int64{-1, 1, 2, 3, -1 << 63}
	for code := range 625 {
		var a [4]int64
		z := code
		for i := range a {
			a[i] = values[z%len(values)]
			z /= len(values)
		}
		want := 8
		for row := range 5 {
			for col := range 5 {
				count := 0
				if row != 0 {
					count++
				}
				if col != 0 {
					count++
				}
				for _, v := range transform(a, row, col) {
					if v != 0 {
						count += 2
					}
				}
				want = min(want, count)
			}
		}
		p, err := CompileTwinRepeat(a[:], 2, 2, 1)
		if err != nil || twinRepeatPrice(p) != want {
			t.Fatal(a, want, p, err)
		}
		twinRepeatCheck(t, a[:], 2, 2, p, true)
	}
}
