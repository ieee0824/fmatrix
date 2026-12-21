//go:build (!arm && !arm64) || purego || (arm && !arm.6)

package fmatrix

func panelProduct(c, a, b []float32, h, k, width, stride int) { panelGo(c, a, b, h, k, width, stride) }
