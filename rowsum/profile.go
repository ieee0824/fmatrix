package rowsum

// Upper bound the number of occurrences of shared additions in all
// output trees, and histogram the intersections of pairs of outputs.
// The other orientation supplies the capacities of representative
// pairs of inputs. Neither list of all squares nor a dense matrix of
// pair counts is needed.
type profile struct {
	occurrences int64
	pairs       []int64
	active      int
}

func sharedProfile(rows, atoms neighbours) profile {
	m, k := len(rows.offset)-1, len(atoms.offset)-1
	p := profile{pairs: make([]int64, k+1)}
	common := make([]int, m)
	capacity := make([]int, k)
	hist := make([]int, k+1)
	var touched []int
	for y := range m {
		row := rows.at(y)
		if len(row) == 0 {
			continue
		}
		p.active++
		touched = touched[:0]
		for _, x := range row {
			for _, z := range atoms.at(x) {
				if z == y {
					continue
				}
				if common[z] == 0 {
					touched = append(touched, z)
				}
				common[z]++
			}
		}
		for _, x := range row {
			limit := 1
			for _, z := range atoms.at(x) {
				limit = max(limit, common[z])
			}
			capacity[x] = limit
		}
		groups := 1 + blockBound(row, capacity, hist)
		p.occurrences += int64(len(row) - groups)
		for _, z := range touched {
			if z > y {
				p.pairs[common[z]]++
			}
			common[z] = 0
		}
	}
	return p
}

// At most one gate per representative pair maximizes this relaxation.
// Splitting uses of a pair over multiple gates can only cost more.
func (p profile) saved(dual profile) int64 {
	room := p.occurrences
	var gain int64
	for d := len(dual.pairs) - 1; d > 1 && room > 0; d-- {
		take := min(int64(d)*dual.pairs[d], room)
		gain += take - (take+int64(d)-1)/int64(d)
		room -= take
	}
	return gain
}

func profileLower(rows, atoms neighbours) int {
	f, r := sharedProfile(rows, atoms), sharedProfile(atoms, rows)
	return len(rows.to) - f.active - int(min(f.saved(r), r.saved(f)))
}
