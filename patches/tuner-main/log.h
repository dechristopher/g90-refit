/* What the tuner does, as text on the COMM jack of the main unit, the one that it is flashed through: 115200 baud, 8N1. Stock shows a page there
 * once a second, with its version and for how long it runs. It is quiet while this goes out.
 *
 * Each line begins with $ and ends with * and the exclusive or of all that is in between, as in NMEA. tools/tunerlog.py reads it.
 *
 *   $T,number,version,Hz,test,setting before
 *   $P,ms,forward ...                           the power comes up: a mean of every 8 ms, in steps of the converter (3 digits)
 *   $R,time,why,setting,wait,trace              a reading. Time in 0.1 ms. The trace has all samples, half a ms apart, 3 digits forward, 3 back
 *   $M,forward,back,reflection                  what it made of it, in 1/10 steps of the converter, and in 1/1000. Less than 0: nothing can
 *                                               be seen, and this is the most that it can be
 *   $F,ohms,reactance,coils,capacitors,error    the antenna at last, in 1/10 ohm, what the parts are, in % of what we think, and how badly
 *                                               the readings fit to that, in tenths; 10 is as expected
 *   $S,time,moves,setting                       stock's search, and what it found
 *   $E,outcome,how,setting,SWR,time,moves,readings,relays,about  ours. Relays: how long they took, in half ms; about: 1 = SWR by calculation
 *
 * The last ones stay in memory until it is switched off, and the page "Tuner Test" can have them sent again. */

struct log {
    unsigned magic;                                           /* this memory is not cleared at start-up */
    int length, sent;                                         /* bytes; sent: or on their way */
    unsigned again;                                           /* last number that the page has sent */
    unsigned report[REPORT_WORDS];
    unsigned char sum;
    char text[];
};
#define LOG ((struct log *)0x20010000)
enum { LOG_END = 0x20014800, LOG_SIZE = LOG_END - 0x20010000 - (int)sizeof(struct log), LOG_MAGIC = 0x54554e45 };

#define DMA ((volatile unsigned *)0x40026400)
enum { CLEAR = 0x0c / 4, CLEAR_7 = 0x0f400000, STREAM_7 = 0xb8 / 4, ON = 1, TO_USART1 = 0x08000440 };          /* channel 4, bytes, from memory */
#define USART1 ((volatile unsigned short *)0x40011000)
#define stock_write ((int (*)(int, const char *, int))0x0800ac25)

static int log_is_ready(void) { return LOG->magic == LOG_MAGIC; }
static int log_is_busy(void) { return DMA[STREAM_7] & ON || LOG->sent < LOG->length; }
static void stop_sending(void)
{
    DMA[STREAM_7] = 0;
    while (DMA[STREAM_7] & ON)
        ;
}
static void prepare_log(void)
{
    if (log_is_ready())
        return;
    LOG->length = LOG->sent = 0;
    LOG->again = LOG->sum = 0;
    for (int i = 0; i < REPORT_WORDS; i++)
        LOG->report[i] = 0;
    LOG->magic = LOG_MAGIC;
}
static void send_log(void)                                    /* main loop: the next part, if there is one */
{
    if (DMA[STREAM_7] & ON || LOG->sent >= LOG->length)
        return;
    DMA[CLEAR] = CLEAR_7;
    DMA[STREAM_7 + 1] = (unsigned)(LOG->length - LOG->sent);
    DMA[STREAM_7 + 2] = (unsigned)&USART1[2];
    DMA[STREAM_7 + 3] = (unsigned)&LOG->text[LOG->sent];
    LOG->sent = LOG->length;
    USART1[10] |= 0x80;
    DMA[STREAM_7] = TO_USART1;
    DMA[STREAM_7] = TO_USART1 | ON;
}

static int next_tune(int from)                                /* where one begins, or -1 */
{
    for (int i = from; i + 2 < LOG->length; i++)
        if (LOG->text[i] == '$' && LOG->text[i + 1] == 'T')
            return i;
    return -1;
}
static int logged(void)
{
    int n = 0;
    for (int i = next_tune(0); i >= 0; i = next_tune(i + 1))
        n++;
    return n;
}
static void put(char c)                                       /* the oldest tune makes room */
{
    if (LOG->length == LOG_SIZE) {
        int gone = next_tune(1);
        if (gone < 0)
            return;                                           /* this one alone is too long */
        for (int i = gone; i < LOG->length; i++)
            LOG->text[i - gone] = LOG->text[i];
        LOG->length -= gone;
        LOG->sent = LOG->sent > gone ? LOG->sent - gone : 0;
    }
    LOG->text[LOG->length++] = c;
    LOG->sum ^= (unsigned char)c;
}
static void put_hex(unsigned n, int digits)
{
    while (digits--)
        put("0123456789ABCDEF"[n >> 4 * digits & 15]);
}
static void put_number(int n)                                 /* with a comma in front */
{
    char digits[10];
    int count = 0;
    put(',');
    if (n < 0)
        put('-'), n = -n;
    do
        digits[count++] = (char)('0' + n % 10);
    while (n /= 10);
    while (count)
        put(digits[--count]);
}
static void put_setting(unsigned word) { put(','), put_hex(word, 6); }
static void start_line(char kind) { put('$'), LOG->sum = 0, put(kind); }
static void end_line(void)
{
    unsigned sum = LOG->sum;
    put('*'), put_hex(sum, 2), put('\r'), put('\n');
}
