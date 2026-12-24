/* System menu, page Audio: the sound of the sidetone, head unit V1.81. The main unit makes it, and plays a sample of each new choice. */
#include "../menu.h"
#include "../sidetone.h"

enum { AT = 4 };                                              /* in the byte of the battery */

static int sound_now(int which)
{
    int n = OUR_BYTES[1] >> AT & 3;
    return (void)which, n < SOUNDS ? n : SOFT;
}
static void choose_sound(int which, int n)
{
    (void)which;
    OUR_BYTES[1] = (unsigned char)((OUR_BYTES[1] & BATTERY_BITS) | n << AT);
}
static const char *sound_name(int which, int n, char *room)
{
    static const char names[][6] = {"Soft", "Warm", "Stock"};
    return (void)which, (void)room, names[n];
}
static void hear(int y) { (void)y; }                          /* nothing to see, but a list with a sample makes each choice at once */
const struct setting sidetone_sound = {0, SOUNDS - 1, sound_now, choose_sound, sound_name, hear};

unsigned sidetone_word(void) { return (unsigned)sound_now(0) << SOUND_AT; }                   /* timer interrupt */
