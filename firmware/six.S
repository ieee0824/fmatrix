@ For each row, lanes[i] packs x[i],x[i+8]. Each 96-bit group supplies
@ eight pairs: six by direct extraction, two by rotated XOR then a mask.
@ The two accumulators alternate to avoid a SMLAD dependency stall.
@ (weights, lanes, depth, rows, dst, scales, -32*sum(x), step in s0)
.macro six_codes lit
 ldmia r0!,{r6-r8}
 ldmia r1!,{r9,r10}
 and r11,r3,r6,lsr #4
 and ip,r3,r6,lsr #10
 .if \lit
  bic lr,r3,r3,lsr #2
  bic r6,r6,lr
  and lr,lr,r8,lsl #4
  orr r6,r6,lr
 .else
  eor r6,r6,r8,ror #28
 .endif
 smlad r4,r11,r9,r4
 smlad r5,ip,r10,r5
 ldmia r1!,{r9,r10}
 and r11,r3,r7,lsr #4
 and ip,r3,r7,lsr #10
 .if \lit
  bic lr,r3,r3,lsr #2
  bic r7,r7,lr
  and lr,lr,r8,lsl #2
  orr r7,r7,lr
 .else
  eor r7,r7,r8,ror #30
 .endif
 smlad r4,r11,r9,r4
 smlad r5,ip,r10,r5
 ldmia r1!,{r9,r10}
 and r11,r3,r8,lsr #4
 and ip,r3,r8,lsr #10
 and r6,r3,r6
 smlad r4,r11,r9,r4
 smlad r5,ip,r10,r5
 ldmia r1!,{r9,r10}
 and r7,r3,r7
 subs r2,r2,#16
 smlad r4,r6,r9,r4
 smlad r5,r7,r10,r5
.endm

.macro six_rows name,hint,unroll,lit=0
 stream_setup \name
 ldr r4,[sp,#64]
 mov r5,#0
 mov r3,#63
 orr r3,r3,r3,lsl #16
2:
 .if \hint
  pld [r0,#\hint]
 .endif
 six_codes \lit
 .if \unroll
  beq 3f
  six_codes \lit
 .endif
 bne 2b
3:
 ldr ip,[sp,#16]
 ldr lr,[sp,#12]
 add r4,r4,r5
 vmov s2,r4
 vldmia ip!,{s4}
 ldm sp,{r1-r3}
 vcvt.f32.s32 s2,s2
 vmov.f32 s6,s1
 subs r3,r3,#1
 vmul.f32 s2,s2,s0
 str r3,[sp,#8]
 vmla.f32 s6,s2,s4
 str ip,[sp,#16]
 vstmia lr!,{s6}
 str lr,[sp,#12]
 bne 1b
 add sp,sp,#20
 pop {r4-r11,pc}
.size \name,.-\name
.endm
six_rows six_direct,0,0
six_rows six_hint,96,0
six_rows six_twice,96,1
six_rows six_literal,96,1,1

@ Two rows in A0,A1,C0,C1,B0,B1 order. Logical X remains consecutive.
@ Pairs land in the order: A.low A.high tailA C.low B.low B.high tailB C.high
@ The literal version is a control for the cost of the two split fields.
.macro six_pair_half shift,lit
 ldmia r1!,{r10,r11}
 and ip,r3,r6,lsr #4
 and lr,r3,r7,lsr #4
 smlad r4,ip,r10,r4
 smlad r5,lr,r10,r5
 and ip,r3,r6,lsr #10
 and lr,r3,r7,lsr #10
 smlad r4,ip,r11,r4
 smlad r5,lr,r11,r5
 .if \lit
  bic r10,r3,r3,lsr #2
  bic r6,r6,r10
  bic r7,r7,r10
  and ip,r10,r8,lsl #\shift
  and lr,r10,r9,lsl #\shift
  orr r6,r6,ip
  orr r7,r7,lr
 .else
  eor r6,r6,r8,ror #(32-\shift)
  eor r7,r7,r9,ror #(32-\shift)
 .endif
 ldmia r1!,{r10,r11}
 and r6,r3,r6
 and r7,r3,r7
 smlad r4,r6,r10,r4
 smlad r5,r7,r10,r5
 .if \shift==4
  ldmia r0!,{r6,r7}
  and ip,r3,r8,lsr #4
  and lr,r3,r9,lsr #4
 .else
  and ip,r3,r8,lsr #10
  and lr,r3,r9,lsr #10
 .endif
 smlad r4,ip,r11,r4
 smlad r5,lr,r11,r5
.endm

.macro six_pairs name,lit
 stream_setup \name
 ldr r4,[sp,#64]
 mov r3,#63
 orr r3,r3,r3,lsl #16
 mov r5,r4
2:
 pld [r0,#96]
 ldmia r0!,{r6-r9}
 six_pair_half 4,\lit
 six_pair_half 2,\lit
 subs r2,r2,#16
 bne 2b
 stream_end \name
.endm

six_pairs six_paired,0
six_pairs six_literal_pair,1
