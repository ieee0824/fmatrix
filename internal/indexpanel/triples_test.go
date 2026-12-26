//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

// Enumerate independently of choose2, choose3, row pairing and table filling.
func tripleBlocks(reads int) []int {
	if reads == 7 {
		return []int{0, 22, 43, 64, 85, 106, 128}
	}
	return []int{0, 12, 25, 38, 51, 64, 76, 89, 102, 115, 128}
}

func tripleDictionary(reads int) [][]byte {
	xs := tripleBlocks(reads)
	var low, high, pairs, singles [][]byte
	for i, s := range xs[:len(xs)-1] {
		for y := s; y < xs[i+1]; y++ {
			singles = append(singles, []byte{byte(y)})
			for x := s; x < y; x++ {
				pairs = append(pairs, []byte{byte(x), byte(y)})
			}
			for j := s; j < y; j++ {
				for x := s; x < j; x++ {
					item := []byte{byte(x), byte(j), byte(y)}
					if s < 64 {
						low = append(low, item)
					} else {
						high = append(high, item)
					}
				}
			}
		}
	}
	for i, s := range xs[:len(xs)-1] {
		next := i + 1
		if next == len(xs)-1 {
			if reads == 7 {
				break
			}
			next = 0
		}
		for y := xs[next]; y < xs[next+1]; y++ {
			for x := s; x < xs[i+1]; x++ {
				pairs = append(pairs, []byte{byte(x), byte(y)})
			}
		}
	}
	return slices.Concat(low, pairs, singles, high)
}

func tripleClasses(t *testing.T, reads int) []byte {
	t.Helper()
	blocks := tripleBlocks(reads)
	n := 1
	for range len(blocks) - 1 {
		n *= 3
	}
	var cols []byte
	for choice := range n {
		var counts [10]int
		remaining, s := 16, choice
		for g := range len(blocks) - 1 {
			counts[g] = s % 3
			remaining -= s % 3
			s /= 3
		}
		if remaining < 0 || remaining%3 != 0 {
			continue
		}
		for i := range len(blocks) - 1 {
			start, end := blocks[i], blocks[i+1]
			for remaining >= 3 && counts[i]+3 <= end-start {
				counts[i] += 3
				remaining -= 3
			}
			// Alternating sides exercise both rank extremes, including wraps.
			if choice%2 != 0 {
				start = end - counts[i]
			}
			for j := range counts[i] {
				cols = append(cols, byte(start+j))
			}
		}
		if remaining != 0 {
			t.Fatal("no representative", choice)
		}
	}
	want := 19673
	if reads == 7 {
		want = 243
	}
	if len(cols) != 16*want {
		t.Fatal(len(cols), reads)
	}
	return cols
}

func TestTripleDictionary(t *testing.T) {
	for _, reads := range []int{7, 8} {
		book := tripleDictionary(reads)
		p, err := PackTriples(quotaColumns(1), 1, 128, 16, reads)
		if err != nil || p.WorkLen4() != 2*len(book) {
			t.Fatal("table size", err, reads)
		}
		for trial := range 4 {
			b := make([]int8, 512)
			for j := range b {
				b[j] = []int8{-128, 127, int8(j*53 + j/19), int8(j/4 - 64)}[trial]
			}
			w := make([]uint32, p.WorkLen4()+1)
			for _, native := range []bool{false, quotaNative(b, w)} {
				for i := range w {
					w[i] = 0x77777777
				}
				p.fill(w, b, native)
				for i, item := range book {
					for j := range 4 {
						got := int16(w[2*i+j/2] >> (16 * (j % 2)))
						want := int16(0)
						for _, x := range item {
							want += int16(b[4*int(x)+j])
						}
						if got != want {
							t.Fatal("incorrect item", reads, native, i, item, j, got, want)
						}
					}
				}
				if w[p.WorkLen4()] != 0x77777777 {
					t.Fatal("overflow")
				}
			}
		}
	}
}

func TestTripleClasses(t *testing.T) {
	for _, reads := range []int{7, 8} {
		book := tripleDictionary(reads)
		for _, c := range [][]byte{tripleClasses(t, reads), quotaColumns(8192), circleBoundary(), allQuartetColumns(t)} {
			m := len(c) / 16
			p, err := PackTriples(c, m, 128, 16, reads)
			if err != nil || p.Bytes() != 12*m {
				t.Fatal(err)
			}
			for i := range m {
				ids := tripleIDs(p.words[3*i:], reads)
				var seen [128]bool
				for _, id := range ids[:reads] {
					for _, x := range book[id] {
						if seen[x] {
							t.Fatal("overlap", reads, i, ids)
						}
						seen[x] = true
					}
				}
				for _, x := range c[16*i : 16*i+16] {
					if !seen[x] {
						t.Fatal("uncovered position", i, reads, x, ids)
					}
					seen[x] = false
				}
				if seen != [128]bool{} {
					t.Fatal("extra positions")
				}
			}
			checkNarrowProduct(t, m, c, p)
		}
	}
}

func TestTripleInvalid(t *testing.T) {
	for _, reads := range []int{-1, 0, 1, 6, 7, 8, 9} {
		c := quotaColumns(1)
		if _, err := PackTriples(c, 1, 128, 16, reads); (reads == 7 || reads == 8) != (err == nil) {
			t.Fatal("mode", reads)
		}
		c[10] = c[9]
		if _, err := PackTriples(c, 1, 128, 16, reads); err != ErrShape {
			t.Fatal("duplicate")
		}
		c[10] = 128
		if _, err := PackTriples(c, 1, 128, 16, reads); err != ErrShape {
			t.Fatal("bad index")
		}
	}
}
