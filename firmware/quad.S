@ Four dot products in each of four rows. VFP11 has one FP32 MAC unit.
@ Interleave the even and odd depth banks, keeping the load pipeline busy.
@ s0..s7: two input vectors of A, broadcast as scalar operands.
@ s8..s15: two four-wide vectors of B. s16..s31: the 4x4 result.
@ The scalar control has exactly the same loads, stores, layout and K order.
.macro mac_row vector,dst,b0,b1,b2,b3,x
 .if \vector
  vmla.f32 s\dst,s\b0,s\x
 .else
  .if \dst == 16
   vmla.f32 s16,s\b0,s\x
   vmla.f32 s17,s\b1,s\x
   vmla.f32 s18,s\b2,s\x
   vmla.f32 s19,s\b3,s\x
  .elseif \dst == 20
   vmla.f32 s20,s\b0,s\x
   vmla.f32 s21,s\b1,s\x
   vmla.f32 s22,s\b2,s\x
   vmla.f32 s23,s\b3,s\x
  .elseif \dst == 24
   vmla.f32 s24,s\b0,s\x
   vmla.f32 s25,s\b1,s\x
   vmla.f32 s26,s\b2,s\x
   vmla.f32 s27,s\b3,s\x
  .else
   vmla.f32 s28,s\b0,s\x
   vmla.f32 s29,s\b1,s\x
   vmla.f32 s30,s\b2,s\x
   vmla.f32 s31,s\b3,s\x
  .endif
 .endif
.endm

@ (C, A, B, columns divisible by four, positive even depth, ldc)
.macro quad_kernel name,vector
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r10,lr}
 ldr r4,[sp,#32]
 ldr r5,[sp,#36]
 vpush {d8-d15}
 .if \vector
  vmrs r10,fpscr
  bic r9,r10,#0x00300000
  bic r9,r9,#0x00070000
  orr r9,r9,#0x00030000  @ LEN=3, stride=0 for four consecutive lanes
  vmsr fpscr,r9
 .endif
 add r6,r0,r5,lsl #2
 add r7,r6,r5,lsl #2
 add r8,r7,r5,lsl #2
1:
 mov r9,r1
 mov ip,r4
 vldmia r9!,{s0-s3}
 vldmia r2!,{s8-s11}
 vldmia r0,{s16-s19}
 vldmia r6,{s20-s23}
 vldmia r7,{s24-s27}
 vldmia r8,{s28-s31}
2:
 subs ip,ip,#2
 mac_row \vector,16,8,9,10,11,0
 vldmia r9!,{s4-s7}
 mac_row \vector,20,8,9,10,11,1
 vldmia r2!,{s12-s15}
 mac_row \vector,24,8,9,10,11,2
 mac_row \vector,28,8,9,10,11,3
 mac_row \vector,16,12,13,14,15,4
 vldmiane r9!,{s0-s3}
 mac_row \vector,20,12,13,14,15,5
 vldmiane r2!,{s8-s11}
 mac_row \vector,24,12,13,14,15,6
 mac_row \vector,28,12,13,14,15,7
 bne 2b
 vstmia r0!,{s16-s19}
 vstmia r6!,{s20-s23}
 vstmia r7!,{s24-s27}
 vstmia r8!,{s28-s31}
 subs r3,r3,#4
 bne 1b
 .if \vector
  vmsr fpscr,r10
 .endif
 vpop {d8-d15}
 pop {r4-r10,pc}
.size \name,.-\name
.endm

quad_kernel scalar4,0
quad_kernel vector4,1
