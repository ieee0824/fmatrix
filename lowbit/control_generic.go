//go:build benchcontrol && (!arm64 || purego)

package lowbit

func (a *Left) MulSerial(c []int32, b *Right) error { return a.Mul(c, b) }

func (p *Extracted) direct(c []int32, b *Right, scaled bool) bool { return false }
func (p *Extracted) expand(x []int8) bool                         { return false }

func (a *Left) MulScalarTail(c []int32, x []int8) error { return a.MulVec(c, x) }

func (p *ScaledControl) native(dst []float32, x []int8) bool { return false }

func (s *ScaledLeft) variant(dst []float32, x []int8, mode int) bool { return false }

func (p *SegmentedLeft) shortNative(dst []float32, x []int8, limit int) bool { return false }

func (d *indexCursor) decodeRanks(out []int8, word bool)       { d.decodeGo(out) }
func (d *indexCursor) decodeControl(out []int8, original bool) { d.decodeGo(out) }
