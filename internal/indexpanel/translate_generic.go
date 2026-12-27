//go:build (!armprobe || translateprobe) && (purego || !arm64)

package indexpanel

func (p *TranslatePlan) nativeTranslate(dst []int32, b []int8) bool { return false }
