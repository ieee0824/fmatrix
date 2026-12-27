//go:build (!armprobe || translateprobe) && (purego || (!arm64 && (!arm || !arm.6)))

package indexpanel

func (p *TranslatePlan) nativeTranslate(dst []int32, b []int8) bool { return false }
