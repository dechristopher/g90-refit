/* Prosigns that have no character of their own, for the line of decoded text: the same ones as in the owner's UV-K1 firmware. BT, AR
 * and KN stay = + and (.
 *
 * On its way through the main unit and to the head each is one byte, 1 to 6, so it is never cut in two. The head shows its letters,
 * underlined. The codes are as in keyer.h: read from the right, 0 = dit, 1 = dah, and the leftmost 1 only marks the end. */
static const char prosign_letters[][4] = {"SK", "BK", "KA", "SN", "UR", "SOS"};
static const unsigned short prosign_codes[] = {
    0b1101000,                                 /* SK ...-.-, which can be keyed in a message as > */
    0b11010001,                                /* BK -...-.- */
    0b110101,                                  /* KA -.-.- */
    0b101000,                                  /* SN ...-. */
    0b1010100,                                 /* UR ..-.-. */
    0b1000111000,                              /* SOS ...---... */
};
enum { PROSIGNS = sizeof prosign_codes / sizeof *prosign_codes, LONGEST_CODE = 9 };

static inline char prosign(unsigned code)      /* 0 = it is none */
{
    for (int i = 0; i < PROSIGNS; i++)
        if (prosign_codes[i] == code)
            return (char)(i + 1);
    return code == 0b100010 ? '&' : 0;         /* AS .-... */
}
