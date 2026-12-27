/* CW messages, shared by both units. The head stores the text and the main unit does the timing. A message travels in the bits
 * of the zoom word that zoom.h leaves free, three characters per frame, round and round for as long as it plays:
 *
 *   bits 29-31  play number: 1 to 7, different for each start; 0 = nothing to play
 *   bits 24-28  part number: 0 is characters 0 to 2, 1 is 3 to 5, ...; 31 is the repeat pause
 *   bits 6-23   three characters as ASCII - 32, first one lowest, with END after the last; or the pause in half seconds
 *   bits 0-5    zoom
 *
 * The main unit answers in the low bits of the third word of its own frame: play number, and RUNNING until it has finished or
 * the paddle has stopped it. Lost frames do no harm: the part comes round again, and the main unit waits for it.
 *
 * While nothing plays, bits 6-9 are the debounce time for a straight key, in ms, XOR DEBOUNCE. So 0, which an older head sends,
 * means the default. Bits 10-23 and 27 are the notch filter then (notch.h), bits 24-25 the sound of the sidetone
 * (sidetone.h), and bit 26 is clean transmitting (clean.h).
 *
 * While the editor is open, the head sends play number 0 with part RECORD_PART. The paddle then only makes sidetone, and what
 * is keyed comes back in the same word: the last three characters from bit HEARD on, latest one lowest, and above them a 5 bit
 * count, so the head knows how many of the three are new. */
#define MAX_TEXT 75
#define PAUSE_PART 31
#define RECORD_PART 30
#define HEARD 4
#define HEARD_COUNT 18                         /* bit above HEARD */
#define VOICE_MODE(mode) ((mode) == 0 || (mode) == 2 || (mode) > 5)           /* LSB, USB, AM and FM: a voice message. Not the data modes */
#define END 63
#define RUNNING 8
#define DEBOUNCE 5                             /* ms, the default */
#define DEBOUNCE_MAX 15

/* By ASCII - 32, read from the right: 0 = dit, 1 = dah, and the leftmost 1 only marks the end. 0 = cannot be sent.
 * + = ( > are the prosigns AR, BT, KN and SK. */
static const unsigned char morse[64] = {
    ['0' - 32] = 0b111111, ['1' - 32] = 0b111110, ['2' - 32] = 0b111100, ['3' - 32] = 0b111000, ['4' - 32] = 0b110000,
    ['5' - 32] = 0b100000, ['6' - 32] = 0b100001, ['7' - 32] = 0b100011, ['8' - 32] = 0b100111, ['9' - 32] = 0b101111,
    ['A' - 32] = 0b110,    ['B' - 32] = 0b10001,  ['C' - 32] = 0b10101,  ['D' - 32] = 0b1001,   ['E' - 32] = 0b10,
    ['F' - 32] = 0b10100,  ['G' - 32] = 0b1011,   ['H' - 32] = 0b10000,  ['I' - 32] = 0b100,    ['J' - 32] = 0b11110,
    ['K' - 32] = 0b1101,   ['L' - 32] = 0b10010,  ['M' - 32] = 0b111,    ['N' - 32] = 0b101,    ['O' - 32] = 0b1111,
    ['P' - 32] = 0b10110,  ['Q' - 32] = 0b11011,  ['R' - 32] = 0b1010,   ['S' - 32] = 0b1000,   ['T' - 32] = 0b11,
    ['U' - 32] = 0b1100,   ['V' - 32] = 0b11000,  ['W' - 32] = 0b1110,   ['X' - 32] = 0b11001,  ['Y' - 32] = 0b11101,
    ['Z' - 32] = 0b10011,  ['/' - 32] = 0b101001, ['?' - 32] = 0b1001100, ['.' - 32] = 0b1101010, [',' - 32] = 0b1110011,
    ['+' - 32] = 0b101010, ['=' - 32] = 0b110001, ['(' - 32] = 0b101101, ['>' - 32] = 0b1101000};

/* What decoder-main is doing, for keyer-main. This word belongs to the stock decoder: 0 after start-up, and with it always small. */
#define RECEIVER (*(volatile unsigned *)0x2000d390)
enum {
    OPEN = 0x4f50454e,                         /* listening */
    ENDING,                                    /* we have started to transmit: it is still printing what came before */
    SHUT,                                      /* that is done. OPEN again after 0.3 s, and when it cannot be a gap between our words */
};

/* Our own keying as keyer-main hears it, in ms: its dit, and how long ago the key last moved, 60000 at most. */
#define OWN_DIT (*(volatile int *)0x2000dba0)
#define OWN_REST (*(volatile unsigned short *)0x2000dba4)
