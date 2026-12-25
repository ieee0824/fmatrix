package roworder

import (
	"math/rand/v2"
	"testing"
)

// Keep wide A32 charges and the relaxed objective separate. Evaluate every
// order independently, minimizing each of the four costs at every step.
// The direct optimizer uses neither the positive-edge graph nor its DP.
func checkBalancedWide(t *testing.T, rows [][]uint16) (int, int) {
	t.Helper()
	type weight struct{ refs, cmd, joint, words int64 }
	more := func(test bool) int64 {
		if test {
			return 1
		}
		return 0
	}
	n := len(rows)
	tab := make([][]weight, n+1)
	for i := range tab {
		tab[i] = make([]weight, n)
		for j, b := range rows {
			d := int64(len(b))
			step := weight{d, int64(ARMStart(len(b))), 2*d + max(d-1, 0), 2 + d + more(d >= 32768)}
			if i != n {
				x, y := Changes(rows[i], b)
				delta := int64(x + y)
				marker := x >= 128 || y >= 256 || x == 127 && y >= 254
				step = weight{min(step.refs, delta), min(step.cmd, int64(ARMChange(x, y))),
					min(step.joint, 3*delta), min(step.words, 2+delta+2*more(marker))}
			}
			tab[i][j] = step
		}
	}
	best := weight{1 << 60, 1 << 60, 1 << 60, 1 << 60}
	var visit func(int, int, weight)
	visit = func(mask, prev int, v weight) {
		if mask == (1<<n)-1 {
			best = weight{min(best.refs, v.refs), min(best.cmd, v.cmd), min(best.joint, v.joint), min(best.words, v.words)}
			return
		}
		for i := range rows {
			if mask&(1<<i) == 0 {
				w := tab[prev][i]
				visit(mask|1<<i, i, weight{v.refs + w.refs, v.cmd + w.cmd, v.joint + w.joint, v.words + w.words})
			}
		}
	}
	visit(0, n, weight{})
	g := Build(rows)
	p, ok := g.BalancedExact(n)
	if !ok || len(p.Visits) != n {
		t.Fatal("missing solution")
	}
	seen, starts, changes := 0, 0, 0
	var v weight
	var last []uint16
	for _, step := range p.Visits {
		if seen&(1<<step.Row) != 0 || (seen == 0 && !step.Start) {
			t.Fatal("invalid schedule", p)
		}
		seen |= 1 << step.Row
		row := rows[step.Row]
		if step.Start {
			d := int64(len(row))
			v.refs += d
			v.cmd += int64(ARMStart(len(row)))
			v.joint += 2*d + max(d-1, 0)
			if d >= 32768 {
				starts++
			}
		} else {
			x, y := Changes(last, row)
			v.refs += int64(x + y)
			v.cmd += int64(ARMChange(x, y))
			v.joint += 3 * int64(x+y)
			if ARMChange(x, y) > uint32(15+9*(x+y)) {
				changes++
			}
		}
		last = row
	}
	v.words = int64(2*n+starts+2*changes) + v.refs
	if v.refs != p.Reads || v.joint != best.joint || 8*v.refs > 9*best.refs || 8*v.cmd > 9*best.cmd ||
		20*v.words > 21*best.words || 20*v.words > 21*(int64(2*n)+best.refs) {
		t.Fatalf("got %+v, separate optima %+v, visits %v", v, best, p.Visits)
	}
	return starts, changes
}

func TestARMBalancedWide(t *testing.T) {
	all := make([]uint16, 1<<16)
	for i := range all {
		all[i] = uint16(i)
	}
	seeds := [][][]uint16{
		{all[:130], all[:258], all[128:258]},
		{all[:1], all[:257], all[:32768], nil, all[1:], all[1:]},
		{all[:32768], all[32768:], all[1:32769]},
		{all[:32767], all[:65535], all[1:32768], all[2:32770]},
		{nil, nil},
	}
	rng := rand.New(rand.NewPCG(9, 8))
	for it := 0; it < 600; it++ {
		x := make([][]uint16, 1+rng.IntN(7))
		for i := range x {
			if i > 0 && rng.IntN(7) == 0 {
				x[i] = x[rng.IntN(i)]
				continue
			}
			start := rng.IntN(300)
			size := rng.IntN(700)
			if it%10 == 0 {
				size += 32768
			}
			x[i] = all[start : start+size]
		}
		seeds = append(seeds, x)
	}
	a, b := 0, 0
	for _, x := range seeds {
		s, c := checkBalancedWide(t, x)
		a, b = a+s, b+c
	}
	if a == 0 || b == 0 {
		t.Fatal("missing extended headers")
	}
	t.Logf("%d inputs, selected %d wide starts and %d wide changes", len(seeds), a, b)
}
