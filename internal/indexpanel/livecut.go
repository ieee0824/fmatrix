//go:build !armprobe || livecutprobe

package indexpanel

// LiveCutPlan keeps the learned substitutions and the original bytes of
// every row. A short right-hand program replaces the explicit column tree.
// The only variable output of the compiler is data. No code is generated.
type LiveCutPlan struct {
	m, k     int
	data     []byte
	fallback *BinaryLUT
}

// Eight straight-line groups, count of substitutions, then their bodies.
// Width and the common-constant flag share the nonzero layout byte.
// The first five groups are (destination, source) byte pairs. The other
// three are one-byte lists. The constants are stored at slots 256,257.
const (
	livePos    = 1
	liveNeg    = 2
	livePlus   = 3
	liveMinus  = 4
	liveLink   = 5
	liveMirror = 6
	liveBase0  = 7
	liveBase1  = 8
	liveHeader = 11
	liveCommon = 8
)

func (p *LiveCutPlan) Bytes() int {
	if p.fallback != nil {
		return 1 + p.fallback.Bytes()
	}
	return len(p.data)
}
func (p *LiveCutPlan) WorkLen4() int {
	if p.fallback != nil {
		return p.fallback.WorkLen4()
	}
	return 516
}
func (p *LiveCutPlan) Width() int {
	if p.data[0] == 0 {
		return 0
	}
	return int(p.data[0]&7) - 1
}
func (p *LiveCutPlan) Rules() int {
	if p.fallback != nil {
		return 0
	}
	return int(p.data[9]) | int(p.data[10])<<8
}
func (p *LiveCutPlan) Encoded() bool { return p.fallback == nil }
func (p *LiveCutPlan) Common() bool  { return p.data[0]&liveCommon != 0 }
func (p *LiveCutPlan) start() int {
	a := p.data[:liveHeader]
	return liveHeader + 2*(int(a[1])+int(a[2])+int(a[3])+int(a[4])+int(a[5])) + int(a[6]) + int(a[7]) + int(a[8])
}

// A program is learned in order of birth. On the reverse walk, kill
// a destination before adding the two inputs. A rule can replace its
// own input, and 0 and 128 are regular names at variable width.
func liveInitial(rows, program []byte, width int) (need [256]bool) {
	if width > 0 {
		for _, s := range rows {
			need[s] = true
		}
		need[0], need[128] = false, false
	} else {
		for len(rows) > 0 {
			n := int(rows[0] & 127)
			for _, s := range rows[1 : 1+n] {
				need[s] = true
			}
			rows = rows[n+1:]
		}
	}
	for z := len(program) - 3; z >= 0; z -= 3 {
		d := program[z]
		if need[d] {
			need[d] = false
			need[program[z+1]], need[program[z+2]] = true, true
		}
	}
	return
}

type liveGroups struct {
	buf  [9][256]byte
	used [9]int
}

func (b *liveGroups) emit(op int, slot byte) {
	b.buf[op][b.used[op]] = slot
	b.used[op]++
}
func (b *liveGroups) pair(op int, slot, value byte) {
	b.emit(op, slot)
	b.emit(op, value)
}

func (b *liveGroups) units(k int, needed *[256]bool) {
	for col := range k {
		slot := byte(col + 1)
		if slot == 128 {
			slot = 129
		}
		if needed[slot] {
			b.pair(livePos, slot, byte(col))
		}
	}
}

// Orient the old tree away from any column constant across all rows.
// The old root path reverses. A global complement keeps the new root
// bit zero, so one base sum suffices. Neither step changes the set of
// transitions of a row, only their directions. Keep the old names.
func (b *liveGroups) tree(a []int8, cols, parents []byte, needed *[256]bool, rebase bool) bool {
	k := len(cols)
	root, flip := byte(0), byte(0)
	var common bool
	if rebase {
		var changes [128]int8
		for i := k; i < len(a); i += k {
			for j, x := range a[i : i+k] {
				changes[j] |= x ^ a[j]
			}
		}
		for j, c := range cols {
			if changes[c&127] == 0 {
				root, flip = byte(j), (byte(a[c&127])<<7)^(c&128)
				common = true
				break
			}
		}
	}
	var parent, edge, order, owner [128]byte
	var onPath [128]bool
	copy(parent[:], parents)
	for j := range k {
		edge[j] = byte(j) ^ flip
	}
	n := 0
	for x := root; ; {
		onPath[x] = true
		order[n] = x
		n++
		if x == 0 {
			break
		}
		y := parents[x]
		parent[y], edge[y] = x, (x|128)^flip
		x = y
	}
	for j := range k {
		if !onPath[j] {
			order[n] = byte(j)
			n++
		}
	}
	// In parent-first order, merge zero-transition edges. Their
	// columns still contribute to the nearest retained ancestor.
	for _, v := range order[:k] {
		c := cols[v] ^ flip
		if c >= 128 {
			b.emit(liveBase0, c&127)
		} else if !common {
			b.emit(liveBase1, c)
		}
		if v == root {
			continue
		}
		q := edge[v]
		if needed[q] || needed[q^128] {
			owner[v] = q
			b.pair(livePos+int(c>>7), q, c&127)
			if needed[q^128] {
				b.emit(liveMirror, q)
			}
		} else {
			t := owner[parent[v]]
			owner[v] = t
			if t != 0 {
				b.pair(livePlus+int(c>>7), t, c&127)
			}
		}
	}
	// Each retained subtree is ready by the time we visit its parent.
	for i := k - 1; i > 0; i-- {
		v := order[i]
		dst := owner[parent[v]]
		if dst != 0 && owner[v] != dst {
			b.pair(liveLink, dst, owner[v])
		}
	}
	return common
}

// PackLiveCut compiles only the initial terms actually read by the
// program. With rebase disabled the original root choice and scan are
// retained as a separate control.
func PackLiveCut(a []int8, m, k int, mode RecutMode, rebase bool) (*LiveCutPlan, error) {
	switch mode {
	case RecutMany, RecutThreeHits, RecutTwo, RecutThree, RecutUnitTwo, RecutUnitMany:
	default:
		return nil, ErrShape
	}
	p, err := PackRecutLists(a, m, k, mode)
	if err != nil {
		return nil, err
	}
	out := &LiveCutPlan{m: m, k: k}
	if !p.Encoded() {
		out.data = p.data
		out.fallback = p.fallback
		return out, nil
	}
	width, count := p.Width(), p.Rules()
	offset := p.countOffset() + 1
	if width != 0 {
		offset++
	}
	body := p.data[offset:]
	needed := liveInitial(body[3*count:], body[:3*count], width)
	var groups liveGroups
	common := rebase
	if mode >= RecutUnitMany {
		groups.units(k, &needed)
	} else {
		common = groups.tree(a, p.data[1:1+k], p.data[1+k:1+2*k], &needed, rebase)
	}
	size := liveHeader + len(body)
	for _, n := range groups.used {
		size += n
	}
	data := make([]byte, size)
	data[0] = byte(width + 1)
	if common {
		data[0] |= liveCommon
	}
	data[9], data[10] = byte(count), byte(count>>8)
	cursor := liveHeader
	for group := livePos; group <= liveBase1; group++ {
		n := groups.used[group]
		cursor += copy(data[cursor:], groups.buf[group][:n])
		if group <= liveLink {
			n /= 2
		}
		data[group] = byte(n)
	}
	copy(data[cursor:], body)
	out.data = data
	return out, nil
}
