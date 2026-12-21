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
