/* 0.5, 0.2 and 0.1 W, shared by both units. Stock's setting is a whole number of watts, 1 to 20, in a byte that goes to the main unit. For less
 * than that it is 1, and a byte of the frame that no stock unit looks at says how much less: like SCROLL_BYTE (zoom.h) it is a part of stock's
 * 0x0000aa55. An older head leaves it 0, and an older main unit does not know it and sends 1 W. */
#pragma once
#define MILLIWATT_BYTE 3
#define LESS_BITS 0x7f                                       /* fm.h has the other one */
enum { NOT_LESS, HALF_A_WATT, FIFTH_OF_A_WATT, TENTH_OF_A_WATT, MILLIWATTS };
static const unsigned char tenths_of_a_watt[MILLIWATTS] = {10, 5, 2, 1};

#ifdef __ARM_ARCH_7M__                                        /* the head unit */
#define LESS_POWER (*(volatile unsigned char *)0x2000894f)     /* NEWER->less_power in saved.h: which one; 255 = never saved */
static inline int main_unit_knows_less(void)                  /* its version is in every frame; 0 = none has come yet. V2.0 is 0x200 */
{
    unsigned v = *(const volatile unsigned *)0x2000567c >> 16;
    return v >= 0x1134 || (v >= 0x200 && v < 0x1000);
}
static inline int less_than_1_w(void)                         /* 0 = not less */
{
    int less = LESS_POWER;
    return less < MILLIWATTS && *(const volatile unsigned char *)0x20005818 == 1 && main_unit_knows_less() ? less : NOT_LESS;
}
#endif
