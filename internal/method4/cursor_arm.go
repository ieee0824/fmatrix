//go:build arm.6 && armprobe && !purego

package method4

import "fmatrix/internal/blockdot"

type regCursor struct{ *blockdot.Cursor4 }

func (p regCursor) Mul4(dst []int32, b []int8, w []uint32) error {
	return p.MulReg4(dst, b, w)
}

func registerCursor(p *blockdot.Cursor4) (Plan, error) {
	return regCursor{p}, nil
}
