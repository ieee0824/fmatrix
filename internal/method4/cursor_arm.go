//go:build arm.6 && armprobe && !purego

package method4

import "fmatrix/internal/blockdot"

func registerCursor(p *blockdot.Cursor4) (Plan, error) {
	return (*blockdot.RegisterCursor4)(p), nil
}

func autoCursor(p *blockdot.Cursor4) (Plan, error) {
	if p.PreferRegisterA32() {
		return registerCursor(p)
	}
	return p, nil
}
