/* When the program fails, main unit V1.81.
 *
 * Stock's answer to a fault of the processor is an endless loop. The supply stays on, the transmitter stays as it is, and the head has nobody who
 * switches the radio off: one has to pull the DC cable. Here the unit starts again. That opens all of its outputs, so the transmitter and the supply
 * go off, and the radio is off or comes up anew.
 *
 * But not when the radio has just been switched off. Stock goes on after it has cut the supply (0x0800c4cc), while the voltage falls, and sooner or
 * later the processor fails. A start at that moment switches the supply on again: the main unit runs, and the head, which has had too little voltage
 * as well, may not. So once the supply is cut this stands still, as stock does, until the voltage is gone. */

/* As at power-on: nothing in RAM is to look like something that is going on. Only the stack stays. It is not used here, because it may be what is
 * wrong. Also for comm-main. */
__attribute__((naked)) void start_again(void)
{
    __asm__("cpsid i\n ldr r0, =0x40020414\n ldr r0, [r0]\n lsls r0, r0, #23\n 2: bpl 2b\n"                        /* PB8 holds the supply */
            "ldr r0, =0x2000db30\n ldr r1, =0x2002f800\n movs r2, #0\n"
            "1: str r2, [r0], #4\n cmp r0, r1\n blo 1b\n dsb\n"
            "ldr r0, =0xe000ed0c\n ldr r1, =0x05fa0004\n str r1, [r0]\n dsb\n b .\n .ltorg");
}
