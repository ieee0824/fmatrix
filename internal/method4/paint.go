//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6 && digitprobe && paintprobe))

package method4

import "fmatrix/internal/indexpanel"

var PaintNames = [...]string{"dense", "direct-or-csr", "lut4", "lut8", "pick24", "pick16", "plus16", "plus12", "pocket", "paint16", "paint12", "pick24-go", "pick16-go", "plus16-go", "plus12-go", "pocket-go", "paint16-go", "paint12-go"}

type paintVariant interface {
	Plan
	MulGo4([]int32, []int8, []uint32) error
}
type paintGo struct{ paintVariant }

func (p paintGo) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

// Experiment geometry only. The Go packers accept the group widths
// independently of the input data, including irregular row order.
func PreparePaint(id int, a []int8, m, k int) (Plan, error) {
	if id < 0 || id >= len(PaintNames) || k != 128 {
		return nil, indexpanel.ErrShape
	}
	if id < 4 {
		return PrepareDigit([...]int{0, 2, 4, 5}[id], a, m, k)
	}
	variant := (id - 4) % 7
	// Convert concrete types directly to Plan. An interface-to-interface
	// type assertion would consult the dynamic itab cache in the guest,
	// which enters at boot without Go's runtime initialization.
	const left, right = 64, 56
	switch variant {
	case 0, 1:
		p, err := indexpanel.PackPick(a, m, k, left, right, variant == 1)
		if err != nil {
			return nil, err
		}
		if id >= 11 {
			return paintGo{p}, err
		}
		return p, err
	case 2, 3:
		p, err := indexpanel.PackPlus(a, m, k, left, right, variant == 3)
		if err != nil {
			return nil, err
		}
		if id >= 11 {
			return paintGo{p}, err
		}
		return p, err
	case 4:
		p, err := indexpanel.PackPocket(a, m, k, left, right)
		if err != nil {
			return nil, err
		}
		if id >= 11 {
			return paintGo{p}, err
		}
		return p, err
	default:
		p, err := indexpanel.PackPaint(a, m, k, left, right, variant == 6)
		if err != nil {
			return nil, err
		}
		if id >= 11 {
			return paintGo{p}, err
		}
		return p, err
	}
}
