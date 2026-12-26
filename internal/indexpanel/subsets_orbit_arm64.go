//go:build !armprobe && !purego

package indexpanel

//go:noescape
func orbit32_0(out *uint32, b *int8, cols *byte, pivot *int8, bias int)

//go:noescape
func orbit32_1(out *uint32, b *int8, cols *byte, pivot *int8, bias int)

//go:noescape
func orbit36_0(out *uint32, b *int8, cols *byte, pivot *int8, bias int)

//go:noescape
func orbit36_1(out *uint32, b *int8, cols *byte, pivot *int8, bias int)

//go:noescape
func orbit40_0(out *uint32, b *int8, cols *byte, pivot *int8, bias int)

//go:noescape
func orbit40_2(out *uint32, b *int8, cols *byte, pivot *int8, bias int)

func orbitNative(id byte, w []uint32, b []int8, cols []byte, pivot byte, bias int) bool {
	switch id {
	case 0:
		orbit32_0(&w[0], &b[0], &cols[0], &b[4*int(pivot)], bias)
	case 1:
		orbit32_1(&w[0], &b[0], &cols[0], &b[4*int(pivot)], bias)
	case 2:
		orbit36_0(&w[0], &b[0], &cols[0], &b[4*int(pivot)], bias)
	case 3:
		orbit36_1(&w[0], &b[0], &cols[0], &b[4*int(pivot)], bias)
	case 4:
		orbit40_0(&w[0], &b[0], &cols[0], &b[4*int(pivot)], bias)
	case 5:
		orbit40_2(&w[0], &b[0], &cols[0], &b[4*int(pivot)], bias)
	default:
		panic("invalid orbit program")
	}
	return true
}
