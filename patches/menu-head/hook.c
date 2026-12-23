/* The system menu opens with the line that was shown last, head unit V1.81. After power-on it starts with the first one.
 *
 * Stock starts it with the line whose number is in the first word of what the menus save, but never writes one there. That word has our
 * choices for User define 2 to 4 (define.h). Stock took them for a line too, and if there is none with that number it cleared the
 * word: SAVE then lost the choices. */
#include "../menu.h"

#define PAGE (*(int *)0x20008864)                             /* 0 after power-on; keyer-head makes room here */
#define menu ((void (*)(const struct item *, int, int *, int, int))0x080108dd)
#define steps ((int (*)(int))0x08012ea5)                      /* of a knob since the last call */

void system_menu(const struct item *items, int count, int *first, int region, int one_line)
{
    (void)first;
    menu(items, count, &PAGE, region, one_line);
}

int menu_dial(int knob, int page, int one_line)               /* again and again while a menu is open; the menus of one line are not ours */
{
    if (!one_line)
        PAGE = page;
    return steps(knob);
}

/* Replaces the call that reads the main dial. The menu has its line in r11. */
__attribute__((naked)) void read_dial(void) { __asm__("mov r1, r11\n ldr r2, [sp, #0x48]\n b menu_dial"); }
