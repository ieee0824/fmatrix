// Shared I8MM loop. R0 points to the next destination row, R1 to
// the same row in the packed stream. INITn provides the exact initial
// value for n output rows. Pairs accumulate both halves separately.
next:
	CMP $8,R3
	BLO tail
	INIT8
	FLDPQ 0(R1),(F4,F5)
	FLDPQ 64(R1),(F6,F7)
	FLDPQ 128(R1),(F8,F9)
	FLDPQ 192(R1),(F10,F11)
	LOWER(MM8)
	FLDPQ 32(R1),(F4,F5)
	FLDPQ 96(R1),(F6,F7)
	FLDPQ 160(R1),(F8,F9)
	FLDPQ 224(R1),(F10,F11)
	UPPER(MM8)
	VST1.P [V0.S4,V1.S4,V2.S4,V3.S4],64(R0)
	ADD $256,R1
	SUB $8,R3
	B next
tail:
	TBZ $2,R3,pair
	INIT4
	FLDPQ 0(R1),(F4,F5)
	FLDPQ 64(R1),(F6,F7)
	LOWER(MM4)
	FLDPQ 32(R1),(F4,F5)
	FLDPQ 96(R1),(F6,F7)
	UPPER(MM4)
	VST1.P [V0.S4,V1.S4],32(R0)
	ADD $128,R1
	SUB $4,R3
pair:
	CBZ R3,done
	CMP $1,R3
	BEQ odd
	INIT2
	FLDPQ 0(R1),(F4,F5)
	LOWER(MM2)
	FLDPQ 32(R1),(F4,F5)
	UPPER(MM2)
	VADD V1.S4,V0.S4,V12.S4
	FMOVQ.P F12,16(R0)
	ADD $64,R1
	SUB $2,R3
	B pair
odd:
	INIT1
	FLDPD 0(R1),(F4,F5)
	LOWER(MM2)
	FLDPD 16(R1),(F4,F5)
	UPPER(MM2)
	VADD V1.S4,V0.S4,V12.S4
	FMOVD F12,(R0)
done:
	RET
