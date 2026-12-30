/* From the Ndless SDK. Any copyright is dedicated to the Public Domain.
 * http://creativecommons.org/publicdomain/zero/1.0/ */
	.section .text.crtn, "ax", %progbits
	.arm
	.weak exit /* If linked without newlib, used by crt0. Can't be defined in crt0, as newlibs exit is also weak */
	.type exit, %function
exit:
	b __crt0_exit
