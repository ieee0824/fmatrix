@ Patch corrections have already initialised C. Each full output
@ segment is eight floats. On VFP11, banks 1, 2 and 3 can be vectors
@ while s0/s1 broadcast one signed power of two from bank 0.
@ (C, table, codes, rows, groups, ldc)
.macro refload narrow,odd
 .if \narrow
  ldrb r8,[r2],#1
  and r9,r8,#7
  bic r8,r8,#7
  add r9,r7,r9,lsl #5
  ldr r8,[r11,r8,lsr #1]
  add r7,r7,#256
 .else
  ldrh r8,[r2],#2
  and r9,r8,#127
  bic r8,r8,#127
  add r9,r1,r9,lsl #5
  lsl r8,r8,#16
 .endif
 .if \odd
  vldmia r9,{s24-s31}
  vmov s1,r8
 .else
  vldmia r9,{s16-s23}
  vmov s0,r8
 .endif
.endm

.macro refkernel name,narrow,vector,pipeline,hint=-1
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r11,r12,lr}
 ldr r4,[sp,#40]
 ldr r5,[sp,#44]
 vpush {d8-d15}
 .if \narrow
  ldr r11,=.Lscales
 .endif
 .if \vector
  vmrs r10,fpscr
  bic r9,r10,#0x00300000
  orr r9,r9,#0x00070000
  vmsr fpscr,r9
 .endif
1:
 .if \hint >= 0
  @ Match code size and control flow in all four arms. No hint
  @ targets an address after the last output row or reference.
  cmp r3,#1
  beq 7f
  .if \hint & 1
   pld [r0,r5,lsl #2]
  .else
   nop
  .endif
  .if \hint & 2
   .if \narrow
    pld [r2,r4]
   .else
    pld [r2,r4,lsl #1]
   .endif
  .else
   nop
  .endif
7:
 .endif
 vldmia r0,{s8-s15}
 .if \narrow
  mov r7,r1
 .endif
 .if \pipeline
  @ Fetch the following group into the other bank before using
  @ the current one. Do not speculate a load beyond the row.
  refload \narrow,0
  subs r6,r4,#1
  beq 3f
2:
  refload \narrow,1
  vmla.f32 s8,s16,s0
  subs r6,r6,#1
  beq 4f
  refload \narrow,0
  vmla.f32 s8,s24,s1
  subs r6,r6,#1
  bne 2b
3:
  vmla.f32 s8,s16,s0
  b 5f
4:
  vmla.f32 s8,s24,s1
 .else
  mov r6,r4
2:
  refload \narrow,0
  subs r6,r6,#1
  vmla.f32 s8,s16,s0
  .if !\vector
   vmla.f32 s9,s17,s0
   vmla.f32 s10,s18,s0
   vmla.f32 s11,s19,s0
   vmla.f32 s12,s20,s0
   vmla.f32 s13,s21,s0
   vmla.f32 s14,s22,s0
   vmla.f32 s15,s23,s0
  .endif
  bne 2b
 .endif
5:
 vstmia r0,{s8-s15}
 add r0,r0,r5,lsl #2
 subs r3,r3,#1
 bne 1b
 .if \vector
  vmsr fpscr,r10
 .endif
 vpop {d8-d15}
 pop {r4-r11,r12,pc}
.size \name,.-\name
.endm

refkernel ref16_vector,0,1,0
refkernel ref16_pipeline,0,1,1
refkernel ref8_scalar,1,0,0
refkernel ref8_vector,1,1,0
refkernel ref8_pipeline,1,1,1
refkernel ref8_nop,1,1,1,0
refkernel ref8_out,1,1,1,1
refkernel ref8_ids,1,1,1,2
refkernel ref8_both,1,1,1,3
refkernel ref16_nop,0,1,1,0
refkernel ref16_out,0,1,1,1
refkernel ref16_ids,0,1,1,2
refkernel ref16_both,0,1,1,3
.ltorg
.align 5
.Lscales:
.set index,0
.rept 32
 .word ((index & 16) << 27) | (((index & 15)+119) << 23)
 .set index,index+1
.endr
