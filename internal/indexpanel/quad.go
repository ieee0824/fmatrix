//go:build !armprobe || holesprobe || quickprobe || statesprobe

package indexpanel

type quad [4]int64

func (q quad) lanes() uint64 {
	return uint64(uint16(q[0])) | uint64(uint16(q[1]))<<16 | uint64(uint16(q[2]))<<32 | uint64(uint16(q[3]))<<48
}
func (q quad) linear() int64 { return q[0] + q[1]<<16 + q[2]<<32 + q[3]<<48 }

func roundAdd(a, b uint64, scalar bool) uint64 {
	if scalar {
		return a + b
	}
	const lo = 0x0000ffff0000ffff
	return ((a&lo)+(b&lo))&lo | ((a&^lo)+(b&^lo))&^lo
}

func roundEntry(w []uint32, index int) uint64 {
	return uint64(w[2*index]) | uint64(w[2*index+1])<<32
}
func putRoundEntry(w []uint32, index int, v uint64) {
	w[2*index], w[2*index+1] = uint32(v), uint32(v>>32)
}

func roundBlockGo(w []uint32, seed uint64, deltas []uint64, scalar bool) {
	putRoundEntry(w, 0, seed)
	for j, d := range deltas {
		for i := range 1 << j {
			putRoundEntry(w, (1<<j)+i, roundAdd(roundEntry(w, i), d, scalar))
		}
	}
}

func projectStore(dst []int32, value uint64) {
	out := (*[4]int32)(dst)
	for j := range 4 {
		out[j] = int32(int16(value >> (16 * j)))
	}
}
