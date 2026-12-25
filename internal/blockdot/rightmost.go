//go:build armprobe || chainbench

package blockdot

// rightSlots accepts distinct slots in DECREASING order. Before adding
// u, at most eleven unmatched slots can lie between u and u+255. See
// docs/RIGHTMOST.md. Removal of expired slots does not mean loss of
// coefficients: the emitter starts with a full copy of the support mask
// and clears only those eight bits that it actually encodes.
type rightSlots struct {
	pos [12]uint32
	n   int
}

// If u can lead an octet, take the componentwise rightmost such octet.
// When out is nil only the new state is needed, for sizing the stream.
func (q *rightSlots) take(u uint32, out *[8]uint32) bool {
	z := &q.pos
	drop := 0
	for drop < q.n && z[drop]-u >= 256 {
		drop++
	}
	if drop > 0 {
		q.n = copy(z[:], z[drop:q.n])
	}
	z[q.n] = u
	q.n++
	n := q.n
	if n < 8 || z[n-2]-u >= 64 || z[n-4]-u >= 128 {
		return false
	}

	// The largest four fit the 8-bit displacements. For the next
	// pair, skip slots beyond 127. Skip again for the 6-bit field.
	j := 4
	for z[j]-u >= 128 {
		j++
	}
	i := j + 2
	for z[i]-u >= 64 {
		i++
	}
	if out != nil {
		*out = [8]uint32{u, z[i], z[j+1], z[j], z[3], z[2], z[1], z[0]}
	}
	// Preserve descending order in the at most four unused slots.
	q.n = 0
	if n != 8 {
		q.n = copy(z[:], z[4:j])
		q.n += copy(z[q.n:], z[j+2:i])
		q.n += copy(z[q.n:], z[i+1:n-1])
	}
	return true
}
