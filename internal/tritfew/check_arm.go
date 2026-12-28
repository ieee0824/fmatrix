//go:build arm.6 && !purego

package tritfew

// CheckARM exercises all short dispatches with a nil table, then the
// eight partial banks and all dense fields with a guarded table.
func CheckARM() bool {
	const guard = 0x6f107cae
	for _, m := range []int{62, 146} {
		a := make([]int8, 128*m)
		for i := range m {
			row := a[128*i : 128*i+128]
			switch {
			case i < 62:
				for j := range i % 31 {
					row[(127-j*29)&127] = int8(1 - 2*(i/31))
				}
			case i < 118:
				bank, h := (i-62)/7, (i-62)%7
				for _, off := range []int{1, 2} {
					base := 16 * ((bank + off) % 8)
					for j := range 16 {
						row[base+j] = 1 - 2*int8((i+j)&1)
					}
				}
				for j := range h {
					at := 16*bank + [6]int{0, 3, 6, 8, 11, 14}[j]
					row[at] = -1
				}
			default:
				for j := range row {
					row[j] = int8(1 - 2*((i+j)&1))
					if (i+j/8)%4 == 0 {
						div := [8]int{1, 3, 9, 1, 3, 9, 1, 3}[j&7]
						row[j] = int8((i-118)/div%3) - 1
					}
				}
			}
		}
		p, e := Pack(a, m)
		if e != nil || p.table != (m > 62) {
			return false
		}
		s := p.Stats()
		if s.Short != 62 || m > 62 && (s.Partial != 56 || s.Dense != 28) {
			return false
		}
		dst := make([]int32, m+2)
		var right [131]int8
		var w [514]uint32
		var ref [512]uint32
		for off := range 4 {
			b := right[off : off+128]
			for j := range b {
				b[j] = int8(43*j + 91*off)
				if off == 0 {
					b[j] = -128
				}
				if off == 1 {
					b[j] = 127
				}
			}
			var work []uint32
			if p.table {
				work = w[1:513]
				buildGo(ref[:], b)
			}
			for j := range w {
				w[j] = guard
			}
			for j := range dst {
				dst[j] = guard
			}
			if !native(p, dst[1:m+1], b, work) || dst[0] != guard || dst[m+1] != guard ||
				w[0] != guard || w[513] != guard {
				return false
			}
			for j, v := range work {
				if v != ref[j] {
					return false
				}
			}
			for i := range m {
				var sum int32
				for j, x := range a[128*i : 128*i+128] {
					sum += int32(x) * int32(b[j])
				}
				if dst[1+i] != sum {
					return false
				}
			}
		}
	}
	return true
}
