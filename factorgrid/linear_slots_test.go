package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Build the full dense row of every intermediate as an independent
// check. Include dead wires, duplicate operands and zero outputs.
func TestLinearSlots(t *testing.T) {
	rng := rand.New(rand.NewPCG(303, 817))
	for trial := range 400 {
		n, m := 1+rng.IntN(12), 1+rng.IntN(12)
		if trial%2 == 0 {
			m = n
		}
		b := linearBuilder{inputs: n, limit: 120}
		wires := make([]wire, n+1)
		rows := make([][]int64, n+1)
		for i := range rows {
			rows[i] = make([]int64, n)
			wires[i] = wire(i)
			if i > 0 {
				rows[i][i-1] = 1
			}
		}
		for range rng.IntN(100) {
			a, c := rng.IntN(len(rows)), rng.IntN(len(rows))
			row := make([]int64, n)
			var node wire
			switch rng.IntN(5) {
			case 0, 1:
				node = b.add(wires[a], wires[c])
				for k := range row {
					row[k] = rows[a][k] + rows[c][k]
				}
			case 2, 3:
				node = b.sub(wires[a], wires[c])
				for k := range row {
					row[k] = rows[a][k] - rows[c][k]
				}
			default:
				factor := []int64{math.MinInt64, 0, 1, -1, 7, int64(rng.Uint64())}[rng.IntN(6)]
				node = b.scale(wires[a], factor)
				for k := range row {
					row[k] = factor * rows[a][k]
				}
			}
			rows = append(rows, row)
			wires = append(wires, node)
		}
		roots := make([]wire, m)
		mat := make([]int64, 0, m*n)
		for i := range roots {
			k := rng.IntN(len(wires))
			roots[i] = wires[k]
			mat = append(mat, rows[k]...)
		}
		p, ok := b.finish(roots)
		if !ok || p.work > n+len(p.code)+1 || p.adds+p.mult != len(p.code) {
			t.Fatal(trial, p)
		}
		work := make([]int64, p.work)
		for i := range work {
			work[i] = int64(rng.Uint64())
		}
		for _, tr := range []bool{false, true} {
			l, r := m, n
			if tr {
				l, r = r, l
			}
			for _, width := range []int{1, 4} {
				x, y := make([]int64, r*width), make([]int64, l*width)
				for i := range x {
					x[i] = int64(rng.Uint64())
				}
				want := reference(mat, x, m, n, width, tr)
				if err := p.apply(y, x, width, work, tr); err != nil || !slices.Equal(y, want) {
					t.Fatal(trial, tr, err, y, want, p)
				}
				if m == n {
					if err := p.apply(x, x, width, work, tr); err != nil || !slices.Equal(x, want) {
						t.Fatal("alias", trial, tr, err)
					}
				}
			}
		}
	}
}

func TestLinearSharedOperands(t *testing.T) {
	// a = x1 - x2, b = 3a, c = b+b. y=(c,c,0).
	b := linearBuilder{inputs: 3, limit: 4}
	u := b.sub(1, 2)
	b.scale(3, 9) // dead
	v := b.scale(u, 3)
	w := b.add(v, v)
	p, ok := b.finish([]wire{w, w, 0})
	if !ok || p.work != 3 || len(p.code) != 3 || p.adds != 2 || p.revAdds != 3 || p.mult != 1 || !slices.Equal(p.constants, []int64{3}) {
		t.Fatal(p)
	}
	x, y, work := []int64{5, -9, 13}, make([]int64, 3), make([]int64, p.work)
	if err := p.apply(y, x, 1, work, false); err != nil || !slices.Equal(y, []int64{84, 84, 0}) {
		t.Fatal(err, y)
	}
	if err := p.apply(y, x, 1, work, true); err != nil || !slices.Equal(y, []int64{-24, 24, 0}) {
		t.Fatal(err, y)
	}
	if got := testing.AllocsPerRun(10, func() {
		_ = p.apply(y, x, 1, work, false)
		_ = p.apply(x, y, 1, work, true)
	}); got != 0 {
		t.Fatal(got)
	}
	if p.apply(y, x, 1, work[:2], false) != ErrWork || p.apply(y, x, 0, work, true) != ErrShape {
		t.Fatal("bounds")
	}
	b.add(1, 3)
	if _, ok := b.finish(nil); ok {
		t.Fatal("ignored budget")
	}
}
