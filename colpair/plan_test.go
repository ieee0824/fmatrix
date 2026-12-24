package colpair

import (
	"math"
	"math/bits"
	"reflect"
	"testing"
)

// Enumerate perfect matchings including a zero-support dummy if needed.
// Charge one record to every set bit of the union of two columns.
func optimum(cols []uint64, remaining uint64) int {
	if remaining == 0 {
		return 0
	}
	j := bits.TrailingZeros64(remaining)
	rest := remaining & (remaining - 1)
	best := math.MaxInt
	for b := rest; b != 0; b &= b - 1 {
		h := bits.TrailingZeros64(b)
		best = min(best, bits.OnesCount64(cols[j]|cols[h])+optimum(cols, rest^(1<<h)))
	}
	return best
}

func check(t *testing.T, rows []uint64, k int, orders []Order) (bool, int, []int) {
	t.Helper()
	m := len(rows)
	var active uint64
	laminar := true
	data := make([]int8, m*k)
	cols, ends := []int{}, []int{}
	supports := make([]uint64, k+1)
	lower := 0
	for i, s := range rows {
		for _, u := range rows[:i] {
			if v := s & u; v != 0 && v != u && v != s {
				laminar = false
			}
		}
		active |= s
		lower += (bits.OnesCount64(s) + 1) / 2
		for b := s; b != 0; b &= b - 1 {
			j := bits.TrailingZeros64(b)
			cols = append(cols, j)
			data[i*k+j] = []int8{-128, -1, 1, 127}[(i+j)%4]
			supports[j] |= 1 << i
		}
		ends = append(ends, len(cols))
	}
	n := bits.OnesCount64(active)
	left := active
	if n%2 != 0 {
		left |= 1 << k
	}
	opt := optimum(supports, left)
	scores := make([]int, len(orders))
	for id, order := range orders {
		p, err := Dense(data, m, k, order)
		q, err2 := Sparse(cols, ends, k, order)
		if err != nil || err2 != nil || !reflect.DeepEqual(p, q) {
			t.Fatalf("%b %d dense %+v %v sparse %+v %v", rows, order, p, err, q, err2)
		}
		if p.Active != n || len(p.Pairs) != (n+1)/2 || p.Nonzeros != int64(len(cols)) || p.RowBound != int64(lower) {
			t.Fatalf("counts %b %+v", rows, p)
		}
		var seen uint64
		unpaired := map[uint64]bool{}
		records, distance := 0, 0
		for i, x := range p.Pairs {
			a, b := int(x.First), int(x.Second)
			if a < 0 || a >= k || b < -1 || b >= k || a == b || b < 0 && i+1 != len(p.Pairs) {
				t.Fatalf("invalid pair %+v", p)
			}
			if b < 0 {
				b = k
			}
			mask := uint64(1)<<a | uint64(1)<<b
			if seen&mask != 0 {
				t.Fatalf("reused column %+v", p)
			}
			seen |= mask
			records += bits.OnesCount64(supports[a] | supports[b])
			distance += bits.OnesCount64(supports[a] ^ supports[b])
			if order == Refine && supports[a] != supports[b] {
				for _, s := range []uint64{supports[a], supports[b]} {
					if unpaired[s] {
						t.Fatalf("split equal signatures %b %+v", rows, p)
					}
					unpaired[s] = true
				}
			}
		}
		if seen != left || int64(records) != p.Records || 2*records != distance+len(cols) ||
			records < opt || lower > opt || laminar && order != Adjacent && records != lower {
			t.Fatalf("order %d rows %b result %+v optimum %d lower %d laminar %v", order, rows, p, opt, lower, laminar)
		}
		scores[id] = records
	}
	return laminar, opt, scores
}

