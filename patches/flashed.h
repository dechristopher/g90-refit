/* The day on which somebody has flashed this unit, for the Version page. Whoever builds an image does not know it, so it is 0 there, and what makes the
 * file to flash fills it in (internal/firmware/flashed.go, web/js/refit.js).
 *
 * These two do not have the key, and a file is encrypted 16 bytes at a time. So each of the three numbers has 16 bytes for itself, and a release brings
 * along what they look like in the file for every year, month and day. The words only make sure that nothing else in the file is the same. */
struct flashed {
    unsigned char year;                                       /* since 2000 */
    char a[15];
    unsigned char month;                                      /* from 1 on */
    char b[15];
    unsigned char day;
    char c[15];
};
_Static_assert(sizeof(struct flashed) == 48, "three blocks");
static const volatile struct flashed flashed __attribute__((aligned(16), used)) = {0, "flashed (year) ", 0, "flashed (month)", 0, "flashed (day)  "};

/* The main unit's text about itself has 32 bytes, and the head can ask for any of them. These are behind the text, and 0 up to V1.160. */
enum { FLASHED_YEAR = 29, FLASHED_MONTH, FLASHED_DAY, TEXT_BYTES };
