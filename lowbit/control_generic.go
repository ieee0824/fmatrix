//go:build benchcontrol && (!arm64 || purego)

package lowbit

func (a *Left) MulSerial(c []int32, b *Right) error { return a.Mul(c, b) }

func (p *Extracted) direct(c []int32, b *Right, scaled bool) bool { return false }
func (p *Extracted) expand(x []int8) bool                         { return false }
