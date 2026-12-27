//go:build !armprobe || recutprobe

package indexpanel

// Control: substitute pairs of ordinary nonzero column IDs directly,
// without computing a tree, storing its metadata, or summing subtrees.
// 0 and 128 still spell zero. Use 129 for the last column when k=128.
// Allow up to 63 IDs/row on average so all public controls participate.
func (d *recutLearner) units(a []int8, m, k int) bool {
	d.at = make([]int, m)
	d.rows = make([]byte, 64*m)
	off := 0
	for i := range m {
		if off == len(d.rows) {
			return false
		}
		d.at[i] = off
		off++
		for j, x := range a[i*k : (i+1)*k] {
			if x == 0 {
				continue
			}
			if off == len(d.rows) || off-d.at[i] >= 128 {
				return false
			}
			id := byte(j + 1)
			if id == 128 {
				id = 129
			}
			d.rows[off] = id
			off++
		}
		d.rows[d.at[i]] = byte(off - d.at[i] - 1)
	}
	return true
}

func recutInputs(w []uint32, b []int8) {
	k := len(b) / 4
	for j := range min(k, 127) {
		putRoundEntry(w, j+1, codeInput(b, j, false))
	}
	if k == 128 {
		putRoundEntry(w, 129, codeInput(b, 127, false))
	}
	for _, v := range [...]int{0, 128, 256, 257} {
		putRoundEntry(w, v, 0)
	}
}
