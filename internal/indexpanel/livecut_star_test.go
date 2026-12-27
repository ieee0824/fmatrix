//go:build !armprobe

package indexpanel

import "testing"

// Star from tools/exploration/rivals/seventeenth/build/REDUCE.md.
// The row IDs of the real compiler, including both padding slots, are
// part of the test. We never substitute abstract IDs for those bytes.
func liveStar(t *testing.T, blocks int) ([]int8, *LiveCutPlan) {
	t.Helper()
	m, k := 102*blocks, 1+14*blocks
	a := make([]int8, m*k)
	row := 0
	for block := range blocks {
		var count [14]int
		put := func(j int) {
			a[row*k+1+14*block+j] = 1
			count[j]++
		}
		for i, triple := range [4][3]int{{0, 1, 2}, {0, 1, 3}, {0, 2, 4}, {1, 3, 5}} {
			for j := range 2 {
				for _, v := range triple {
					put(v)
				}
				put(6 + 2*i + j)
				row++
			}
		}
		for j := range count {
			for count[j] < 9 {
				put(j)
				row++
			}
		}
	}
	p, err := PackLiveCut(a, m, k, RecutTwo, true)
	if err != nil || row != m || !p.Encoded() || p.Width() != 2 || !p.Common() || p.Rules() != 7*blocks || p.data[livePos] != byte(k-1) || p.start() != liveHeader+2*(k-1) {
		t.Fatalf("unexpected greedy star for %d blocks: %v", blocks, err)
	}
	return a, p
}

func TestLiveStarFixedFinalSlots(t *testing.T) {
	for _, n := range []int{1, 9} {
		a, p := liveStar(t, n)
		liveBasis(t, p, a)
		start := p.start()
		rows := p.data[start+3*p.Rules():]
		cur := p.data[liveHeader:start]
		var slot [128]byte
		used := [256]bool{0: true, 128: true}
		for i := 0; i < len(cur); i += 2 {
			slot[cur[i+1]] = cur[i]
			used[cur[i]] = true
		}
		for _, v := range rows {
			used[v] = true
		}
		var spare []byte
		for j, busy := range used {
			if !busy {
				spare = append(spare, byte(j))
			}
		}
		if len(spare) < 2 {
			t.Fatal("need two temporary names")
		}
		x, y := spare[0], spare[1]
		q := *p
		q.data = append([]byte(nil), p.data[:start]...)
		for block := range n {
			names := slot[1+14*block : 1+14*(block+1)]
			var dst [4]byte
			for j := range 8 {
				i := 2 * (block*102 + j)
				u, v := rows[i], rows[i+1]
				if u != names[6+j] {
					u, v = v, u
				}
				if u != names[6+j] || (j%2 == 1 && v != dst[j/2]) {
					t.Fatal("wrong terminal", block, j)
				}
				dst[j/2] = v
			}
			q.data = append(q.data,
				x, names[0], names[2], y, names[1], names[3],
				dst[0], x, names[1], dst[1], y, names[0],
				dst[2], x, names[4], dst[3], y, names[5])
		}
		q.data[9] = byte(6 * n)
		q.data = append(q.data, rows...)
		if q.Rules() != 6*n || q.Bytes() != p.Bytes()-3*n {
			t.Fatal("rewrite size")
		}
		liveBasis(t, &q, a)
	}
}
