// Package sumcases builds deterministic, structured inputs for testing
// reuse of partial sums. It does not depend on the product planner.
package sumcases

import "slices"

// Matrix is an unweighted binary incidence table in CSR order.
type Matrix struct {
	K                int
	Offsets, Columns []int
}

func empty(k int) Matrix { return Matrix{K: k, Offsets: []int{0}} }

func (b *Matrix) add(xs []int) {
	lo := len(b.Columns)
	b.Columns = append(b.Columns, xs...)
	row := b.Columns[lo:]
	slices.Sort(row)
	for i, x := range row {
		if x < 0 || x >= b.K || i > 0 && row[i-1] == x {
			panic("sumcases: column")
		}
	}
	b.Offsets = append(b.Offsets, len(b.Columns))
}

func (b Matrix) Rows() int { return len(b.Offsets) - 1 }

func (b Matrix) Row(i int) []int { return b.Columns[b.Offsets[i]:b.Offsets[i+1]] }

func (b Matrix) Dense() []int8 {
	a := make([]int8, b.Rows()*b.K)
	for i := range b.Rows() {
		for _, x := range b.Row(i) {
			a[i*b.K+x] = 1
		}
	}
	return a
}

func (b Matrix) Transpose() Matrix {
	t := Matrix{b.Rows(), make([]int, b.K+1), make([]int, len(b.Columns))}
	for _, x := range b.Columns {
		t.Offsets[x]++
	}
	for i := 1; i <= b.K; i++ {
		t.Offsets[i] += t.Offsets[i-1]
	}
	for i := b.Rows() - 1; i >= 0; i-- {
		for _, x := range b.Row(i) {
			t.Offsets[x]--
			t.Columns[t.Offsets[x]] = i
		}
	}
	return t
}

// Cycle joins n local chains by shared pairs. Every incidence lies in
// one square-connected component. Both sides have distinct vertices.
// The optimum for prices in [0,1] is known in closed form.
func Cycle(n, s, levels int) Matrix {
	if n < 3 || s < 2 || levels < 1 {
		panic("sumcases: small cycle")
	}
	w := 1 + s + levels
	b := empty(n * w)
	partners := make([]int, s+2)
	for i := range n {
		u := w * i
		for j := range s {
			partners[j] = u + j + 1
		}
		partners[s] = w * ((i + 1) % n)
		partners[s+1] = w * ((i + n - 1) % n)
		for j, v := range partners {
			row := []int{u, v}
			if j <= s {
				b.add(row)
			}
			for k := 1; k <= levels; k++ {
				row = append(row, u+s+k)
				b.add(row)
			}
		}
	}
	return b
}

// Star has one shared pair competing with the two-term outputs.
// Putting all pairs before their extensions stretches the live frontier.
func Star(n int, pairsFirst bool) Matrix {
	if n < 3 {
		panic("sumcases: small star")
	}
	b := empty(n + 2)
	if pairsFirst {
		for i := range n {
			b.add([]int{0, i + 2})
		}
	}
	for i := range n {
		if !pairsFirst {
			b.add([]int{0, i + 2})
		}
		b.add([]int{0, 1, i + 2})
	}
	return b
}
