.section .text.boot,"ax"
.global _start
_start:
    cpsid aif
    @ Onboard ACT on Pi Zero / Zero W: GPIO47, active low. Light up
    @ before any peripheral probing so a stall is visible without UART.
    ldr r3, =0x20200000
    mov r2, #(1 << 15)
    str r2, [r3, #0x2c]
    ldr r1, [r3, #0x10]
    bic r1, r1, #(7 << 21)
    orr r1, r1, #(1 << 21)
    str r1, [r3, #0x10]
    @ Some packed input records are not naturally aligned.
    mrc p15, 0, r1, c1, c0, 0
    bic r1, r1, #(1 << 1)
    orr r1, r1, #(1 << 22)
    mcr p15, 0, r1, c1, c0, 0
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
