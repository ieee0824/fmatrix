//go:build !armprobe || (octetprobe && (purego || !arm.6))

package indexpanel

func octetPrefix([]byte, []byte, bool) (int, uint32) { return 0, 0 }
