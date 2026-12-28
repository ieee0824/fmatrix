package trittail

// These are retired instruction positions in the four handwritten A64
// functions, including their own argument loads and returns. The surrounding
// Go control flow, cache effects and instruction latency are not modelled.
// Other CPUs use the same deterministic policy so plans are reproducible.
var ternaryCost = [...]int{0, 12, 26, 47, 106, 270}
var binaryCost = [...]int{0, 12, 20, 28, 37}

func directCost(m, k int) int {
	tail := k & 3
	setup := 17 + [...]int{0, 3, 4, 7}[tail]
	row := 15 + 24*(k/16) + [...]int{0, 6, 11, 17}[(k/4)%4]
	if tail != 0 {
		row += 5
	}
	return setup + row*m
}

func stageCost(m, n int, mode format, previous, final, mixed bool) int {
	// count includes only fully ternary groups in a mixed last pass.
	fixed := 15
	if mode == five {
		fixed += 2
	}
	row := 3*n + 2
	if previous {
		row += 2
	}
	if final {
		row++
	}
	if mixed {
		row += 7
		fixed += 1 + [...]int{0, 6, 6, 2, 0, 0, 4}[n] + 2
	} else {
		fixed += [...]int{0, 6, 8, 2, 10, 12, 4, 12}[n] + 2
		if n <= 3 || n == 6 {
			fixed++
		}
	}
	return fixed + m*row
}

func (l layout) cost(m, k int) int {
	tail := k - l.width*(l.groups-1)
	if l.mode == direct {
		return directCost(m, k)
	}
	if l.mode == masks {
		passes := (l.groups + l.step - 1) / l.step
		return binaryCost[4]*(l.groups-1) + binaryCost[tail] + 10*passes + m*10*(l.groups+passes)
	}
	right := ternaryCost[l.width] * (l.groups - 1)
	if l.mixed {
		right += binaryCost[tail] + 3
	} else {
		right += ternaryCost[tail]
	}
	// All preceding scans have the same width, with one initial partial
	// write and, if needed, several updates. The final scan expands to int32.
	last := (l.groups-1)%l.step + 1
	prev := (l.groups - 1) / l.step
	if l.extra {
		prev--
		last += l.step
	}
	if l.mixed {
		last--
	}
	scan := stageCost(m, last, l.mode, prev != 0, true, l.mixed)
	if prev != 0 {
		scan += stageCost(m, l.step, l.mode, false, false, false)
		scan += (prev - 1) * stageCost(m, l.step, l.mode, true, false, false)
	}
	return right + scan
}
