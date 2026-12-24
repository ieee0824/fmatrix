//go:build !arm || !arm.6 || purego

package blockdot

func product(a *Matrix, dst []int32, work []uint32, skip bool) {
	portable(a, dst, work, skip)
}

func indexProduct(a *Indexed, dst []int32, buf []uint32) {
	portableIndex(a, dst, buf)
}

func packSigned(dst []uint32, src []int8) bool {
	return signedTail(dst, src)
}
func uniformRight(dst []uint32, src []int8, _ bool) int32 {
	return uniformRightTail(dst, src)
}
func uniformProduct(a *Uniform, dst []int32, buf []uint32) {
	portableUniform(a, dst, buf)
}

func blockMask(src []int8) uint32                        { return portableMask(src) }
func bitmapProduct(a *Bitmap, dst []int32, buf []uint32) { portableBitmap(a, dst, buf) }

func productBand(a *Bands, dst []int32, x []int8, buf, indices []uint32, w, at int) {
	portableBand(a, dst, x, buf, indices, w, at)
}

func countNonzero(src []int8) int                      { return scalarNonzero(src) }
func emitCSR(dst []uint32, src []int8, shift uint) int { return scalarEmit(dst, src, 0, shift) }
func csrRow(row []uint32, x []int8) int32              { return scalarCSR(row, x) }

func nearPairs(x, y []int8, dst []uint32) { scalarPairs(x, y, dst) }
func nearRow(items, buf []uint32) int32   { return scalarNear(items, buf) }

func nearCount(src []int8, r int) int                      { return portableNearCount(src, r) }
func nearEmit(dst []uint32, src []int8, r int, shift uint) { portableNearEmit(dst, src, r, shift) }
