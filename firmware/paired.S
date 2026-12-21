.syntax unified
.cpu arm1176jzf-s
.arm
.text
.align 5
.global pair_update
.type pair_update,%function
@ void pair_update(row, next, u, v, list, count)
@ Two distinct rows, nonzero count in [1,32], strictly increasing column
@ indices. Every group of two columns addresses four different words.
pair_update:
 push {r4-r11,lr}
 ldr r4,[sp,#36]
 ldr r5,[sp,#40]
 subs r5,r5,#2
 blo .Ltail
.Lmore:
 ldmia r4!,{r6-r9}
 subs r5,r5,#2
 ldr r10,[r0,r6,lsl #2]
 ldr r11,[r1,r6,lsl #2]
 ldr r12,[r0,r8,lsl #2]
 ldr lr,[r1,r8,lsl #2]
 smlad r10,r2,r7,r10
 smlad r11,r3,r7,r11
 smlad r12,r2,r9,r12
 smlad lr,r3,r9,lr
 str r10,[r0,r6,lsl #2]
 str r11,[r1,r6,lsl #2]
 str r12,[r0,r8,lsl #2]
 str lr,[r1,r8,lsl #2]
 bhs .Lmore
.Ltail:
 tst r5,#1
 popeq {r4-r11,pc}
 ldmia r4,{r6,r7}
 ldr r8,[r0,r6,lsl #2]
 ldr r9,[r1,r6,lsl #2]
 smlad r8,r2,r7,r8
 smlad r9,r3,r7,r9
 str r8,[r0,r6,lsl #2]
 str r9,[r1,r6,lsl #2]
 pop {r4-r11,pc}
.size pair_update, .-pair_update
