//go:build !arm64 || purego

package tritcarry

func repair28Masks(z []int8, out []uint64) {
	for i := range out {
		var mask uint64
		for j, x := range z[i*64 : (i+1)*64] {
			if low28Exception[byte(x)] {
				mask |= 1 << uint(j)
			}
		}
		out[i] = mask
	}
}
