/* System menu, page Mic: the limiter for SSB, head unit V1.81. The main unit has it, and takes a change with the next transmission. */
#include "../menu.h"
#include "../clean.h"

#define OFF 0x40                                              /* in the byte of the battery. 0, on, is what a radio has that never saved it */

static int clean_now(int which) { return (void)which, !(OUR_BYTES[1] & OFF); }
static void choose_clean(int which, int n)
{
    (void)which;
    OUR_BYTES[1] = (unsigned char)((OUR_BYTES[1] & ~OFF) | (n ? 0 : OFF));
}
static const char *clean_name(int which, int n, char *room) { return (void)which, (void)room, n ? "On" : "Off"; }
const struct setting clean_tx = {0, 1, clean_now, choose_clean, clean_name, 0};

unsigned clean_word(void) { return (unsigned)!clean_now(0) << CLEAN_OFF_AT; }                 /* timer interrupt */
