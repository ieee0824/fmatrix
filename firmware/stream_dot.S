@ Input weights already have adjacent words from two rows. The lanes
@ and bias are shared by every row. AAPCS32 hard-float arguments are
@ (weights, x, depth, rows, dst, scales, bias, step in s0).
@ Keep the row-pair loop here. No spill of the integer accumulators or
@ branch to a per-pair helper. The scale order matches the Go oracle.
.macro stream_setup name
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r11,lr}
 ldr r4,[sp,#36]
 ldr r5,[sp,#40]
 push {r1-r5}
 mov ip,#0
 vmov s1,ip
1:
.endm

.macro stream_end name
 vmov d1,r4,r5
 ldm sp,{r1-r5}
 vcvt.f32.s32 s2,s2
 vcvt.f32.s32 s3,s3
 vldmia r5!,{s4-s5}
 vmul.f32 s2,s2,s0
 vmul.f32 s3,s3,s0
 subs r3,r3,#2
 vmov.f32 s6,s1
 vmov.f32 s7,s1
 vmla.f32 s6,s2,s4
 vmla.f32 s7,s3,s5
 add lr,sp,#8
 vstmia r4!,{s6-s7}
 stm lr,{r3-r5}
 bne 1b
 add sp,sp,#20
 pop {r4-r11,pc}
.size \name,.-\name
.endm

.macro stream_words a,b
 ldmia r1!,{r10,r11}
 sxtb16 ip,\a
 sxtb16 lr,\b
 sxtb16 \a,\a,ror #8
 sxtb16 \b,\b,ror #8
 smlad r4,ip,r10,r4
 smlad r5,lr,r10,r5
 smlad r4,\a,r11,r4
 smlad r5,\b,r11,r5
.endm

stream_setup stream8
 mov r4,#0
 mov r5,#0
2:
 pld [r0,#128]
 .rept 4
  ldmia r0!,{r6,r7}
  stream_words r6,r7
 .endr
 subs r2,r2,#16
 bne 2b
stream_end stream8

@ Load two pairs per LDM. A prefetched cache line holds four pairs.
stream_setup stream8_wide
 mov r4,#0
 mov r5,#0
2:
 pld [r0,#128]
 .rept 2
  ldmia r0!,{r6-r9}
  stream_words r6,r7
  stream_words r8,r9
 .endr
 subs r2,r2,#16
 bne 2b
stream_end stream8_wide

.macro stream4_entry name,line
stream_setup \name
 ldr r4,[sp,#64]
 mov ip,#15
 orr ip,ip,ip,lsl #16
 mov r5,r4
2:
 pld [r0,#96]
 .if \line
  .rept 4
   stream4_group
  .endr
  subs r2,r2,#32
 .else
  .rept 2
   stream4_group
  .endr
  subs r2,r2,#16
 .endif
 bne 2b
stream_end \name
.endm

.macro stream4_group
  ldmia r0!,{r6,r7}
  ldmia r1!,{r8-r11}
  and r3,ip,r6
  and lr,ip,r7
  smlad r4,r3,r8,r4
  smlad r5,lr,r8,r5
  and r3,ip,r6,lsr #4
  and lr,ip,r7,lsr #4
  smlad r4,r3,r9,r4
  smlad r5,lr,r9,r5
  and r3,ip,r6,lsr #8
  and lr,ip,r7,lsr #8
  smlad r4,r3,r10,r4
  smlad r5,lr,r10,r5
  and r3,ip,r6,lsr #12
  and lr,ip,r7,lsr #12
  smlad r4,r3,r11,r4
  smlad r5,lr,r11,r5
.endm
stream4_entry stream4,0
stream4_entry stream4_line,1
