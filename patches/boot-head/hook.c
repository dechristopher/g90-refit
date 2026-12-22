/* Start-up screen, head unit V1.81: the name under the logo, XIEGU or the callsign, is golden, so this firmware shows at once. */
#define set_colour ((void (*)(unsigned))0x080153e1)           /* 0xBBGGRR */
#define print_in ((void (*)(const char *, const void *, int, int))0x08016d45)

#define GOLD 0x45bcf6                                         /* #f6bc45; the screen has 5, 6 and 5 bits, so it shows #f6ba41 */
#define WHITE 0xffffff                                        /* what the screen starts with */

void boot_name(const char *name, const void *box, int align, int length)
{
    set_colour(GOLD);
    print_in(name, box, align, length);
    set_colour(WHITE);
}
