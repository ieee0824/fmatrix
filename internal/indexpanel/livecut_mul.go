//go:build !armprobe || livecutprobe

package indexpanel

func liveBuildGo(w []uint32, b []int8, data []byte) {
	putRoundEntry(w, 0, 0)
	putRoundEntry(w, 128, 0)
	code := data[liveHeader:]
	for op := livePos; op <= liveLink; op++ {
		for range data[op] {
			i, j := int(code[0]), int(code[1])
			code = code[2:]
			var x uint64
			if op == liveLink {
				x = roundEntry(w, j)
			} else {
				x = codeInput(b, j, false)
			}
			if op == liveNeg || op == liveMinus {
				x = cutNeg(x)
			}
			if op >= livePlus {
				x = roundAdd(roundEntry(w, i), x, false)
			}
			putRoundEntry(w, i, x)
		}
	}
	for range data[liveMirror] {
		i := int(code[0])
		code = code[1:]
		putRoundEntry(w, i^128, cutNeg(roundEntry(w, i)))
	}
	for side := range 2 {
		var base uint64
		for range data[liveBase0+side] {
			base = roundAdd(base, codeInput(b, int(code[0]), false), false)
			code = code[1:]
		}
		putRoundEntry(w, 256+side, base)
	}
}

func liveScanGo(dst []int32, w []uint32, rows []byte, width int) {
	for i := 0; i < len(dst); i += 4 {
		n := width
		if n == 0 {
			n = int(rows[0] & 127)
			rows = rows[1:]
		}
		projectStore(dst[i:], recutSum(w, 0, rows[:n]))
		rows = rows[n:]
	}
}

// Mul4 includes every right preparation, rule and row. As for RecutPlan
// the four arrays must not alias. Every value is reduced independently
// modulo 65536. The exact final signed output fits a halfword.
func (p *LiveCutPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.fallback != nil {
		return p.fallback.Mul4(dst, b, w)
	}
	start := p.start()
	stop := start + 3*p.Rules()
	program, rows := p.data[start:stop], p.data[stop:]
	if !liveNativeBuild(w, b, p.data[:start]) {
		liveBuildGo(w, b, p.data[:start])
	}
	if len(program) != 0 && !recutNativeRules(w, program) {
		recutRulesGo(w, program)
	}
	width := p.Width()
	if p.Common() {
		if !liveNativeScan(dst, w, rows, width) {
			liveScanGo(dst, w, rows, width)
		}
	} else if !recutNativeScan(dst, w, rows, width, false) {
		recutScanGo(dst, w, rows, width, false)
	}
	return nil
}
