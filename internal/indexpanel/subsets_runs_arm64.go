//go:build !armprobe && !purego

package indexpanel

//go:noescape
func runFill(out, low, high, ordered *uint32, order *byte, n int, cmd *uint32, count int)

func runFillNative(out, low, high, ordered []uint32, order []byte, cmd []uint32) bool {
	runFill(&out[0], &low[0], &high[0], &ordered[0], &order[0], len(order), &cmd[0], len(cmd))
	return true
}
