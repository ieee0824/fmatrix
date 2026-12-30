//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe)

package indexpanel

// A child is addressed by its old ID and the next eight bits. Each
// occupied entry stores the exact key and a nonzero ID, not a fingerprint.
// Bound the probes so a collision storm simply retries bit by bit.
// parent[v] restores the old partition even at the 257th child.
func jumpByte(rows []peelMask, code []byte, k, j int) int {
	var slots [1024]uint32
	var parent [256]byte
	word, shift := j>>5, j&31
	other, split := ((j+7)%k)>>5, min(32-shift, k-j)
	n := 0
	for i, x := range rows {
		prev := code[i]
		b := byte(x[word]>>shift | x[other]<<split)
		key := uint32(prev)<<8 | uint32(b)
		s := (key * 0x9e3779b9) >> 22
		key <<= 16
		remaining := 16
		for {
			v := slots[s]
			if v != 0 && v&0xffff0000 == key {
				code[i] = byte(v - 1)
				break
			}
			if v == 0 && n < 256 {
				parent[n] = prev
				code[i] = byte(n)
				n++
				slots[s] = key | uint32(n)
				break
			}
			remaining--
			if v == 0 || remaining == 0 {
				for h, v := range code[:i] {
					code[h] = parent[v]
				}
				return 0
			}
			s = (s + 1) & 1023
		}
	}
	return n
}

// The least differing bit of any two rows still in the same group
// is the first column that can refine it. Without such a bit the
// intersections are already the exact terms, with no residual.
// Comparing each incoming bit to the running AND detects precisely
// the columns that contain both bit values in some class.
func jumpMeet(rows []peelMask, code []byte, reps *[256]peelMask) peelMask {
	var diff peelMask
	next := 0
	for i, x := range rows {
		u := code[i]
		if int(u) == next {
			reps[u] = x
			next++
			continue
		}
		t := reps[u]
		diff[0] |= x[0] ^ t[0]
		diff[1] |= x[1] ^ t[1]
		diff[2] |= x[2] ^ t[2]
		diff[3] |= x[3] ^ t[3]
		reps[u] = peelMask{x[0] & t[0], x[1] & t[1], x[2] & t[2], x[3] & t[3]}
	}
	return diff
}

// Use the order of first occurrences. Remaining columns are scanned
// cyclically. A final short jump may wrap into the processed prefix:
// all its extra bits are already constant within every current class.
func jumpTake(rows []peelMask, active peelMask, k, start int, steps, skip bool) (peelTable, peelMask) {
	code := make([]byte, len(rows))
	var reps [256]peelMask
	q, d := 1, 0
	diff := active
	for {
		for d < k && diff.bit((start+d)%k) == 0 {
			d++
		}
		if d >= k {
			break
		}
		j := (start + d) % k
		if q == 1 {
			q = panelPrefix(rows, code, k, j)
			d += 8
		} else if steps {
			n := jumpByte(rows, code, k, j)
			if n != 0 {
				q = n
				d += 8
			} else {
				end := min(k, d+8)
				for ; d < end && q < 256; d++ {
					col := (start + d) % k
					if diff.bit(col) == 0 {
						continue
					}
					r := peelRefine(rows, code, col)
					if r == 0 {
						diff = jumpMeet(rows, code, &reps)
						return jumpFinish(rows, code, q, &reps, diff)
					}
					q = r
				}
			}
		} else {
			n := peelRefine(rows, code, j)
			if n == 0 {
				break
			}
			q = n
			d++
		}
		if skip {
			diff = jumpMeet(rows, code, &reps)
			if diff == (peelMask{}) {
				break
			}
		}
		if q == 256 {
			break
		}
	}
	if !skip {
		diff = jumpMeet(rows, code, &reps)
	}
	return jumpFinish(rows, code, q, &reps, diff)
}

func jumpFinish(rows []peelMask, code []byte, q int, reps *[256]peelMask, diff peelMask) (peelTable, peelMask) {
	terms := make([]peelMask, q)
	copy(terms, reps[:q])
	// Each residual column is nonempty iff it varied within a group.
	if diff == (peelMask{}) {
		clear(rows)
	} else {
		for i, x := range rows {
			rows[i] = pairXor(x, reps[code[i]])
		}
	}
	return peelTable{terms, code}, diff
}

func jumpGroups(a []int8, m, k, start int, steps, skip bool, groups *[16]peelTable) (int, error) {
	rows, active, err := panelRows(a, m, k)
	if err != nil {
		return 0, err
	}
	for j := range k / 8 {
		groups[j], active = jumpTake(rows, active, k, start, steps, skip)
		if active == (peelMask{}) {
			return j + 1, nil
		}
	}
	return 0, ErrShape
}

// PackJump builds the same ordinary dictionaries as PackPanelPrefix
// with the multiplier packer and no Walsh transform. steps tries
// eight more columns per pass. skip omits every column already
// determined by the current ID, including a redundant suffix.
func PackJump(a []int8, m, k, start int, steps, skip bool) (*MendWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := jumpGroups(a, m, k, start, steps, skip, &groups)
	if err != nil {
		return nil, err
	}
	return panelFallback(groups[:n], m, k)
}
