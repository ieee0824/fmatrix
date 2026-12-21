@ ARM1176JZF-S, AAPCS32 hard-float. Short vectors in VFPv2 register
@ banks, not NEON. Every FP32 output is accumulated in input order.
@ gemv(y, @W, x, rows, depth) with positive multiples of eight lanes.
.macro f32_step lane, width, scalar
 .if \width == 16
  vldmia r1!,{s24-s31}
  vmla.f32 s8,s24,s\lane
  vldmia r1!,{s24-s31}
  vmla.f32 s16,s24,s\lane
 .else
  .if (\lane & 1)==0
   vldmia r1!,{s16-s31}
   .if \scalar
    vmla.f32 s8,s16,s\lane
    vmla.f32 s9,s17,s\lane
    vmla.f32 s10,s18,s\lane
    vmla.f32 s11,s19,s\lane
    vmla.f32 s12,s20,s\lane
    vmla.f32 s13,s21,s\lane
    vmla.f32 s14,s22,s\lane
    vmla.f32 s15,s23,s\lane
   .else
    vmla.f32 s8,s16,s\lane
   .endif
  .else
   .if \scalar
    vmla.f32 s8,s24,s\lane
    vmla.f32 s9,s25,s\lane
    vmla.f32 s10,s26,s\lane
    vmla.f32 s11,s27,s\lane
    vmla.f32 s12,s28,s\lane
    vmla.f32 s13,s29,s\lane
    vmla.f32 s14,s30,s\lane
    vmla.f32 s15,s31,s\lane
   .else
    vmla.f32 s8,s24,s\lane
   .endif
  .endif
 .endif
.endm

.macro gemv_f32 name,width,hint,scalar
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r8,lr}
 ldr r4,[sp,#24]
 vpush {d8-d15}
 .if !\scalar
  vmrs r8,fpscr
  bic ip,r8,#0x00300000
  orr ip,ip,#0x00070000
  vmsr fpscr,ip
 .endif
 mov r7,#0
1:
 mov r5,r2
 mov r6,r4
 vmov d4,r7,r7
 vmov d5,r7,r7
 vmov d6,r7,r7
 vmov d7,r7,r7
 .if \width == 16
  vmov d8,r7,r7
  vmov d9,r7,r7
  vmov d10,r7,r7
  vmov d11,r7,r7
 .endif
2:
 vldmia r5!,{s0-s7}
 .irp lane,0,1,2,3,4,5,6,7
  .if \hint && ((\lane & 1)==0)
   pld [r1,#192]
   pld [r1,#224]
  .endif
  f32_step \lane,\width,\scalar
 .endr
 subs r6,r6,#8
 bne 2b
 .if \width == 16
  vstmia r0!,{s8-s23}
 .else
  vstmia r0!,{s8-s15}
 .endif
 subs r3,r3,#\width
 bne 1b
 .if !\scalar
  vmsr fpscr,r8
 .endif
 vpop {d8-d15}
 pop {r4-r8,pc}
.size \name,.-\name
.endm

gemv_f32 gemv8,8,0,0
gemv_f32 gemv8_hint,8,1,0
gemv_f32 gemv16,16,0,0
gemv_f32 gemv8_scalar,8,0,1

@ Return the low/high int32 dot products in r0,r1. Inputs are
@ (W, packed_x, positive multiple-of-16 depth). The separate row
@ layout is the control analogous to pi-llm's two-row dual_dot.
.macro dot8 name, paired, hint
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r10,lr}
 .if !\paired
  add r3,r0,r2
 .endif
 mov r4,#0
 mov r5,#0
1:
 .if \hint
  pld [r0,#128]
 .endif
 .rept 4
  .if \paired
   ldmia r0!,{r6,r7}
  .else
   ldr r6,[r0],#4
   ldr r7,[r3],#4
  .endif
  ldmia r1!,{r8,r9}
  sxtb16 r10,r6
  sxtb16 ip,r7
  sxtb16 r6,r6,ror #8
  smlad r4,r10,r8,r4
  sxtb16 r7,r7,ror #8
  smlad r5,ip,r8,r5
  smlad r4,r6,r9,r4
  smlad r5,r7,r9,r5
 .endr
 subs r2,r2,#16
 bne 1b
 mov r0,r4
 mov r1,r5
 pop {r4-r10,pc}
.size \name,.-\name
.endm
dot8 dot8_rows,0,0
dot8 dot8_pair,1,0
dot8 dot8_hint,1,1

@ Each low nibble and its partner 16 bits away enter SMLAD directly.
@ x is permuted once, not per row. The fourth argument is -8 * sum(x).
.macro dot4_pair_kernel name,hint
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r11,lr}
 mov r4,r3
 mov r5,r3
 mov ip,#15
 orr ip,ip,ip,lsl #16
1:
 .if \hint
  pld [r0,#128]
 .endif
 .rept 2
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
 .endr
 subs r2,r2,#16
 bne 1b
 mov r0,r4
 mov r1,r5
 pop {r4-r11,pc}
.size \name,.-\name
.endm
dot4_pair_kernel dot4_pair,0
dot4_pair_kernel dot4_hint,1
