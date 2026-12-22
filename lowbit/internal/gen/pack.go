package main

import "fmt"

// Transpose eight rows into partially padded pairs of columns. For
// 1..7 columns the input is contiguous. Groups of 8 may be strided.
func rightPack(n int) {
	name := fmt.Sprintf("tileRight%d", n)
	pairs := (n + 1) / 2
	for col := range 2 * pairs {
		var mask uint64
		for row := range 8 {
			v := row*n + col
			if col == n {
				v = 255
			}
			mask |= uint64(v) << (row * 8)
		}
		fmt.Fprintf(&asm, "DATA ·%sMasks<>+%d(SB)/8,$0x%016x\n", name, col*8, mask)
	}
	fmt.Fprintf(&asm, "GLOBL ·%sMasks<>(SB),RODATA|NOPTR,$%d\n", name, pairs*16)
	fmt.Fprintf(&decl, "\n//go:noescape\nfunc %s(dst,src *int8,sums *int32,stride,blocks int)\n", name)
	fmt.Fprintf(&asm, "\nTEXT ·%s(SB), NOSPLIT, $0-40\n", name)
	for i, arg := range []string{"dst", "src", "sums", "stride", "blocks"} {
		op("MOVD %s+%d(FP),R%d", arg, i*8, i)
	}
	op("MOVD $·%sMasks<>(SB),R5", name)
	readVectors(5, 16, pairs)
	op("CBZ R2,copy")
	op("MOVD $1,R6")
	op("VDUP R6,V31.B16")
	for i := range pairs {
		op("VEOR V%d.B16,V%d.B16,V%d.B16", 20+i, 20+i, 20+i)
	}
	for _, sum := range []bool{true, false} {
		loop := "copy"
		if sum {
			loop = "sum"
		}
		label(loop)
		if n == 8 {
			for i := range 8 {
				op("VLD1.P (R1)(R3),V%d.D[%d]", i/2, i%2)
			}
		} else {
			readVectors(1, 0, n/2)
			if n%2 == 1 {
				op("VLD1.P 8(R1),[V%d.B8]", n/2)
			}
		}
		for i := range pairs {
			op("VTBL V%d.B16,%s,V%d.B16", 16+i, vectorList(0, pairs), 8+i)
		}
		if sum {
			for i := range pairs {
				op("DOT(%d,%d,31)", 20+i, 8+i)
			}
		}
		op("VST1.P %s,%d(R0)", vectorList(8, pairs), 16*pairs)
		op("SUBS $1,R4")
		op("BNE %s", loop)
		if sum {
			for i := 0; i < pairs; i += 2 {
				pairwise(i/2, 20+i, 20+min(i+1, pairs-1))
				if i+1 < pairs {
					op("VST1.P [V%d.S4],16(R2)", i/2)
				} else {
					op("VST1 V%d.D[0],(R2)", i/2)
				}
			}
		}
		op("RET")
	}
}

func generatePacks() {
	asm.WriteString("\n#include \"dot.h\"\n\n")
	for n := 1; n <= 8; n++ {
		rightPack(n)
	}
	decl.WriteString(
		`
// packNative writes all full blocks it can transpose safely, including
// the column sums if requested, returning the number of consumed rows.
func packNative(dst,src []int8, sums *[8]int32,n,stride,k int,needSum bool)int{
	if !HasDot()||k<8||n<8&&n!=stride{return 0}
	var p *int32
	if needSum{p=&sums[0]}
	switch n{
`)
	for n := 1; n <= 8; n++ {
		fmt.Fprintf(&decl, "case %d:tileRight%d(&dst[0],&src[0],p,stride,k/8)\n", n, n)
	}
	decl.WriteString("}\nreturn k&^7\n}\n")
}
