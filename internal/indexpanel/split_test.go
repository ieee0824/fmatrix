//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func splitReference(t *testing.T) [][]byte {
	t.Helper()
	var q splitLayout
	q.init(true)
	ref := make([][]byte, 11977)
	set := func(i uint32, v ...byte) {
		if ref[i] != nil {
			t.Fatal("duplicate rank", i, ref[i], v)
		}
		ref[i] = v
	}
	for i := range 128 {
		set(uint32(7649+i), byte(i))
	}
	a := []int{0, 22, 33, 43, 64, 85, 106, 128}
	for i := range 7 {
		for y := a[i]; y < a[i+1]; y++ {
			for x := a[i]; x < y; x++ {
				set(q.pair(byte(x), byte(y)), byte(x), byte(y))
			}
		}
	}
	path := [8]int{2, 0, 1, 3, 4, 5, 6, 2}
	for j, g := range path[:7] {
		h := path[j+1]
		for x := a[g]; x < a[g+1]; x++ {
			for y := a[h]; y < a[h+1]; y++ {
				set(q.pair(byte(x), byte(y)), byte(x), byte(y))
			}
		}
	}
	for i, start := range tripleBlocks(7)[:6] {
		end := tripleBlocks(7)[i+1]
		for x := start; x < end; x++ {
			for y := x + 1; y < end; y++ {
				for z := y + 1; z < end; z++ {
					v := [3]byte{byte(x), byte(y), byte(z)}
					set(q.rank(v), v[:]...)
				}
			}
		}
	}
	for i, v := range ref {
		if v == nil || (len(v) == 3) != (i < 4200 || i >= 7777) || (len(v) == 2) != (i >= 4200 && i < 7649) {
			t.Fatal("rank", i, v)
		}
	}
	return ref
}

func TestSplitAtoms(t *testing.T) {
	ref := splitReference(t)
	var q splitLayout
	q.init(true)
	for seed := range 3 {
		b := windowRight(seed*83 + 19)
		w := make([]uint32, 2*len(ref))
		for _, native := range []bool{false, quotaNative(b, w)} {
			for i := range w {
				w[i] = 0x76767676
			}
			q.fill(w, b, native)
			for i, v := range ref {
				for j := range 4 {
					val := int16(0)
					for _, x := range v {
						val += int16(b[int(x)*4+j])
					}
					if int16(w[2*i+j/2]>>(16*(j&1))) != val {
						t.Fatal("value", native, i, v, j)
					}
				}
			}
		}
	}
}

func splitExamples(t *testing.T) []byte {
	// Represent each residue vector with the unused triples in B
	// so that either half of A can have arbitrary residue.
	t.Helper()
	var rows []byte
	for k := range 2187 {
		var counts [7]int
		rest, v := 16, k
		for i := range counts {
			counts[i] = v % 3
			rest -= v % 3
			v /= 3
		}
		if counts[1]+counts[2] > 2 || rest%3 != 0 {
			continue
		}
		counts[0] += rest
		for j, x := range [7]int{0, 22, 33, 43, 64, 85, 106} {
			for i := range counts[j] {
				rows = append(rows, byte(x+i))
			}
		}
	}
	if len(rows) != 486*16 {
		t.Fatal("residues", len(rows))
	}
	rng := rand.New(rand.NewPCG(20261227, 12))
	for i := range 4097 {
		var row []byte
		if i < 256 {
			// Mixed and pure triples at the end of a six-read row.
			ny := 6 + i%6
			for j := range ny {
				row = append(row, byte(22+j))
			}
			for j := range 16 - ny {
				row = append(row, byte(33+j))
			}
		} else {
			for _, v := range rng.Perm(128)[:16] {
				row = append(row, byte(v))
			}
			slices.Sort(row)
		}
		rows = append(rows, row...)
	}
	return rows
}

func TestSevenWidths(t *testing.T) {
	rows := splitExamples(t)
	for _, split := range []bool{false, true} {
		ref, single := tripleDictionary(7), uint32(lineSingle)
		if split {
			ref, single = splitReference(t), splitSingle
		}
		for _, m := range []int{1, 2, 486, len(rows) / 16} {
			cols := rows[:m*16]
			var wide *Seven
			for _, small := range []bool{false, true} {
				p, err := PackSeven(cols, m, 128, 16, split, small)
				width := 12
				if small {
					width = 11
				} else {
					wide = p
				}
				if err != nil || p.Bytes() != m*width || p.WorkLen4() != 2*len(ref) {
					t.Fatal(split, m, err)
				}
				for i := range m {
					ids := tripleIDs(wide.words[3*i:], 7)
					if small {
						z := sevenRanks(p.codes[11*i:], single)
						slices.Sort(ids[:7])
						slices.Sort(z[:])
						if [7]uint32(ids[:7]) != z {
							t.Fatal("bundle", split, i, ids, z)
						}
					}
					var got []byte
					for _, id := range ids[:7] {
						got = append(got, ref[id]...)
					}
					slices.Sort(got)
					if !slices.Equal(cols[16*i:16*i+16], got) {
						t.Fatal("support", split, i, ids, got, cols[16*i:16*i+16])
					}
				}
				checkLocalProduct(t, "seven", p, cols, m+2)
				if m == 1 {
					checkLocalInvalid(t, p, m)
				}
			}
		}
	}
}

func TestSevenInvalid(t *testing.T) {
	var p *Seven
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, cols := range [][]byte{nil, make([]byte, 16), {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 128}} {
		if _, err := PackSeven(cols, 1, 128, 16, true, true); err != ErrShape {
			t.Fatal(cols)
		}
	}
}
