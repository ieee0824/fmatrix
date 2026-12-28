//go:build arm.6 && armprobe && quadsprobe && !zeroprobe && !purego

package indexpanel

import "unsafe"

var quadsChecked bool

// Exercise each possible suffix, long loops and both boundary IDs
// before starting the QEMU regions. Empty rows bracket repeated terms.
func CheckQuadsARM() bool {
	if quadsChecked {
		return true
	}
	quadsChecked = checkQuadScans(quadScans[:], true)
	return quadsChecked
}

func checkQuadScans(scans []func(*int32, *byte, *uint32, *uint32, int), original bool) bool {
	var table [514]uint32
	w := table[:]
	if uintptr(unsafe.Pointer(&table[0]))&7 != 0 {
		w = w[1:]
	}
	for j := range 255 {
		putRoundEntry(w, j, codeInput([]int8{-128, 127, int8(j), int8(254 - j)}, 0, false))
	}
	putRoundEntry(w, 255, codeInput([]int8{1, 2, -3, -4}, 0, false))
	const m = 131
	raw := make([]byte, m+128*129/2)
	want := make([]int32, 4*m)
	for row, at := 0, 0; row < m; row++ {
		n := max(0, row-1)
		if row == m-1 {
			n = 0
		}
		raw[at] = byte(n)
		at++
		sum := [4]int32{1, 2, -3, -4}
		for j := range n {
			id := byte(j * 2)
			raw[at] = id
			at++
			sum[0] -= 128
			sum[1] += 127
			sum[2] += int32(int8(id))
			sum[3] += int32(int8(254 - id))
		}
		copy(want[4*row:], sum[:])
	}
	for id, fn := range scans {
		mode := QuadsPrime
		if original {
			mode = QuadsMode(id)
		}
		p := quadStream(raw, 0, m, mode)
		out := make([]int32, 4*m+2)
		for i := range out {
			out[i] = -123456789
		}
		fn(&out[1], &p.data[0], &w[0], &w[510], len(p.data))
		if out[0] != -123456789 || out[4*m+1] != -123456789 {
			return false
		}
		for j, z := range want {
			if out[j+1] != z {
				return false
			}
		}
	}
	return true
}
