//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/internal/rankpack"
	"fmatrix/internal/scanbound"
)

const boundMagic = 0x31444e42 // BND1

// All plans use the same expanded list of signed updates. This experiment
// counts execution of P(TB), not generation of the TB table or packed decode.
type scanUpdate struct {
	row, seed int // -1 starts from zero, -2 continues, >=0 reloads a prior output.
	drop, add []uint32
}

func without(a, b []uint32) []uint32 {
	var diff []uint32
	for _, x := range a {
		for len(b) > 0 && b[0] < x {
			b = b[1:]
		}
		if len(b) == 0 || b[0] != x {
			diff = append(diff, x)
		}
	}
	return diff
}

//go:noinline
func runUpdates(out, sums [][4]int32, ops []scanUpdate) {
	var v [4]int32
	for _, op := range ops {
		if op.seed == -1 {
			v = [4]int32{}
		} else if op.seed >= 0 {
			v = out[op.seed]
		}
		for _, t := range op.drop {
			w := sums[t]
			v[0] -= w[0]
			v[1] -= w[1]
			v[2] -= w[2]
			v[3] -= w[3]
		}
		for _, t := range op.add {
			w := sums[t]
			v[0] += w[0]
			v[1] += w[1]
			v[2] += w[2]
			v[3] += w[3]
		}
		out[op.row] = v
	}
}

func boundCase(pos uintptr, m, classes, refs int, reverse bool) bool {
	lengths := region[uint32](pos, m)
	pos += uintptr(m) * 4
	flat := region[uint32](pos, refs)
	pos += uintptr(refs) * 4
	sums := region[[4]int32](pos, classes)
	want := region[[4]int32](pos+uintptr(classes)*16, m)
	rows := make([][]uint32, m)
	steps := make([]scanbound.Step, m)
	for i, n := range lengths {
		if n > 65535 || n > uint32(len(flat)) {
			return false
		}
		rows[i] = flat[:n]
		for j, x := range rows[i] {
			if x >= uint32(classes) || j > 0 && x <= rows[i][j-1] {
				return false
			}
		}
		flat = flat[n:]
		steps[i].Degree = uint16(n)
		if i > 0 {
			steps[i].Drop = uint16(len(without(rows[i-1], rows[i])))
			steps[i].Add = uint16(len(without(rows[i], rows[i-1])))
		}
	}
	if len(flat) != 0 {
		return false
	}
	// Only planning costs here. The six unrestricted policies below are
	// the ones actually executed and instrumented.
	curve := scanbound.BudgetCosts(steps, 16)
	for _, k := range [...]int{1, 3, 12} {
		entry := curve[min(k, m)-1]
		more := curve[min(k+(k+2)/3, m)-1]
		put(uint32(entry.Free))
		put(uint32(entry.End))
		put(uint32(more.End))
	}
	for _, limits := range [][]uint32{{3, 7, 15}, {63, 127, 127, 255, 255, 255, 255}} {
		count := 0
		for _, row := range rows {
			count += len(rankpack.PackDistances(row, limits))
		}
		put(uint32(count))
	}
	out := make([][4]int32, m)
	for j := 0; j < 6; j++ {
		mode := j
		if reverse {
			mode = 5 - j
		}
		plan := scanbound.Solve(steps, mode >= 3, mode%3-1)
		ops := make([]scanUpdate, 0, m)
		reads, reloads := 0, 0
		for _, s := range plan.Spans {
			u := s.Root
			ops = append(ops, scanUpdate{u, -1, nil, rows[u]})
			reads += len(rows[u])
			for _, step := range []int{-1, 1} {
				for i := u + step; i >= s.Lo && i <= s.Hi; i += step {
					from, to := rows[i-step], rows[i]
					minus, plus := without(from, to), without(to, from)
					reads += len(minus) + len(plus)
					seed := -2
					if i == u+1 && u > s.Lo {
						seed = u
						reloads++
					}
					ops = append(ops, scanUpdate{i, seed, minus, plus})
				}
			}
		}
		if len(ops) != m || plan.Cost > 1<<32-1 {
			return false
		}
		for i, v := range want {
			out[i][0] = ^v[0]
		}
		start()
		runUpdates(out, sums, ops)
		end()
		for i, v := range want {
			if out[i] != v {
				return false
			}
		}
		put(uint32(plan.Cost))
		put(uint32(reads))
		put(uint32(reloads))
		put(uint32(len(plan.Spans)))
	}
	return true
}

func boundCases(header []uint32) bool {
	if header[1] < 4 || header[1] > 0x06000000/4 || header[3] > 1 {
		return false
	}
	p := region[uint32](inputAddr, int(header[1]))[4:]
	for i := uint32(0); i < header[2]; i++ {
		reset()
		if len(p) < 4 {
			return false
		}
		n, m, c, r := p[0], p[1], p[2], p[3]
		if m == 0 || m > 65536 || c > 65536 || r > uint32(len(p)) || n != 4+5*m+4*c+r || n > uint32(len(p)) {
			return false
		}
		if !boundCase(inputAddr+uintptr(int(header[1])-len(p)+4)*4, int(m), int(c), int(r), header[3] == 1) {
			return false
		}
		p = p[n:]
	}
	return len(p) == 0
}
