@ Moving color stripes in ARM assembly, for the ARM926EJ-S in the TI-Nspire. Esc stops.
@ The easy functions can be called with bl: arguments in r0 to r3, the answer in r0.

        .text
        .arm
        .global main

@ r4 = the 320 x 240 pixels, r5 = how far the picture has moved
main:   push    {r4-r8, lr}
        bl      screen              @ r0 = where the pixels are
        mov     r4, r0
        mov     r5, #0

picture:
        mov     r0, r4
        mov     r2, #0              @ y
row:    mov     r1, #0              @ x
        add     r7, r2, r5
dot:    add     r3, r1, r7          @ color = x + y + moved
        eor     r3, r3, r2, lsl #6
        strh    r3, [r0], #2        @ write one pixel and go on to the next
        add     r1, r1, #1
        cmp     r1, #320
        blt     dot
        add     r2, r2, #1
        cmp     r2, #240
        blt     row

        ldr     r3, =0xFFFF         @ text(10, 10, "...", white)
        ldr     r2, =hello
        mov     r1, #10
        mov     r0, #10
        bl      text

        add     r5, r5, #2
        mov     r0, #16
        bl      frame               @ show it, 60 times a second
        mov     r0, #6              @ 6 is ESC
        bl      key
        cmp     r0, #0
        beq     picture

        mov     r0, #0
        pop     {r4-r8, pc}

        .data
hello:  .asciz  "Hello from ARM assembly!"
