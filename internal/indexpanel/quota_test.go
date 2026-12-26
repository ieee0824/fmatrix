//go:build !armprobe || quotaprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate all C(128,2) candidates separately from the table generator.
func TestQuotaIndex(t *testing.T) {
	for _, pairs := range []int{5, 6} {
		var q quotaIndex
		q.build(pairs)
		g := 17 - 2*pairs
		n := (&Quota{pairs: pairs}).WorkLen4() / 2
		seen := make([]bool, n)
		count, narrow := 0, 0
		for start, i := 0, 0; i < g; i++ {
			end := start + 128/g
			if i < 128%g {
				end++
			}
			mid := (end + start + 1) / 2
			for j := start; j < end; j++ {
				if int(q.group[j]) != start || (j < mid && int(q.half[j]) != start) || (j >= mid && int(q.half[j]) != mid) {
					t.Fatal("wrong group", pairs, i, j)
				}
				for x := start; x < j; x++ {
					rank := x + q.inner[j]
					if x < mid && j >= mid {
						rank = x + q.cross[j]
					} else {
						if rank >= 1024 {
							t.Fatal("wide prefix", rank)
						}
						narrow++
					}
					if rank < 0 || rank >= n || seen[rank] {
						t.Fatal("rank", rank)
					}
					seen[rank] = true
					count++
				}
			}
			start = end
		}
		if count != n || n > 2048 || narrow != map[int]int{5: 522, 6: 756}[pairs] {
			t.Fatal(pairs, count, n, narrow)
		}
	}
}

func quotaColumns(m int) []byte {
	r := rand.New(rand.NewPCG(312, 217))
	cols := make([]byte, 16*m)
	for i := range m {
		row := cols[i*16 : i*16+16]
		if i == 0 {
			copy(row, []byte{1, 2, 9, 10, 37, 38, 45, 46, 54, 74, 82, 83, 90, 110, 118, 119})
		} else if i <= 128 {
			for j := range row {
				row[j] = byte((i - 1 + j) % 128)
			}
		} else {
			for j, x := range r.Perm(128)[:16] {
				row[j] = byte(x)
			}
		}
		slices.Sort(row)
	}
	return cols
}

// Compare with the original positions, including every one-hot basis
// vector on a subset of rows. These products reconstruct the entire A.
func TestQuotaProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 15, 31, 32, 33, 129, 513, 4099} {
		cols := quotaColumns(m)
		d, err := DirectPositions16(cols, m, 128, 16)
		if err != nil || d.Bytes() != m*16 || d.WorkLen4() != 0 {
			t.Fatal(err)
		}
		for _, pairs := range []int{5, 6} {
			raw := slices.Clone(cols)
			p, err := PackQuota(raw, m, 128, 16, pairs)
			if err != nil || p.Bytes() != 12*m || 4*p.WorkLen4() != map[int]int{5: 8856, 6: 12600}[pairs] {
				t.Fatal(err)
			}
			clear(raw)
			b := make([]int8, 513)
			w := make([]uint32, p.WorkLen4()+2)
			dst := make([]int32, 4*m+2)
			for trial := 0; trial < 4 || m == 513 && trial < 36; trial++ {
				rhs := b[trial%2 : trial%2+512]
				for j := range rhs {
					switch trial {
					case 0, 3:
						rhs[j] = int8(127*j + j/11 + trial*17)
					case 1:
						rhs[j] = -128
					case 2:
						rhs[j] = 127
					default:
						rhs[j] = 0
					}
				}
				if trial >= 4 {
					for c := range 4 {
						rhs[16*(trial-4)+5*c] = 1
					}
				}
				want := make([]int32, m*4)
				for i, j := range cols {
					for l := range 4 {
						want[4*(i/16)+l] += int32(rhs[4*int(j)+l])
					}
				}
				for _, plan := range []Product{p, d} {
					for j := range w {
						w[j] = 0xca11ab1e
					}
					for j := range dst {
						dst[j] = -9999
					}
					work := w[1 : len(w)-1]
					if trial%2 == 0 {
						work = w[:p.WorkLen4()]
					}
					err := plan.Mul4(dst[1:len(dst)-1], rhs, work)
					if err != nil || !slices.Equal(dst[1:len(dst)-1], want) || dst[0] != -9999 || dst[len(dst)-1] != -9999 ||
						w[len(w)-1] != 0xca11ab1e || trial%2 == 1 && w[0] != 0xca11ab1e || trial%2 == 0 && w[len(w)-2] != 0xca11ab1e {
						t.Fatalf("%T m=%d pairs=%d trial=%d err=%v first=%v want=%v", plan, m, pairs, trial, err, dst[1:5], want[:4])
					}
				}
			}
			if a := testing.AllocsPerRun(10, func() { _ = p.Mul4(dst[1:len(dst)-1], b[:512], w) }); a != 0 {
				t.Fatal(a)
			}
		}
	}
}

func TestQuotaReject(t *testing.T) {
	c := quotaColumns(1)
	for _, s := range [][4]int{{0, 128, 16, 5}, {1, 127, 16, 6}, {1, 128, 15, 6}, {1, 128, 16, 4}, {1, 128, 16, 7}} {
		if _, err := PackQuota(c, s[0], s[1], s[2], s[3]); err != ErrShape {
			t.Fatal(s)
		}
	}
	if _, err := DirectPositions16(c, 1, 128, 15); err != ErrShape {
		t.Fatal("degree")
	}
	p, _ := PackQuota(c, 1, 128, 16, 6)
	d, _ := DirectPositions16(c, 1, 128, 16)
	c[15] = 128
	if _, err := PackQuota(c, 1, 128, 16, 6); err != ErrShape {
		t.Fatal("bounds")
	}
	c[15] = c[14]
	if _, err := PackQuota(c, 1, 128, 16, 6); err != ErrShape {
		t.Fatal("duplicate")
	}
	b, w, dst := make([]int8, 512), make([]uint32, p.WorkLen4()), make([]int32, 4)
	for _, x := range []Product{p, d, (*Quota)(nil), (*Direct16)(nil), &Quota{}, &Direct16{}} {
		if x.Mul4(dst[:3], b, w) != ErrShape || x.Mul4(dst, b[:511], w) != ErrShape {
			t.Fatal("length")
		}
	}
	if p.Mul4(dst, b, w[1:]) != ErrShape {
		t.Fatal("work")
	}
}
