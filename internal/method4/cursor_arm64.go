//go:build chainbench && !purego

package method4

import "fmatrix/internal/blockdot"

// AArch64 already keeps the end condition in its own register.
func registerCursor(_ *blockdot.Cursor4) (Plan, error) {
	return nil, blockdot.ErrShape
}
