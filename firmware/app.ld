ENTRY(run)
SECTIONS {
 . = 0x01000000;
 .entry : { LONG(0xea000000) LONG(0x31414d46) KEEP(*(.entry)) }
 .text : { *(.text*) }
 .rodata : { *(.rodata*) }
 .data : { *(.data*) }
 .bss : { *(.bss*) *(COMMON) }
 ASSERT(run == 0x01000008, "app entry moved")
 ASSERT(SIZEOF(.bss)==0, "use stack or designated workspace")
 ASSERT(. <= 0x0107fc00, "application slot overflow")
 /DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) }
}
