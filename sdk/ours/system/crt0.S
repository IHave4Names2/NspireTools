/* From the Ndless SDK (public domain), changed for NspireTools: remembers what main gets. */
	.text
	.arm
__base: .global __base /* For backwards compatibility */
_start: .global _start
	/* r12 doesn't need to be pushed, but this preserves 8-byte stack alignment */
	push {r4-r12,lr}
	str  sp, __crt0_savedsp
	str  r0, __crt0_argc
	str  r1, __crt0_argv
	bl initialise_monitor_handles /* Grab stdin, -out and -err, required for newlib */
	bl __cpp_init /* C++ static initializers */
	ldr r0, __crt0_argc
	ldr r1, __crt0_argv
	bl main
	push {r0, r1} /* r0 for return value, r1 for stack alignment */
	bl __cpp_fini /* C++ static destructors */
	pop {r0, r1}
	bl exit /* Jump to newlibs exit, which calls functions registered by atexit */

__crt0exit: .global __crt0exit /* For backwards compatibility */
__crt0_exit: .global __crt0_exit
	ldr sp, __crt0_savedsp
	pop {r4-r12,pc}

__crt0_savedsp: .global __crt0_savedsp
	.long 0
__crt0_argc: .global __crt0_argc
	.long 0
__crt0_argv: .global __crt0_argv
	.long 0

/* If linked with -nostdlib */
	.weak initialise_monitor_handles
	.type initialise_monitor_handles, %function
initialise_monitor_handles:
	bx lr

/* newer C libraries mention these; __cpp_init and __cpp_fini do their work */
	.weak _init
	.type _init, %function
_init:
	.weak _fini
	.type _fini, %function
_fini:
	bx lr

__cpp_init: .global __cpp_init
	push {r4, r5, r6, lr}
	ldr r4, =__nt_init_start
	ldr r5, =__nt_init_end
1:	cmp r4, r5
	popeq {r4, r5, r6, pc}
	ldr r0, [r4], #4
	cmp r0, #0
	cmnne r0, #1
	beq 1b
	mov lr, pc
	bx r0
	b 1b

__cpp_fini: .global __cpp_fini /* the other way around */
	push {r4, r5, r6, lr}
	ldr r5, =__nt_fini_start
	ldr r4, =__nt_fini_end
1:	cmp r4, r5
	popeq {r4, r5, r6, pc}
	ldr r0, [r4, #-4]!
	cmp r0, #0
	cmnne r0, #1
	beq 1b
	mov lr, pc
	bx r0
	b 1b
	.pool
