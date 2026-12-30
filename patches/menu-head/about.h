/* The page behind the Version line: for each unit the version, and the commit that it was built from. It replaces stock's, which says BASE and APP
 * for the main unit and the head, and "loading".
 *
 * The main unit's version comes with every frame. What it was built from does not: the head has to ask for that one letter at a time, in stock's
 * way, and each takes 0.17 s. So the page is there at once, and the word is written as its letters come, with a cursor behind them and a dot for each
 * that is probably still to come: as many as the head's own word has. Stock asks for 32 letters. Here the comma behind the word is the end. */
#define ASK (*(volatile unsigned *)(SETTINGS + 0x48))         /* bits 28 to 30: about what, 3 = that text; bit 31: please; below: which letter */
#define REPLIES ((const volatile unsigned *)0x20005678)       /* the last frame. Second word, bit 2: it has heard; the fourth is the letter */
#define BUILT_KNOWN (*(unsigned char *)0x200080e4)            /* stock's: that word is there, until the menu is closed */
#define BUILT ((char *)0x20008108)                            /* stock's: room for 33 letters */
#define GOLD 0x45bcf6                                         /* as on the start-up screen: boot-head */
enum { PLEASE = 1u << 31, ABOUT_BUILT = 3 << 28, GOT_IT = 4, STOCKS_VERSION = 0x181 };
enum { HEAD_Y = 20, MAIN_Y = 59, FROM_Y = 100, RIGHT_X = 52, BUILT_LETTERS = 17 };
enum { NUMBER_ROW = 9, PROJECT_ROW = NUMBER_ROW + 3, BUILT_ROW = NUMBER_ROW + 14 };       /* below the name of a unit */
static const struct font digits = {(const void *)0x080219dc, 8, 25};          /* those of the frequency */

static const char version_text[] = BUILT_FROM ", from V1.81";                 /* as in version-main. The build tool finds it in a file, too */

static int copy_word(char *to, const char *from)              /* up to the comma */
{
    int n = 0;
    for (; n < BUILT_LETTERS && from[n] && from[n] != ','; n++)
        to[n] = from[n];
    to[n] = 0;
    return n;
}

static int has_answered(unsigned bit, int x)                  /* the main unit; the cursor blinks. 0 = it does not, or a key is down */
{
    for (int ms = 0; ms < 1000 && !KEYS; ms++) {
        if ((REPLIES[1] & GOT_IT) == bit)
            return 1;
        box(x, MAIN_Y + BUILT_ROW, x + 4, MAIN_Y + BUILT_ROW + 6, TICKS >> 8 & 1 ? GOLD : BLACK);
        delay_ms(1);
    }
    return 0;
}

static void ask_for_built(int likely)                         /* letters */
{
    int n = 0, x = RIGHT_X, answers = 1;
    for (int i = 0; i < likely; i++)
        box(x + 6 * i + 2, MAIN_Y + BUILT_ROW + 3, x + 6 * i + 3, MAIN_Y + BUILT_ROW + 4, DARK);
    while (!BUILT_KNOWN && answers) {
        ASK = PLEASE | ABOUT_BUILT | (unsigned)n;
        answers = has_answered(GOT_IT, x);
        ASK &= ~PLEASE;                                       /* and then it gives the letter */
        answers = answers && has_answered(0, x);
        BUILT[n] = answers ? (char)REPLIES[3] : 0;
        BUILT[n + 1] = 0;
        BUILT_KNOWN = answers && (n == BUILT_LETTERS || !BUILT[n] || BUILT[n] == ',');
        if (BUILT_KNOWN || !answers)
            break;
        write_small(BUILT + n++, x, MAIN_Y + BUILT_ROW, GOLD);
        x += small.width;
    }
    ASK = 0;
    BUILT[n] = 0;
    box(BUILT_KNOWN ? x : RIGHT_X, MAIN_Y + BUILT_ROW, 159, MAIN_Y + BUILT_ROW + 6, BLACK);     /* a part of it could be taken for all */
    if (!BUILT_KNOWN && !KEYS)
        write_small("no answer", RIGHT_X, MAIN_Y + BUILT_ROW, GRAY);
}

static void draw_unit(const char *name, int y, unsigned has, const char *built)
{
    char room[12];
    write_small(name, 3, y, GRAY);
    if (!has)                                                 /* the main unit is silent */
        return;
    format(room, "%X.%X", MAJOR(has), MINOR(has));
    write(room, 3, y + NUMBER_ROW, &digits, GOLD, BLACK);
    write_small(has == STOCKS_VERSION ? "stock" : "g90-refit", RIGHT_X, y + PROJECT_ROW, LIGHT);
    write_small(built, RIGHT_X, y + BUILT_ROW, GOLD);
}

static void show_version(void)
{
    static const char regions[][6] = {"CHN", "JP", "ASIA", "EU", "NA", "OTHER"};
    unsigned main = MAIN_VERSION, keys;
    char built[BUILT_LETTERS + 1];
    clear_screen();
    write_large("Version", 3, 0, WHITE);
    box(0, 16, 159, 16, GRAY);
    int letters = copy_word(built, version_text);
    draw_unit("Head unit", HEAD_Y, VERSION, built);
    draw_unit("Main unit", MAIN_Y, main, BUILT_KNOWN && main != STOCKS_VERSION ? BUILT : "");
    write_small("from stock V1.81", 3, FROM_Y, LIGHT);
    if (REGION < sizeof regions / sizeof *regions) {          /* not every radio has one */
        int x = 157 - small.width * length(regions[REGION]);
        write_small(regions[REGION], x, 6, GRAY);
        write_small("region", x - 7 * small.width, 6, GRAY);
    }
    write_large("EXIT", 86, KEY_ROW, WHITE);
    keys = keys_at_start();
    while (KEYS)                                              /* the one that has opened the page */
        delay_ms(1);
    if (main && main != STOCKS_VERSION && !BUILT_KNOWN)
        ask_for_built(letters);
    while (key(&keys) == NOTHING)
        no_steps();
}
