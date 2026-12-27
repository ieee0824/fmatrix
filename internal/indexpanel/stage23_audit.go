//go:build armprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe && !zeroprobe

package indexpanel

func (p *Rows23Plan) AuditPred23() uint32 {
	hash := uint32(2166136261)
	for _, v := range p.code {
		hash = (hash ^ uint32(v)) * 16777619
	}
	return hash
}
