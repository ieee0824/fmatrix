//go:build !chainbench && !armprobe

package blockdot

import "fmatrix/rowspan"

func (*sparseEncoding) finish() {}

// No public format replaces the count word. A build without the
// experimental codecs always passes nil as the encoding.
func (*sparseEncoding) measure(*slotMask, []rowspan.Run, int, int) (uint32, int, int) {
	panic("blockdot: experimental encoding disabled")
}
