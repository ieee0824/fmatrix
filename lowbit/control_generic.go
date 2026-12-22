//go:build benchcontrol && (!arm64 || purego)

package lowbit

func (p *Extracted) direct(c []int32, b *Right, scaled bool) bool { return false }
func (p *Extracted) expand(x []int8) bool                         { return false }
