//go:build !armprobe && !purego

package indexpanel

//go:noescape
func joinedLanes(dst *int32, data *byte, work *uint32, rows, layout int, starts *byte)

func (p *JoinedHoles) scan(dst []int32, w []uint32) int {
	done := p.h.m / 8 * 8
	if done > 0 {
		joinedLanes(&dst[0], &p.h.data[0], &w[0], done, int(p.layout), &joinedStarts[0])
	}
	return done
}
