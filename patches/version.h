/* Version of this firmware, for the Version line of the system menu and the names of the files. Each unit has its own number there, so
 * it also shows when only one of them has been flashed. Raise it with every build that goes on a radio: 0x199 is 1.99, 0x200 is 2.0,
 * and with a fourth digit three of them follow the point: 0x1100 is 1.100.
 *
 * BUILT_FROM comes from the build tool: the short hash of the commit in a release, and "local" with six random digits in all that is built to try it.
 *
 * Stock has it in the code that shows it, not in a header, and nothing depends on it, with one exception: cwview-head looks at the main unit's, to
 * know whether that counts the characters of the decoded text, as it does from 1.123 on. */
#define VERSION 0x1157
#define MAJOR(version) ((version) >> ((version) > 0xfff ? 12 : 8))
#define MINOR(version) ((version) & ((version) > 0xfff ? 0xfff : 255))
