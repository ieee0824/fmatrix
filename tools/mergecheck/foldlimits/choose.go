package main

import "fmt"

// Find one signed zero relation per four consecutive columns. The
// generator is not consulted. Reject absent and ambiguous relations.
func relations(a columns) ([]int64, error) {
	if len(a)%4 != 0 {
		return nil, fmt.Errorf("incomplete group of four")
	}
	s := make([]int64, len(a))
	for lo := 0; lo < len(a); lo += 4 {
		n := 0
		for mask := 0; mask < 8; mask++ {
			sign := [4]int64{1, 1, 1, 1}
			for j := 1; j < 4; j++ {
				if (mask>>(j-1))&1 != 0 {
					sign[j] = -1
				}
			}
			if sign[1]+sign[2]+sign[3] == -3 {
				for j := range sign {
					sign[j] = -sign[j]
				}
			}
			valid := true
			for i := range a[lo] {
				var sum int64
				for j, z := range sign {
					sum += z * a[lo+j][i]
				}
				if sum != 0 {
					valid = false
					break
				}
			}
			if valid {
				n++
				copy(s[lo:], sign[:])
			}
		}
		if n != 1 {
			return nil, fmt.Errorf("block %d has %d signed relations up to sign", lo/4, n)
		}
	}
	return s, nil
}

type residual struct {
	left, at, neg int
	base          int64
}

// Retaining just the last exception suffices when the winner has at
// most one. Charge the actual sign flips for *both* candidate scans.
func inspect(v, sign []int64) residual {
	best := residual{at: -1}
	for lo := 0; lo < len(v); lo += 4 {
		var z [4]int64
		for i := range z {
			z[i] = v[lo+i]
			if sign[lo+i] < 0 && z[i] != 0 {
				z[i] = -z[i]
				best.neg++
			}
		}
		var mode int64
		count := 0
		for _, a := range z {
			n := 0
			for _, b := range z {
				if a == b {
					n++
				}
			}
			if n > count {
				count, mode = n, a
			}
		}
		for i, a := range z {
			if a != mode {
				best.left++
				best.at, best.base = lo+i, mode
			}
		}
	}
	return best
}

// A column containing c=1 costs no product for that coefficient.
// Reuse each of the remaining scalar products across all its rows.
func scatter(a columns, at int, z int64, want []int64, t int, w *work) error {
	out := make([]int64, len(want))
	if at >= 0 && z != 0 {
		var seen [8]bool
		var values [8]int64
		for i, c := range a[at] {
			if !seen[c] {
				values[c] = z
				if c != 1 {
					values[c] *= c
					w.products++
				}
				seen[c] = true
			}
			out[i] = values[c]
		}
	}
	return equal(out, want, "direct", t)
}

// Only the reference check receives want. The choice uses the two
// candidate orders and their input values, with no star labels.
func choose(orders [2]order, counts [2][]work, want columns) (work, work, error) {
	var selected, corrected work
	var signs [2][]int64
	for i, ord := range orders {
		var err error
		signs[i], err = relations(ord.a)
		if err != nil {
			return work{}, work{}, err
		}
	}
	for t := range want {
		score := [2]residual{
			inspect(orders[0].x[t], signs[0]),
			inspect(orders[1].x[t], signs[1]),
		}
		k := 0
		if score[1].left < score[0].left {
			k = 1
		}
		r := score[k]
		if r.left > 1 {
			return work{}, work{}, fmt.Errorf("column %d has %d residual entries", t, r.left)
		}
		neg := score[0].neg + score[1].neg
		selected.add(counts[k][t])
		selected.neg += neg
		corrected.fold += counts[k][t].fold
		corrected.neg += neg
		var z int64
		if r.left != 0 {
			z = orders[k].x[t][r.at]
			if r.base != 0 {
				if signs[k][r.at] < 0 {
					z += r.base
				} else {
					z -= r.base
				}
				corrected.adjust++
			}
		}
		if err := scatter(orders[k].a, r.at, z, want[t], t, &corrected); err != nil {
			return work{}, work{}, err
		}
	}
	return selected, corrected, nil
}
