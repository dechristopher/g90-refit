/* Version of this firmware, for the Version line of the system menu and the names of the files. Each unit has its own number there, so
 * it also shows when only one of them has been flashed. Raise it with every build that goes on a radio: 0x183 is 1.83, 0x210 is 2.10.
 *
 * Nothing depends on the number: stock has it in the code that shows it, not in a header, and neither unit looks at the other's. */
#define VERSION 0x189
