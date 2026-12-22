@ QEMU-only entry. No SD, firmware, USB controller, or update key.
.section .text.boot,"ax"
.global _start
_start:
    cpsid aif
    ldr sp, =0x00f00000
    mrc p15, 0, r0, c1, c0, 2
    orr r0, r0, #0xf00000
    mcr p15, 0, r0, c1, c0, 2
    mov r0, #0
    mcr p15, 0, r0, c7, c5, 4
    mov r1, #0x40000000
    vmsr fpexc, r1
    @ VFP11 run-fast mode. The checker uses only exact integer fixtures.
    mov r1, #0x03000000
    vmsr fpscr, r1
    ldr r1, =__bss_start
    ldr r2, =__bss_end
1:  cmp r1, r2
    strlo r0, [r1], #4
    blo 1b
    bl cache_on
    bl check
2:  b 2b
