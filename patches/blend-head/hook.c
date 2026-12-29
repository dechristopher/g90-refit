/* See-through columns, head unit V1.81. Only speed: every pixel comes out as in stock.
 *
 * The usual screen is painted into a picture in memory, and what is under the curve of the scope is see-through: 160 vertical lines, some 6000 pixels in
 * each picture. Stock's graphics library mixes the colours one pixel at a time. For each it asks where the picture is, locks it, works out the
 * address, unlocks it, turns the 16-bit colour into a 24-bit one, mixes, turns it back, and does the first half again to write it: 800 clock cycles,
 * and so more than half of the time that the head has for everything.
 *
 * Here the same is done with a pointer that goes down the column. It has the library's own tables and rounds as the library does. If something is not as it
 * is for the scope, such as a line that goes straight to the screen, stock's code draws it. */
struct picture {                                              /* what the library calls a memory device */
    const void *device;
    short x0, y0, width, height;
    int pitch, bits;                                          /* bytes from one row to the next; of a pixel */
    int marks;                                                /* where it is noted which pixels have been drawn, 0 = nowhere */
    unsigned short pixels[];
};
struct marks {
    short x0, y0, width, height;
    void (*const *functions)(void);                           /* the first one marks a pixel */
    int unused, pitch;
    unsigned char bits[];                                     /* the highest one is on the left */
};
struct context {                                              /* the fields used here */
    unsigned char gap0[0x10], how, layer, gap1[0x3c - 0x12];  /* how: bit 0 = invert what is there */
    const unsigned *colour;                                   /* as the picture has it */
    unsigned char gap2[0x60 - 0x40];
    int picture;                                              /* that is drawn into */
};
_Static_assert(__builtin_offsetof(struct context, colour) == 0x3c && __builtin_offsetof(struct context, picture) == 0x60, "layout");
struct device { const void *gap[3], *functions, *colours; };

#define CONTEXT (*(const struct context *const *)0x200003dc)
#define OBJECTS (*(char *const (**)[2])0x20008740)            /* the library's memory: a number, and where it is, behind 8 bytes of its own */
#define LAYERS ((const int *const *)0x200086fc)
#define ALPHAS ((const unsigned char *)0x20008460)            /* 0 = it covers */
#define KEEPS_ALPHA (*(const unsigned char *)0x200086ed)
#define IN_MEMORY ((const void *)0x080227cc)                  /* functions for a picture with 16 bits */
#define AS_ON_SCREEN ((const void *)0x08023988)               /* functions for its colours */
#define MARKS_A_PIXEL 0x08019635
#define FROM_6 ((const unsigned char *)0x080239b8)            /* the library's tables from 6 and 5 bits to 8, and back */
#define FROM_5 ((const unsigned char *)0x080239f8)
#define TO_6 ((const unsigned char *)0x08023a18)
#define TO_5 ((const unsigned char *)0x08023b18)

int quick_column(const struct device *const *device, int x, int y0, int y1)   /* 0 = it is something else, and nothing has been done */
{
    const struct context *c = CONTEXT;
    if ((*device)->functions != IN_MEMORY || (*device)->colours != AS_ON_SCREEN || c->how & 1 || KEEPS_ALPHA)
        return 0;
    struct picture *p = (void *)(OBJECTS[c->picture][1] + 8);
    struct marks *m = p->marks ? (void *)(OBJECTS[p->marks][1] + 8) : 0;
    if (m && (unsigned)m->functions[0] != MARKS_A_PIXEL)
        return 0;

    unsigned old = ALPHAS[LAYERS[c->layer][6]], new = 255 - old, ink = *c->colour;        /* how much of each colour is seen, of 256 */
    unsigned low = FROM_5[ink & 31] * new, middle = FROM_6[ink >> 5 & 63] * new, high = FROM_5[ink >> 11 & 31] * new;
    unsigned char *to = (unsigned char *)p->pixels + (y0 - p->y0) * p->pitch + 2 * (x - p->x0);
    unsigned char *mark = m ? m->bits + (y0 - m->y0) * m->pitch + ((x - m->x0) >> 3) : 0;
    unsigned char bit = m ? 0x80 >> ((x - m->x0) & 7) : 0;
    for (unsigned before = ~0u, mixed = 0; y0 <= y1; y0++) {
        unsigned was = *(unsigned short *)to;
        if (was != before) {                                  /* most are like the one above */
            unsigned l = low + FROM_5[was & 31] * old, n = middle + FROM_6[was >> 5 & 63] * old, h = high + FROM_5[was >> 11] * old;
            mixed = (unsigned)(TO_5[h >> 8] << 11 | TO_6[n >> 8] << 5 | TO_5[l >> 8]);
            before = was;
        }
        *(unsigned short *)to = (unsigned short)mixed;
        to += p->pitch;
        if (m)
            *mark |= bit, mark += m->pitch;
    }
    return 1;
}
__attribute__((naked)) void see_through_column(void)                      /* replaces the first instruction, which is done here if stock has to go on */
{
    __asm__("push {r0, r1, r2, r3, r4, lr}\n bl quick_column\n cmp r0, #0\n pop {r0, r1, r2, r3, r4, lr}\n it ne\n bxne lr\n"
            "push.w {r4, r5, r6, r7, r8, lr}\n ldr pc, =0x08015891\n .ltorg");
}
