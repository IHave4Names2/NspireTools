ENTRY(entry)
SECTIONS {
	. = 0;
	.text : { *(.entry) *(.text*) }
	.rodata : { *(.rodata*) }
	.data : { . = ALIGN(4); *(.data*) *(.got*) }
	.bss : { . = ALIGN(4); *(.bss*) *(COMMON) . = ALIGN(8); image_end = .; }
	/DISCARD/ : { *(.ARM.exidx*) *(.ARM.extab*) *(.ARM.attributes) *(.comment) }
}
