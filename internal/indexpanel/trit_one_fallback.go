//go:build (!arm.6 || purego) && (!armprobe || (onecolprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (p *Trit) rawOneNative([]int32, []int8) bool { return false }
