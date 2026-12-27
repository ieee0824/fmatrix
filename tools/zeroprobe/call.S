// Preserve AAPCS callee-saved state across a Go call, including r10 (g).
#include "image.h"
.text
.global call_go
.type call_go, %function
call_go:
    push {r4-r11,r12,lr}
    vpush {d8-d15}
    ldr r2,=0x00e00200
    str sp,[r2]
    ldr r2,=GO_ENTRY
    blx r2
    ldr r2,=0x00e00200
    ldr sp,[r2]
    vpop {d8-d15}
    pop {r4-r11,r12,pc}
.ltorg
.section .rodata.return,"a"
.balign 4
.global return_kernel
return_kernel:
    .incbin "return.bin"
