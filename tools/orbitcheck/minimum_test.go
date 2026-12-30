package main

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

// An independent oracle for the one-sided optimum on A_ij=min(i,j).
// n is positive. A root prefix is followed by a single chain.
func minimumGroups(n int) (price int, sizes []int, roots int) {
	k := 1
	for k*(k+1) < n {
		k++
	}
	r := k*(k+1) - n
	g := k
	if r >= 2 {
		g--
	}
	price = n + 2*k*n - 2*(k-1)*k*(k+1)/3 - 1
	if g < k {
		price--
	}
	sizes = make([]int, g)
	sizes[0] = 2*(k-g) + 1
	for j := 1; j < g; j++ {
		sizes[j] = 2 * (k - 1 - (g - 1 - j))
	}
	extra := n - k*(k-1) - 1
	for j := range sizes {
		limit := 2
		if j == 0 {
			limit = 1
		}
		add := min(limit, extra)
		sizes[j] += add
		extra -= add
	}
	if extra != 0 {
		panic("incomplete size assignment")
	}
	return price, sizes, (sizes[0] + 1) / 2
}

func minimumFixed(assignment []int, g int) int {
	n := len(assignment)
	rows := make([][]int, g)
	for i, b := range assignment {
		rows[b] = append(rows[b], i+1)
	}
	total, first := 0, n
	for _, list := range rows {
		q := list[(len(list)-1)/2]
		first = min(first, q)
		total += q
		for _, i := range list {
			total += max(i-q, q-i)
		}
	}
	return 2*total + n - first
}

func TestMinimumAllGroups(t *testing.T) {
	count := 0
	for n := 1; n <= 9; n++ {
		a := make([]int64, n*n)
		for i := range a {
			a[i] = int64(1 + min(i/n, i%n))
		}
		labels := make([]int, n)
		best := 2 * n * n
		var visit func(int, int)
		visit = func(i, g int) {
			if i < n {
				for b := 0; b <= g; b++ {
					labels[i] = b
					visit(i+1, max(g, b+1))
				}
				return
			}
			want := minimumFixed(labels, g)
			use := labels
			if g == 1 {
				use = nil
			}
			p, e := orbit.CompileGroups(a, n, n, use, g, orbit.Options{Search: orbit.Exact, Objective: orbit.Arithmetic})
			if e != nil || p.Stats().Price != want {
				t.Fatal(n, labels, want, e)
			}
			best = min(best, p.Stats().Price)
			count++
		}
		visit(0, 0)
		form, _, _ := minimumGroups(n)
		if form != best {
			t.Fatal(n, best, form)
		}
	}
	if count != 26442 {
		t.Fatal(count)
	}
}

func TestMinimumShuffled(t *testing.T) {
	r := rand.New(rand.NewPCG(70593, 6201))
	for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 16, 32, 64, 128, 256, 512, 1024} {
		rows, cols := r.Perm(n), r.Perm(n)
		a := make([]int64, n*n)
		for i, x := range rows {
			for j, y := range cols {
				a[x*n+y] = int64(1 + min(i, j))
			}
		}
		price, sizes, roots := minimumGroups(n)
		labels, par, plain := make([]int, n), make([]int, n), make([]int, n)
		next := 0
		for g, count := range sizes {
			if count <= 0 {
				t.Fatal(n, g, count)
			}
			for range count {
				labels[rows[next]] = g
				next++
			}
		}
		if next != n {
			t.Fatal(n, sizes)
		}
		for i, j := range cols {
			par[j], plain[j] = -1, -1
			if i >= roots {
				par[j] = cols[i-1]
			}
			if i > 0 {
				plain[j] = cols[i-1]
			}
		}
		if minimumFixedSorted := func() int {
			ordered := make([]int, n)
			for i, x := range rows {
				ordered[i] = labels[x]
			}
			return minimumFixed(ordered, len(sizes))
		}(); minimumFixedSorted != price {
			t.Fatal(n, sizes, minimumFixedSorted, price)
		}
		if len(sizes) == 1 {
			labels = nil
		}
		q, e := orbit.CompileTree(a, n, n, labels, len(sizes), par, false)
		if e != nil || q.Stats().Price != price {
			t.Fatal(n, sizes, price, e)
		}
		old, e := orbit.CompileTree(a, n, n, nil, 0, plain, false)
		if e != nil || old.Stats().Price != n*(n+1)+n-1 {
			t.Fatal(n, e)
		}
		p, ok, e := orbit.RecognizeTwin(a, n, n)
		if e != nil || !ok || p.Lower() != 4*n-2 {
			t.Fatal(n, ok, e)
		}
		mul, add := p.Operations()
		if mul != n || mul+add != p.Lower() {
			t.Fatal(n, mul, add)
		}
		for _, w := range []int{1, 4} {
			x := matrixcases.Inputs(n, w, 51728, false)
			want := matrixcases.Product(a, x, n, n, w)
			for _, plan := range []interface {
				WorkLen(int) int
				Mul([]int64, []int64, int, []int64) error
			}{q, old, p} {
				y := make([]int64, len(want))
				if err := plan.Mul(y, x, w, make([]int64, plan.WorkLen(w))); err != nil || !slices.Equal(y, want) {
					t.Fatal(n, w, err)
				}
			}
		}
		t.Log(n, len(sizes), old.Stats().Price, price, p.Lower())
	}
}
