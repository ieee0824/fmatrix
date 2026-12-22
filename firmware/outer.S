.syntax unified
.cpu arm1176jzf-s
.fpu vfp
.text
.align 5
.global outer
.type outer,%function
@ ARMv6 VFPv2, scalar lanes. outer(C, A, B, evenRows, depth, ldc)
outer:
 push {r4-r8,lr}
 ldr r4,[sp,#24]
 ldr r5,[sp,#28]
 vpush {d8-d12}
 lsl r5,r5,#2
1:
 add r6,r0,r5
 add r7,r1,r4,lsl #2
 mov r8,r2
 mov ip,r4
 vldmia r0,{s0-s7}
 vldmia r6,{s8-s15}
2:
 vldmia r1!,{s24}
 vldmia r7!,{s25}
 vldmia r8!,{s16-s23}
 subs ip,ip,#1
 vmla.f32 s0,s24,s16
 vmla.f32 s1,s24,s17
 vmla.f32 s2,s24,s18
 vmla.f32 s3,s24,s19
 vmla.f32 s4,s24,s20
 vmla.f32 s5,s24,s21
 vmla.f32 s6,s24,s22
 vmla.f32 s7,s24,s23
 vmla.f32 s8,s25,s16
 vmla.f32 s9,s25,s17
 vmla.f32 s10,s25,s18
 vmla.f32 s11,s25,s19
 vmla.f32 s12,s25,s20
 vmla.f32 s13,s25,s21
 vmla.f32 s14,s25,s22
 vmla.f32 s15,s25,s23
 bne 2b
 vstmia r0,{s0-s7}
 vstmia r6,{s8-s15}
 add r0,r6,r5
 mov r1,r7
 subs r3,r3,#2
 bne 1b
 vpop {d8-d12}
 pop {r4-r8,pc}

@ Dot products of two rows by two columns. 4 signed bytes per word,
@ K rounded up to four. Sign-extension separates the two interleaved
@ pairs without expanding either operand to a full halfword matrix.
.align 5
.global dot4
.type dot4,%function
dot4:
 push {r3-r11,lr}
 mov r4,#0
 mov r5,#0
 mov r6,#0
 mov r7,#0
1:
 ldr r8,[r1],#4
 ldr r10,[r1],#4
 ldmia r0!,{r3,r12}
 sxtb16 r9,r8,ror #8
 sxtb16 r8,r8
 sxtb16 r11,r10,ror #8
 sxtb16 r10,r10
 sxtb16 lr,r3
 sxtb16 r3,r3,ror #8
 smlad r4,r8,lr,r4
 smlad r5,r10,lr,r5
 sxtb16 lr,r12
 smlad r4,r9,r3,r4
 smlad r5,r11,r3,r5
 sxtb16 r12,r12,ror #8
 smlad r6,r8,lr,r6
 smlad r7,r10,lr,r7
 subs r2,r2,#1
 smlad r6,r9,r12,r6
 smlad r7,r11,r12,r7
 bne 1b
 ldr r3,[sp]
 stmia r3,{r4-r7}
 pop {r3-r11,pc}

@ gather8(C, [ids,table] pairs, rows, groups, ldc, priorDepth)
@ ids were checked before entering. The high halfword is an FP32 scale.
.align 5
.global gather8
.type gather8,%function
gather8:
 push {r4-r11,lr}
 ldr r4,[sp,#36]
 ldr r5,[sp,#40]
 vpush {d8}
 mov r6,#0
1:
 cmp r5,#0
 bne 3f
 mov r7,#0
 vmov s0,r7
 vmov s1,r7
 vmov s2,r7
 vmov s3,r7
 vmov s4,r7
 vmov s5,r7
 vmov s6,r7
 vmov s7,r7
 b 4f
3:
 vldmia r0,{s0-s7}
4:
 mov r7,r1
 mov r8,r3
2:
 ldmia r7!,{r9,r10}
 ldr r11,[r9,r6,lsl #2]
 uxth r9,r11
 bic r11,r11,r9
 vmov s16,r11
 add r10,r10,r9,lsl #5
 vldmia r10,{s8-s15}
 subs r8,r8,#1
 vmla.f32 s0,s8,s16
 vmla.f32 s1,s9,s16
 vmla.f32 s2,s10,s16
 vmla.f32 s3,s11,s16
 vmla.f32 s4,s12,s16
 vmla.f32 s5,s13,s16
 vmla.f32 s6,s14,s16
 vmla.f32 s7,s15,s16
 bne 2b
 vstmia r0,{s0-s7}
 add r0,r0,r4,lsl #2
 add r6,r6,#1
 cmp r6,r2
 blo 1b
 vpop {d8}
 pop {r4-r11,pc}

@ dot64(expanded pair of A rows, expanded pair of B columns, sums)
@ Each four original bytes are stored as two pairs of signed halfwords.
@ The two inputs use the same permutation of the depth dimension.
.align 5
.global dot64
.type dot64,%function
dot64:
 push {r2,r4-r11,lr}
 mov r4,#0
 mov r5,#0
 mov r6,#0
 mov r7,#0
 .rept 16
 ldmia r0!,{r2,r3,r8,r9}
 ldmia r1!,{r10,r11,r12,lr}
 smlad r4,r2,r10,r4
 smlad r5,r2,r11,r5
 smlad r6,r3,r10,r6
 smlad r7,r3,r11,r7
 smlad r4,r8,r12,r4
 smlad r5,r8,lr,r5
 smlad r6,r9,r12,r6
 smlad r7,r9,lr,r7
 .endr
 ldr r2,[sp],#4
 stmia r2,{r4-r7}
 pop {r4-r11,pc}

@ gather16(C, table, sequential_codes, rows, groups, ldc, priorDepth)
@ Only a sign, an exponent and a 7-bit row in the 128x8 table are needed.
@ One forward stream replaces up to 16 independently indexed arrays.
.align 5
.global gather16
.type gather16,%function
gather16:
 push {r4-r10,lr}
 ldr r4,[sp,#32]
 ldr r5,[sp,#36]
 ldr r6,[sp,#40]
 vpush {d8}
 mov r10,#0
1:
 cmp r6,#0
 bne 3f
 vmov s0,r10
 vmov s1,r10
 vmov s2,r10
 vmov s3,r10
 vmov s4,r10
 vmov s5,r10
 vmov s6,r10
 vmov s7,r10
 b 4f
3:
 vldmia r0,{s0-s7}
4:
 mov r7,r4
2:
 ldrh r8,[r2],#2
 subs r7,r7,#1
 and r9,r8,#127
 bic r8,r8,#127
 add r9,r1,r9,lsl #5
 lsl r8,r8,#16
 vldmia r9,{s8-s15}
 vmov s16,r8
 vmla.f32 s0,s8,s16
 vmla.f32 s1,s9,s16
 vmla.f32 s2,s10,s16
 vmla.f32 s3,s11,s16
 vmla.f32 s4,s12,s16
 vmla.f32 s5,s13,s16
 vmla.f32 s6,s14,s16
 vmla.f32 s7,s15,s16
 bne 2b
 vstmia r0,{s0-s7}
 add r0,r0,r5,lsl #2
 subs r3,r3,#1
 bne 1b
 vpop {d8}
 pop {r4-r10,pc}

#include "quad.S"
#include "paired.S"

#include "ref8.S"
#include "projection.S"
#include "batch.S"
#include "stream_dot.S"
#include "wm_parity.S"
#include "six.S"
