@ Full-depth SGEMM on ARM1176. One FPSCR update per vertical strip.
@ (C, X, W, rows, depth, ldc, width). All widths are exact. W has
@ consecutive vectors of 4 (or 8) along the reduction axis. X is either
@ consecutive vectors of 4 or ordinary rows, depending on the kernel.
.macro batch4_step first
 .if \first
  vmla.f32 s16,s8,s0
  vmla.f32 s20,s8,s1
  vmla.f32 s24,s8,s2
  vmla.f32 s28,s8,s3
 .else
  vmla.f32 s16,s12,s4
  vmla.f32 s20,s12,s5
  vmla.f32 s24,s12,s6
  vmla.f32 s28,s12,s7
 .endif
.endm

@ kind 0: alternate banks. 1: two rows x 8. 2: four ordinary rows.
@ kind 3: load both banks at once. hint bit 0 for X, 1 for W.
.macro batch_kernel name,kind,hint,accumulate=0
.align 5
.global \name
.type \name,%function
\name:
 push {r4-r12,lr}
 ldr r4,[sp,#40]
 ldr r5,[sp,#44]
 ldr r6,[sp,#48]
 vpush {d8-d15}
 vmrs r10,fpscr
 bic r9,r10,#0x00300000
 bic r9,r9,#0x00070000
 .if \kind == 1
  orr r9,r9,#0x00070000
 .else
  orr r9,r9,#0x00030000
 .endif
 vmsr fpscr,r9
 lsl r5,r5,#2
 mov r7,r2
1:
 mov r9,r6
2:
 mov r8,r1
 .if \accumulate == 1
  add r2,r0,r5
  vldmia r0,{s16-s19}
  vldmia r2,{s20-s23}
  add r2,r2,r5
  vldmia r2,{s24-s27}
  add r2,r2,r5
  vldmia r2,{s28-s31}
 .else
 mov r2,#0
 vmov d8,r2,r2
 vmov d9,r2,r2
 vmov d10,r2,r2
 vmov d11,r2,r2
 vmov d12,r2,r2
 vmov d13,r2,r2
 vmov d14,r2,r2
 vmov d15,r2,r2
 .endif
 mov r2,r4
 .if \kind == 0
  vldmia r8!,{s0-s3}
  vldmia r7!,{s8-s11}
3:
  subs r2,r2,#2
  .if \hint & 1
   pld [r8,#112]
  .endif
  vmla.f32 s16,s8,s0
  vldmia r8!,{s4-s7}
  vmla.f32 s20,s8,s1
  vldmia r7!,{s12-s15}
  vmla.f32 s24,s8,s2
  .if \hint & 2
   pld [r7,#96]
  .endif
  vmla.f32 s28,s8,s3
  vmla.f32 s16,s12,s4
  vldmiane r8!,{s0-s3}
  vmla.f32 s20,s12,s5
  vldmiane r7!,{s8-s11}
  vmla.f32 s24,s12,s6
  vmla.f32 s28,s12,s7
  bne 3b
 .elseif \kind == 1
  add r11,r8,r4,lsl #2
3:
  vldmia r8!,{s0-s3}
  vldmia r11!,{s4-s7}
  .irp i,0,1,2,3
   .if \hint & 2
    pld [r7,#128]
   .endif
   vldmia r7!,{s8-s15}
   vmla.f32 s16,s8,s\i
   .if \i == 0
    vmla.f32 s24,s8,s4
   .elseif \i == 1
    vmla.f32 s24,s8,s5
   .elseif \i == 2
    vmla.f32 s24,s8,s6
   .else
    vmla.f32 s24,s8,s7
   .endif
  .endr
  subs r2,r2,#4
  bne 3b
 .elseif \kind == 2
  add r11,r8,r4,lsl #2
  add r12,r11,r4,lsl #2
  add lr,r12,r4,lsl #2
3:
  vldmia r8!,{s0-s1}
  vldmia r11!,{s2-s3}
  vldmia r7!,{s8-s15}
  .if \hint & 2
   pld [r7,#96]
  .endif
  vmla.f32 s16,s8,s0
  vldmia r12!,{s4-s5}
  vmla.f32 s20,s8,s2
  vldmia lr!,{s6-s7}
  vmla.f32 s24,s8,s4
  vmla.f32 s28,s8,s6
  vmla.f32 s16,s12,s1
  vmla.f32 s20,s12,s3
  vmla.f32 s24,s12,s5
  vmla.f32 s28,s12,s7
  subs r2,r2,#2
  bne 3b
 .else
3:
  .if \hint & 1
   pld [r8,#128]
  .endif
  vldmia r8!,{s0-s7}
  .if \hint & 2
   pld [r7,#128]
  .endif
  vldmia r7!,{s8-s15}
  batch4_step 1
  subs r2,r2,#2
  batch4_step 0
  bne 3b
 .endif
 .if \accumulate == 2
  @ Keep the K-slab partial dot independent until this last vector add.
  @ Avoid a separate temporary matrix and an extra traversal of the tile.
  vldmia r0,{s8-s11}
  add r8,r0,r5
  vldmia r8,{s12-s15}
  add r8,r8,r5
  vadd.f32 s16,s16,s8
  vadd.f32 s20,s20,s12
  vldmia r8,{s8-s11}
  add r8,r8,r5
  vldmia r8,{s12-s15}
  vadd.f32 s24,s24,s8
  vadd.f32 s28,s28,s12
 .endif
 add r8,r0,r5
 .if \kind == 1
  vstmia r0!,{s16-s23}
  vstmia r8,{s24-s31}
  subs r9,r9,#8
 .else
  vstmia r0!,{s16-s19}
  vstmia r8,{s20-s23}
  add r8,r8,r5
  vstmia r8,{s24-s27}
  add r8,r8,r5
  vstmia r8,{s28-s31}
  subs r9,r9,#4
 .endif
 bne 2b
 mul r8,r4,r6
 sub r0,r0,r6,lsl #2
 sub r7,r7,r8,lsl #2
 .if \kind == 1
  add r0,r0,r5,lsl #1
  add r1,r1,r4,lsl #3
  subs r3,r3,#2
 .else
  add r0,r0,r5,lsl #2
  add r1,r1,r4,lsl #4
  subs r3,r3,#4
 .endif
 bne 1b
 vmsr fpscr,r10
 vpop {d8-d15}
 pop {r4-r12,pc}
.size \name,.-\name
.endm
batch_kernel batch4,0,0
batch_kernel batch4_x,0,1
batch_kernel batch4_w,0,2
batch_kernel batch4_both,0,3
batch_kernel batch8_rows,1,0
batch_kernel batch8_rows_w,1,2
batch_kernel batch4_rows,2,0
batch_kernel batch4_rows_w,2,2
batch_kernel batch4_long,3,0
batch_kernel batch4_long_both,3,3
batch_kernel batch4_acc,0,3,1
batch_kernel batch4_merge,0,3,2
