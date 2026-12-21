//go:build arm.6 && !purego

package fmatrix

//go:noescape
func vfp2x4(c, a, b *float32, k, stride int)
func panelProduct(c, a, b []float32, h, k, width, stride int) {
	if width != 8 {
		panelGo(c, a, b, h, k, width, stride)
		return
	}
	i := 0
	for ; i+1 < h; i += 2 {
		vfp2x4(&c[i*stride], &a[i*k], &b[0], k, stride*4)
		vfp2x4(&c[i*stride+4], &a[i*k], &b[4], k, stride*4)
	}
	if i < h {
		panelGo(c[i*stride:], a[i*k:], b, 1, k, width, stride)
	}
}
func product(c, a, b []float32, m, k, n int, _ policy) {
	var w Workspace
	w.Mul(c, a, b, m, k, n)
}
