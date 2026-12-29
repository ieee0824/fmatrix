package factorgrid

// tallOrder is used only when rows > columns. First identify
// proportional columns. This scan need not expose any product.
// Ordered representatives of distinct cells are not required.
func (v view) tallOrder() []observation {
	n := v.cols
	code, head, next := make([]int, n), make([]int, n), make([]int, n)
	rep := make([]int, 1, n)
	for i := 1; i < v.rows && len(rep) < n; i++ {
		for j := range rep {
			head[j] = -1
		}
		rep = rep[:0]
		for y, cell := range code {
			s := v.ratio(i, y)
			k := head[cell]
			for k >= 0 && v.ratio(i, rep[k]).cmp(s) != 0 {
				k = next[k]
			}
			if k < 0 {
				k = len(rep)
				rep = append(rep, y)
				next[k], head[cell] = head[cell], k
			}
			code[y] = k
		}
	}
	// The fraction of maximizers multiplies across independent
	// factors. Count each distinct column only once.
	counts := make([]int, v.rows)
	start := make([]int, len(rep)+1)
	for i := 1; i < v.rows; i++ {
		hi := v.ratio(i, rep[0])
		count := 1
		for _, j := range rep[1:] {
			s := v.ratio(i, j)
			switch s.cmp(hi) {
			case 0:
				count++
			case 1:
				hi = s
				count = 1
			}
		}
		if count < len(rep) {
			counts[i] = count
			start[count]++
		}
	}
	total := 0
	for j := len(rep) - 1; j > 0; j-- {
		start[j], total = total, total+start[j]
	}
	out := make([]observation, total)
	for i, c := range counts {
		if c == 0 {
			continue
		}
		out[start[c]] = observation{row: i}
		start[c]++
	}
	return out
}
