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
