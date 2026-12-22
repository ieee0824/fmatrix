@ For each row, lanes[i] packs x[i],x[i+8]. Each 96-bit group supplies
@ eight pairs: six by direct extraction, two by rotated XOR then a mask.
@ The two accumulators alternate to avoid a SMLAD dependency stall.
@ (weights, lanes, depth, rows, dst, scales, -32*sum(x), step in s0)
.macro six_codes
 ldmia r0!,{r6-r8}
 ldmia r1!,{r9,r10}
 and r11,r3,r6,lsr #4
 and ip,r3,r6,lsr #10
 eor r6,r6,r8,ror #28
 smlad r4,r11,r9,r4
 smlad r5,ip,r10,r5
 ldmia r1!,{r9,r10}
 and r11,r3,r7,lsr #4
 and ip,r3,r7,lsr #10
 eor r7,r7,r8,ror #30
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

.macro six_rows name,hint,unroll
 stream_setup \name
 ldr r4,[sp,#64]
 mov r5,#0
 mov r3,#63
 orr r3,r3,r3,lsl #16
2:
 .if \hint
  pld [r0,#\hint]
 .endif
 six_codes
 .if \unroll
  beq 3f
  six_codes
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
