/* Supply voltage, head unit V1.81: the reading at the top right turns amber below 12.0 V and red below 11.5 V.
 *
 * The main unit sends one raw sample with every frame, so the readings vote: a colour changes after about two seconds of more
 * readings for it than against it. While transmitting, and just after, the battery sags, so nothing is counted. */

#define VOLTS (*(const unsigned char *)0x2000567b)            /* in tenths, as shown */
#define TRANSMITTING (*(const unsigned *)0x20005680 >> 30 & 1)        /* in the same frame */
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */

enum { AMBER_BELOW = 120, RED_BELOW = 115, BACK = 2, NO_READING = 50 };       /* tenths of a volt; BACK: this much more to go back */
enum { VOTES = 47, SETTLE = 12 };                             /* frames, of 43 ms */

struct supply {
    unsigned char level : 2, settle : 6;                      /* level: of colours[] */
    signed char votes;                                        /* for a worse level, or if negative for a better one */
};
#define SUPPLY ((struct supply *)0x2000885e)                  /* after USER of volume-head; keyer-head makes room here */
_Static_assert(sizeof(struct supply) == 2, "keyer-head reserves this much");

static const unsigned colours[] = {0xffffff, 0x00bfff, 0x4040ff};
static const unsigned char below[] = {AMBER_BELOW, RED_BELOW, 0};

void voltage_colour(void)                                     /* once for each frame; stock then prints the number and its V */
{
    struct supply *s = SUPPLY;
    int volts = VOLTS;
    if (TRANSMITTING) {
        s->settle = SETTLE;
    } else if (s->settle) {
        s->settle--;
    } else if (volts >= NO_READING) {
        if (volts < below[s->level])
            s->votes++;
        else if (s->level && volts >= below[s->level - 1] + BACK)
            s->votes--;
        else if (s->votes)
            s->votes += s->votes < 0 ? 1 : -1;
        if (s->votes >= VOTES || s->votes <= -VOTES) {
            s->level += s->votes > 0 ? 1 : -1;
            s->votes = 0;
        }
    }
    set_colour(colours[s->level]);
}
