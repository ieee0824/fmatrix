.section .text.boot,"ax"
.global _start
_start:
    cpsid if
    ldr sp,=0x00f00000
    @ Enable VFPv2 access and execution.
    mrc p15, 0, r0, c1, c0, 2
    orr r0, r0, #0xf00000
    mcr p15, 0, r0, c1, c0, 2
    mov r0, #0
    mcr p15, 0, r0, c7, c5, 4
    mov r1, #0x40000000
    vmsr fpexc, r1
    @ VFPv2 run-fast mode, no software handler for subnormal values.
    mov r1, #0x03000000
    vmsr fpscr, r1
    ldr r1, =__bss_start
    ldr r2, =__bss_end
1:  cmp r1, r2
    strlo r0, [r1], #4
    blo 1b
    bl monitor
2:  b 2b

.section .rodata,"a"
.balign 4
.global fallback, fallback_end, board_key
fallback:
.incbin "../build/app.bin"
fallback_end:
board_key:
.incbin "../.local/update.key"
