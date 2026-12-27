//go:build !armprobe || recutprobe

package indexpanel

func recutRulesGo(w []uint32, program []byte) {
	for len(program) > 0 {
		x, y := roundEntry(w, int(program[1])), roundEntry(w, int(program[2]))
		putRoundEntry(w, int(program[0]), roundAdd(x, y, false))
		program = program[3:]
	}
}

func recutSum(w []uint32, h byte, row []byte) uint64 {
	sum := roundEntry(w, 256+int(h))
	for _, x := range row {
		sum = roundAdd(sum, roundEntry(w, int(x)), false)
	}
	return sum
}

func recutScanGo(dst []int32, w []uint32, rows []byte, width int, paged bool) {
	if paged {
		for base := 0; base < len(dst); base += 1024 {
			for done := 0; done < min(256, (len(dst)-base)/4); {
				h, count := rows[0], int(rows[1])+1
				n := int(h & 127)
				rows = rows[2:]
				for range count {
					out := base + 4*int(rows[0])
					projectStore(dst[out:], recutSum(w, h>>7, rows[1:n+1]))
					rows = rows[1+n:]
				}
				done += count
			}
		}
		return
	}
	for i := 0; i < len(dst); i += 4 {
		var h byte
		n := width
		if width == 0 {
			h, n = rows[0]>>7, int(rows[0]&127)
			rows = rows[1:]
		} else if rows[0] < rows[n-1] {
			h = 1
		}
		projectStore(dst[i:], recutSum(w, h, rows[:n]))
		rows = rows[n:]
	}
}

// Rebuild all base terms and execute every substitution on every call.
// Halfword sums preserve the residue even if an intermediate overflows.
// The exact final signed result is bounded by 128*128.
func (p *RecutPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.fallback != nil {
		return p.fallback.Mul4(dst, b, w)
	}
	mode := RecutMode(p.data[0] - 1)
	native := mode != RecutTwoGo
	width := p.Width()
	header := p.countOffset() + 1
	if width > 0 {
		header++
	}
	stop := header + 3*p.Rules()
	program, rows := p.data[header:stop], p.data[stop:]
	if mode >= RecutUnitMany {
		recutInputs(w, b)
	} else {
		cols, parents := p.data[1:1+p.k], p.data[1+p.k:1+2*p.k]
		if !native || !cutNativeBuild(w, b, cols, parents) {
			cutBuildGo(w, b, cols, parents)
		}
	}
	if len(program) > 0 && (!native || !recutNativeRules(w, program)) {
		recutRulesGo(w, program)
	}
	if !native || !recutNativeScan(dst, w, rows, width, mode == RecutPage) {
		recutScanGo(dst, w, rows, width, mode == RecutPage)
	}
	return nil
}
