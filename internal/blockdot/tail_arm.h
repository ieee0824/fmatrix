// Shared by dotNear and dotCSR. R2 is the nonzero remainder in 1..7.
// A32 PC at the ADD is its own address plus 8. Each table entry is
// exactly two words. The three unused words keep entry 1 at ADD+16.
// All targets are internal and bounded by the preceding subtraction.
// Load exactly R2 words, never the padded end of another row.
	ADD R2<<3, R15, R15
	WORD $0xe1a00000
	WORD $0xe1a00000
	WORD $0xe1a00000
	MOVW (R1), R11
	B part1
	MOVM.IA (R1), [R9,R11]
	B part2
	MOVM.IA (R1), [R8,R9,R11]
	B part3
	MOVM.IA (R1), [R7-R9,R11]
	B part4
	MOVM.IA (R1), [R6-R9,R11]
	B part5
	MOVM.IA (R1), [R5-R9,R11]
	B part6
	MOVM.IA (R1), [R4-R9,R11]
	B part7
