package main

import (
	"encoding/csv"
	"fmt"
)

// Exact independent optimum for a positive-weight 3x3 binary table.
// Anchor the first row at zero. An optimal agreement graph is connected,
// so a row potential is the sum of at most two differences in {-1,0,1}.
// For each of 25 row choices optimize all columns independently.
func exact3(z []int64, l, r []uint64) (uint64, bool) {
	best := ^uint64(0)
	unique := false
	for x := -2; x <= 2; x++ {
		for y := -2; y <= 2; y++ {
			u := [3]int{0, x, y}
			var loss uint64
			single := true
			for j := range 3 {
				var bins [6]uint64
				for i := range 3 {
					bins[2+int(z[i*3+j])-u[i]] += l[i]
				}
				var highest uint64
				ties := 0
				for _, v := range bins {
					if v > highest {
						highest, ties = v, 1
					} else if v == highest {
						ties++
					}
				}
				single = single && ties == 1
				loss += (l[0] + l[1] + l[2] - highest) * r[j]
			}
			if loss < best {
				best, unique = loss, single
			} else if loss == best {
				unique = false
			}
		}
	}
	return best, unique
}

type auditStats struct {
	total, exact, global, certified, unique, rare           int
	balancedExact, reverseWins, columnsBeatFour, ratioCases int
	worstNumerator, worstDenominator                        uint64
}

func auditTables() (auditStats, error) {
	a := auditStats{worstDenominator: 1}
	for mask := range 512 {
		z := make([]int64, 9)
		for k := range z {
			z[k] = int64((mask >> k) & 1)
		}
		for weights := range 64 {
			l, r := ones(3), ones(3)
			for i := range 3 {
				l[i] += uint64(2 * ((weights >> i) & 1))
				r[i] += uint64((weights >> (i + 3)) & 1)
			}
			p, err := denseProblem(l, r, z)
			if err != nil {
				return a, err
			}
			best, unique := exact3(z, l, r)
			t := p.solve()
			status := t.certificate(p.total)
			if t.weight < best || status != "open" && t.weight != best ||
				status == "unique" && !unique || best == 0 && t.weight != 0 {
				return a, fmt.Errorf("invalid certificate: mask=%d weights=%d selected=%d exact=%d status=%s",
					mask, weights, t.weight, best, status)
			}
			b := p.balanced(t)
			flag := b.certificate(p.total)
			cols := p.candidate("columns")
			if b.weight < best || b.weight > cols.weight || b.weight > t.weight ||
				flag != "open" && b.weight != best || flag == "unique" && !unique {
				return a, fmt.Errorf("invalid balanced result: mask=%d weights=%d", mask, weights)
			}
			if b.weight == best {
				a.balancedExact++
			}
			if b.weight < t.weight {
				a.reverseWins++
			}
			if cols.weight < t.weight {
				a.columnsBeatFour++
			}
			a.total++
			if t.weight == best {
				a.exact++
			}
			if t.rowMax+t.colMax <= p.total/2 {
				a.global++
			}
			if status != "open" {
				a.certified++
			}
			if status == "unique" {
				a.unique++
			}
			v := p.candidate("keep").weight
			// Only tiny instances here. General ratios need wider
			// cross products at the largest supported masses.
			if 2*v < p.total {
				a.ratioCases++
				if t.weight*(p.total-2*v) > best*(p.total+2*v) || b.weight*(p.total-2*v) > best*p.total {
					return a, fmt.Errorf("density ratio at mask=%d weights=%d", mask, weights)
				}
			}
			if v <= p.total/8 {
				a.rare++
				if 3*t.weight > 5*best || 3*b.weight > 4*best {
					return a, fmt.Errorf("rare-case ratio at mask=%d weights=%d", mask, weights)
				}
			}
			if best != 0 && t.weight*a.worstDenominator > best*a.worstNumerator {
				a.worstNumerator, a.worstDenominator = t.weight, best
			}
		}
	}
	return a, nil
}

func writeAudit(out *csv.Writer) error {
	a, err := auditTables()
	if err != nil {
		return err
	}
	if err := out.Write([]string{"cases", "optimal_results", "global_certificates", "edge_certificates",
		"unique_certificates", "rare_cases", "worst_numerator", "worst_denominator",
		"balanced_optimal", "reverse_wins", "columns_beat_four", "ratio_cases"}); err != nil {
		return err
	}
	return write(out, a.total, a.exact, a.global, a.certified, a.unique, a.rare, a.worstNumerator, a.worstDenominator,
		a.balancedExact, a.reverseWins, a.columnsBeatFour, a.ratioCases)
}
