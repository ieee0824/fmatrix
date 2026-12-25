//go:build armprobe || chainbench

package blockdot

// These two formats are A32-only experiments. The descriptor is derived
// from the privately built row plan. No branch offset comes from a caller.
const (
	JumpWords = Walk8 + 1
	JumpWalk  = JumpWords + 1
)

// One word covers the number of complete prefix groups and the entry
// into a straight-line list of eight 9-instruction word products.
func entryCode(c, n int, plain bool) uint32 {
	if n < 0 || c < 0 || 8*c+n > sliceSlots {
		panic("blockdot: entry length")
	}
	if c == 0 && n == 0 {
		return 0
	}
	q := (n + 7) / 8
	skip := 9 * (8*q - n)
	if plain {
		if c != 0 {
			panic("blockdot: unexpected prefix")
		}
		return uint32((q-1)*128 + 1 + skip)
	}
	if n > 116 {
		panic("blockdot: unbounded entry suffix")
	}
	return uint32((c+1)*1024 - 64*q + skip)
}

func entrySplit(tag int, plain bool) int {
	if tag == 0 {
		return 0
	}
	if plain {
		return ((tag>>7)+1)*8 - ((tag&127)-1)/9
	}
	c := (tag - 1) >> 10
	remaining := (c+1)*1024 - tag
	return c<<16 | (8*((remaining+63)>>6) - (tag&63)/9)
}

func (q *Octets4) convertEntries(plain bool) {
	extra := q.p.outside
	for i, d := range q.p.desc {
		n, next := nextCount(d, extra)
		if n != 0 {
			split := q.unpackCount(n)
			newTag := entryCode(split>>16, split&65535, plain)
			if d&denseFlag == 0 {
				q.p.desc[i] = newTag
			} else {
				extra[0] = newTag
			}
		}
		extra = next
	}
	if plain {
		q.mode = JumpWords
	} else {
		q.mode = JumpWalk
	}
}

// EntryCounts is not timed. Bucket i counts E mod 8 == i in nonempty
// sparse streams. Bucket 0 may contain prefix-only sections.
func (q *Octets4) EntryCounts() (hist [8]int) {
	extra := q.p.outside
	for _, d := range q.p.desc {
		n, next := nextCount(d, extra)
		extra = next
		if n != 0 {
			hist[q.unpackCount(n)&7]++
		}
	}
	return
}