func TestAllSmall(t *testing.T) {
	total, nested, gap, loss, worse := 0, 0, 0, 0, 0
	rloss, rworse, better, bestLoss := 0, 0, 0, 0
	var first []uint64
	for m := 1; m <= 4; m++ {
		for k := 1; k <= 6 && m*k <= 16; k++ {
			rows := make([]uint64, m)
			for mask := 0; mask < 1<<(m*k); mask++ {
				lower := 0
				for i := range rows {
					rows[i] = uint64((mask >> (i * k)) & ((1 << k) - 1))
					lower += (bits.OnesCount64(rows[i]) + 1) / 2
				}
				ok, opt, scores := check(t, rows, k, []Order{Adjacent, SmallFirst, Refine})
				if scores[2] > opt {
					rloss++
				}
				if scores[2] > scores[0] {
					rworse++
				}
				if scores[2] < scores[1] {
					better++
				}
				if min(scores[0], scores[1], scores[2]) > opt {
					bestLoss++
				}
				total++
				if ok {
					nested++
				}
				if opt > lower {
					gap++
				}
				if scores[1] > opt {
					loss++
				}
				if scores[1] > scores[0] {
					worse++
					if first == nil {
						first = append([]uint64{}, rows...)
					}
				}
			}
		}
	}
	t.Logf("matrices %d laminar %d opt > bound %d small > opt %d small > adjacent %d first %b", total, nested, gap, loss, worse, first)
	t.Logf("refine > opt %d refine > adjacent %d refine < small %d best > opt %d", rloss, rworse, better, bestLoss)
	if nested == 0 || gap == 0 || loss == 0 || worse == 0 {
		t.Fatal("weak coverage")
	}
}

func TestOddAndCrossing(t *testing.T) {
	for _, r := range [][]uint64{
		{0, 0}, {1, 0, 1}, {7, 3, 4, 7, 2, 1}, {3, 6}, {3, 5, 5}, {1, 511, 6, 5, 3, 127, 27, 4},
	} {
		check(t, r, 9, []Order{SmallFirst, Adjacent, Refine})
	}
}

func TestReject(t *testing.T) {
	for _, x := range []struct{ col, end []int }{
		{nil, nil}, {nil, []int{-1, 0}}, {[]int{0}, []int{2, 1}},
		{[]int{0, 0}, []int{2}}, {[]int{2, 1}, []int{2}}, {[]int{5}, []int{1}},
		{[]int{-1}, []int{1}}, {[]int{0}, []int{0}},
	} {
		if _, err := Sparse(x.col, x.end, 5, Adjacent); err != ErrShape {
			t.Fatalf("accepted %+v", x)
		}
	}
	for _, x := range [][3]int{{0, 1, 0}, {1, 0, 0}, {2, 2, 0}, {1, 3, 0}, {1, 1, 255}, {1, math.MaxInt, 0}} {
		if _, err := Dense([]int8{1}, x[0], x[1], Order(x[2])); err != ErrShape {
			t.Fatalf("accepted %v", x)
		}
	}
	if _, err := Sparse(nil, []int{0}, math.MaxInt, SmallFirst); err != ErrShape {
		t.Fatal("width")
	}
}

func TestWindowBoundary(t *testing.T) {
	const m = 11
	for _, k := range []int{scanWindow - 1, scanWindow, scanWindow + 1, 2*scanWindow + 3, 131071} {
		for _, offset := range []int{0, 1, 2, 3} {
			a := make([]int8, m*k+offset)[offset:]
			var cols, ends []int
			for i := range m {
				for j := range k {
					if j%scanWindow != 0 && j%scanWindow != scanWindow-1 && (j*31+i*5)%127 > i {
						continue
					}
					cols = append(cols, j)
					a[i*k+j] = int8(i+3*j) | 1
				}
				ends = append(ends, len(cols))
			}
			for _, order := range []Order{Adjacent, SmallFirst, Refine} {
				p, e := Dense(a, m, k, order)
				q, f := Sparse(cols, ends, k, order)
				if e != nil || f != nil || !reflect.DeepEqual(p, q) {
					t.Fatal(k, offset, order, e, f)
				}
			}
		}
	}
}
