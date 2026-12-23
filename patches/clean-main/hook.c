/* Cleaner transmitting, main unit V1.81.
 *
 * CW edges. Stock goes up and down in a straight line of 200 samples, 4.2 ms, and its corners are what the neighbours hear as clicks. Here
 * it is 288 samples, 6 ms, along a curve that starts and ends level. From 10 to 90 % it takes 3.0 ms, stock 3.3. The length of a dit at
 * half its height is the same. Stock's own code goes on counting, in 288 steps now; patch.toml has them. */

/* Replaces "vmul.f32 s14, s15, =0.75" at both places that count: s15 is how far it is, 0 to 1, and s14 is what is sent. The curve is
 * 6p^5 - 15p^4 + 10p^3. No other register may change, nor the flags, which the next instruction looks at. */
__attribute__((naked)) void edge(void)
{
    __asm__("vpush {s0}\n"
            "vmov.f32 s14, #6.0\n vmul.f32 s14, s14, s15\n"
            "vmov.f32 s0, #15.0\n vsub.f32 s14, s14, s0\n vmul.f32 s14, s14, s15\n"
            "vmov.f32 s0, #10.0\n vadd.f32 s14, s14, s0\n vmul.f32 s14, s14, s15\n"
            "vmul.f32 s14, s14, s15\n vmul.f32 s14, s14, s15\n"
            "vmov.f32 s0, #0.75\n vmul.f32 s14, s14, s0\n"
            "vpop {s0}\n bx lr");
}
