package main

import (
	"encoding/csv"
	"fmt"
)

type ringValue struct {
	value, cost int
}

// Evaluate four proportional leaves in their original two-level tree.
// Every node is oriented relative to its first column. A coefficient
// equal to its own negative carries no sign information.
func ringTree(x [4]int, sign, a, modulus int) ringValue {
	var leaf [4]ringValue
	for i, v := range x {
		leaf[i].value = a * v % modulus
	}
	join := func(i, j int, left, right ringValue) ringValue {
		minus := 2*a != modulus && ((sign>>i)^(sign>>j))&1 != 0
		cost := left.cost + right.cost
		if right.value != 0 && (left.value != 0 || minus) {
			cost++
		}
		if minus {
			right.value = -right.value
		}
		return ringValue{(left.value + right.value + modulus) % modulus, cost}
	}
	return join(0, 2, join(0, 1, leaf[0], leaf[1]), join(2, 3, leaf[2], leaf[3]))
}

func clade(w *csv.Writer) error {
	var total, better, equalCost [3]int
	for sign := 0; sign < 16; sign += 2 {
		for code := 0; code < 4096; code++ {
			var x [4]int
			nz := 0
			for j := range x {
				x[j] = (code >> (3 * j)) & 7
				if x[j] != 0 {
					nz++
				}
			}
			var before [4]ringValue
			for i := range before {
				before[i] = ringTree(x, sign, i+1, 8)
			}
			var after [3]ringValue
			for j := range after {
				after[j] = ringTree(x, sign, 1, 8>>j)
			}
			for set := 1; set < 16; set++ {
				nu := 2
				if set&5 != 0 {
					nu = 0
				} else if set&2 != 0 {
					nu = 1
				}
				p, joins := 0, 0
				for j, old := range before {
					if set&(1<<j) == 0 {
						continue
					}
					if old.value != (j+1)*after[nu].value%8 {
						return fmt.Errorf("coefficient %d: incorrect masked value at %d/%d/%d", j+1, sign, code, set)
					}
					joins += old.cost
					if j != 0 {
						p++
					}
				}
				mul := 0
				if after[nu].value != 0 {
					mul = p
				}
				if joins < after[nu].cost || nz*p < mul {
					return fmt.Errorf("cost increased at %d/%d/%d", sign, code, set)
				}
				total[nu]++
				if joins+nz*p == after[nu].cost+mul {
					equalCost[nu]++
				} else {
					better[nu]++
				}
			}
		}
	}
	if total[0]+total[1]+total[2] != 491520 || better[0]+better[1]+better[2] != 456392 {
		return fmt.Errorf("clade count mismatch: cases %v, strict %v", total, better)
	}
	if err := emit(w, "valuation", "aggregate_modulus", "instances", "strictly_cheaper", "same_cost"); err != nil {
		return err
	}
	for nu, n := range total {
		if err := emit(w, nu, 8>>nu, n, better[nu], equalCost[nu]); err != nil {
			return err
		}
	}
	return nil
}
