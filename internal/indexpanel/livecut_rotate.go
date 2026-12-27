//go:build !armprobe || rotateprobe

package indexpanel

// A name combines the physical byte address with the number of the
// instruction that wrote it. Birth zero is the input table. A live-cut
// program has at most 65535 instructions, so 24 bits always suffice.
type cutValue struct {
	name, left, right uint32
}

type cutValues [256]cutValue

// Look for (a+b)+c = (a+c)+b or (b+c)+a. Reuse only a more recent
// partial sum than the one we would stop reading. In particular, we
// cannot rotate both consumers back and forth between the same terms.
// Only the unpaired child must still be present. The other one can have
// been overwritten since it was used to form both sums.
func (v *cutValues) alternative(pair, c byte, best uint32) (uint32, byte) {
	p := v[pair]
	if p.name < 256 {
		return best, 0
	}
	x := v[c].name
	keep := byte(0)
	for i := range v {
		w := &v[i]
		if w.name <= p.name || w.name <= best {
			continue
		}
		var y uint32
		switch x {
		case w.left:
			y = w.right
		case w.right:
			y = w.left
		default:
			continue
		}
		switch {
		case y == p.left && v[byte(p.right)].name == p.right:
			best, keep = w.name, byte(p.right)
		case y == p.right && v[byte(p.left)].name == p.left:
			best, keep = w.name, byte(p.left)
		}
	}
	return best, keep
}

// Return a suffix of the program containing just the definitions
// needed by the rows. Copying backwards is safe even if the destination
// also appears as an input. The table header is not recompiled.
func rotateCutProgram(program, rows []byte, width int) []byte {
	if len(program) < 9 {
		return program
	}
	var v cutValues
	for i := range v {
		v[i].name = uint32(i)
	}
	changed := false
	for j := 0; j < len(program); j += 3 {
		dst, a, b := program[j], program[j+1], program[j+2]
		best, other := v.alternative(a, b, 0)
		if id, left := v.alternative(b, a, best); id > best {
			best, other = id, left
		}
		if best != 0 {
			changed = true
			a, b = byte(best), other
			program[j+1], program[j+2] = a, b
		}
		v[dst] = cutValue{uint32(j/3+1)<<8 | uint32(dst), v[a].name, v[b].name}
	}
	if !changed {
		return program
	}
	need := liveInitial(rows, nil, width)
	cursor := len(program)
	for j := len(program) - 3; j >= 0; j -= 3 {
		d, a, b := program[j], program[j+1], program[j+2]
		if !need[d] {
			continue
		}
		need[d] = false
		need[a], need[b] = true, true
		cursor -= 3
		program[cursor], program[cursor+1], program[cursor+2] = d, a, b
	}
	return program[cursor:]
}

func (p *LiveCutPlan) rotate() {
	if p.Rules() < 3 {
		return
	}
	first := p.start()
	end := first + 3*p.Rules()
	// Trial writes must not shorten producer-to-consumer distances
	// in plans that save no definitions. Store only a candidate program.
	program := rotateCutProgram(append([]byte(nil), p.data[first:end]...), p.data[end:], p.Width())
	if len(program) == end-first {
		return
	}
	// The logical size shrinks, not the backing allocation made by
	// PackLiveCut.
	count := len(program) / 3
	p.data[9], p.data[10] = byte(count), byte(count>>8)
	first += copy(p.data[first:], program)
	n := copy(p.data[first:], p.data[end:])
	p.data = p.data[:first+n]
}

// PackRotatedCut changes the right additions after training. The layout,
// table size, row bytes and all values in the final referenced slots stay
// fixed. This is a local reduction, with no global optimality guarantee.
func PackRotatedCut(a []int8, m, k int, mode RecutMode, rebase bool) (*LiveCutPlan, error) {
	p, err := PackLiveCut(a, m, k, mode, rebase)
	if err != nil {
		return nil, err
	}
	p.rotate()
	return p, nil
}
