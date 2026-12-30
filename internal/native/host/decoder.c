/* The CW decoder and what finds a station, for the computer. The same functions are in decoder.go. */
#include <math.h>
#include <stdlib.h>
#define root sqrtf
#define sine sinf
#define cosine cosf
static char meaning(unsigned code);
#include "prosign.h"
#include "decoder-main/decoder.h"
#include "decoder-main/finder.h"

static __thread struct finder *finder;
static void wide(complex z) { if (finder) collect(finder, z); }

static char meaning(unsigned code)
{
    for (unsigned i = 1; i < 64 && !prosign(code); i++)
        if (morse[i] == code)
            return (char)(' ' + i);
    return prosign(code);
}

struct both { struct front f; struct decoder d; };

struct both *start(float tone, float from, float to, unsigned at)
{
    struct both *b = malloc(sizeof *b);
    prepare(&b->d), allow(&b->d, from, to), restart(&b->d, &b->f, tone);
    b->f.in = b->d.done = b->d.read = at;
    for (int i = 0; i < SPEEDS; i++)
        b->d.path[i].at = at;
    return b;
}

static void work(struct both *b, int keyed) { while (decode(&b->d, &b->f, keyed)) {} }

/* What comes out goes to out, with a 0 behind it. */
void hear(struct both *b, const float *x, int n, char *out)
{
    for (int i = 0; i < n; i++) {
        received(&b->f, x[i]);
        work(b, 0);
        for (; b->d.text.out != b->d.text.in; b->d.text.out++)
            *out++ = b->d.text.c[b->d.text.out % TEXT];
    }
    *out = 0;
}

/* Only the filters: how many samples come out of them, and those themselves. */
int only_filter(struct both *b, const float *x, int n, float *out)
{
    while (n--)
        received(&b->f, *x++);
    for (unsigned i = 0; i < b->f.in; i++)
        *out++ = b->f.iq[i % IQ].re, *out++ = b->f.iq[i % IQ].im;
    return (int)b->f.in;
}

/* Noise, then so often a gap in our own keying that is heard, and then the rest: what comes out of that? */
void again(struct both *b, const float *x, int before, int gaps, int gap, int n, char *out)
{
    for (int i = 0; i < before; i++)
        received(&b->f, x[i]), work(b, 0);
    for (; gaps >= 0; gaps--) {
        b->d.text.any = 1;
        for (int i = 0; i < 640 * 24; i++)
            received(&b->f, 0), work(b, 1);
        for (int i = 0; gaps && i < gap; i++)
            received(&b->f, x[before++]), work(b, 0);
    }
    b->d.text.out = b->d.text.in;
    hear(b, x + before, n - before, out);
}

/* out: whether it has found a station, and the Hz, every 384 samples. -1: not yet */
void search(float tone, float from, float to, const float *x, int n, int *out)
{
    struct finder *w = calloc(1, sizeof *w);
    struct both *b = start(tone, from, to, 0);
    finder = w, begin(finder);
    for (int i = 0; i < n; i++) {
        received(&b->f, x[i]);
        find(w, &b->d, from, to);
        if (i % 384 == 383)
            *out++ = w->heard < SOON ? -1 : w->found, *out++ = w->hz;
    }
    finder = 0;
    free(b), free(w);
}
