// Enter with a positive multiple of 64 bytes, R0 left, R1 remaining.
// VETO(x,y) produces a nonzero lane only for a rejected packed byte.
scan:
	FLDPQ.P 32(R0),(F0,F1)
	FLDPQ.P 32(R0),(F2,F3)
	VETO(V0,V4)
	VETO(V1,V5)
	VETO(V2,V6)
	VETO(V3,V7)
	VORR V1.B16,V0.B16,V0.B16
	VORR V3.B16,V2.B16,V2.B16
	VORR V2.B16,V0.B16,V0.B16
	VUMAXV V0.B16,V0
	VMOV V0.B[0],R3
	CBNZ R3,reject
	SUBS $64,R1
	BNE scan
	MOVD $1,R3
	MOVB R3,ret+24(FP)
	RET
reject:
	MOVB ZR,ret+24(FP)
	RET
