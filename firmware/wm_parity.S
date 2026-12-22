@ W2 past positions alternate between two half-length histories. A tile
@ of eight keys is four even slots followed by four odd slots. Keep these
@ permuted through Q K^T, then restore order before softmax. P V uses
@ the original chronology and two independent, ascending V pointers.
@ Arguments (output, Q or P, even K or V, odd K or V, padded positions).
.macro wm_heads name
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r8,lr}
 ldr r4,[sp,#24]
 vpush {d8-d15}
 vmrs r8,fpscr
 bic ip,r8,#0x00300000
 orr ip,ip,#0x00070000
 vmsr fpscr,ip
 mov r7,#0
.endm

.macro wm_heads_done name
 vmsr fpscr,r8
 vpop {d8-d15}
 pop {r4-r8,pc}
.size \name,.-\name
.endm

.macro wm_heads_zero
 vmov d8,r7,r7
 vmov d9,r7,r7
 vmov d10,r7,r7
 vmov d11,r7,r7
 vmov d12,r7,r7
 vmov d13,r7,r7
 vmov d14,r7,r7
 vmov d15,r7,r7
.endm

wm_heads wm_qk_half
 add r5,r0,r4,lsl #2
 add r6,r1,#32
1:
 wm_heads_zero
 .rept 2
  vldmia r1!,{s0-s3}
  vldmia r6!,{s4-s7}
  .irp j,0,1,2,3
   vldmia r2!,{s8-s11}
   vldmia r3!,{s12-s15}
   vmla.f32 s16,s8,s\j
   .if \j == 0
    vmla.f32 s24,s8,s4
   .elseif \j == 1
    vmla.f32 s24,s8,s5
   .elseif \j == 2
    vmla.f32 s24,s8,s6
   .else
    vmla.f32 s24,s8,s7
   .endif
  .endr
 .endr
 sub r1,r1,#32
 sub r6,r6,#32
 subs r4,r4,#8
 vstmia r0!,{s16-s23}
 vstmia r5!,{s24-s31}
 bne 1b
wm_heads_done wm_qk_half

wm_heads wm_pv_half
 add r5,r1,r4,lsl #2
 wm_heads_zero
1:
 vldmia r1!,{s0-s3}
 vldmia r5!,{s4-s7}
 vldmia r2!,{s8-s15}
 vmla.f32 s16,s8,s0
 vmla.f32 s24,s8,s4
 vldmia r3!,{s8-s15}
 vmla.f32 s16,s8,s1
 vmla.f32 s24,s8,s5
 vldmia r2!,{s8-s15}
 vmla.f32 s16,s8,s2
 vmla.f32 s24,s8,s6
 vldmia r3!,{s8-s15}
 vmla.f32 s16,s8,s3
 vmla.f32 s24,s8,s7
 subs r4,r4,#4
 bne 1b
 vstmia r0,{s16-s31}
wm_heads_done wm_pv_half
