/* When the program fails, head unit V1.81. Stock's answer to a fault of the processor is an endless loop: the screen and the knobs are dead, and so is
 * POWER, because this unit has to ask the main unit to switch off. Here it starts again, as stock does after a failure of the supply. The main unit goes
 * on meanwhile, without transmitting. What is set is saved already, but for the last second. It does not use the stack, because that may be what is
 * wrong. */
__attribute__((naked)) void start_again(void)
{
    __asm__("cpsid i\n ldr r0, =0xe000ed0c\n ldr r1, =0x05fa0004\n str r1, [r0]\n dsb\n b .\n .ltorg");
}
