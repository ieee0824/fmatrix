//go:build !armprobe || translateprobe

package indexpanel

func (p *TranslatePlan) nativeTranslate(dst []int32, b []int8) bool { return false }
