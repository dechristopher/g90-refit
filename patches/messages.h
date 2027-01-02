#pragma once
/* What keyer-head shares with voice-head. Both units' side of it is in keyer.h and voice.h. */
struct play { volatile unsigned char message, number, part, released, page; };              /* message: 1 to 4, 0 = idle */
#define PLAY ((struct play *)0x20008858)                      /* patch.toml moves the heap up, so start-up clears this too */
#define MICROPHONE_KEY 0x400u                                 /* in the word of the keys that are down */
enum { NO_PAGE, CW_PAGE, VOICE_PAGE = 0x80 };                 /* page: the one that is open. voice-head has more in the lower bits */

void show(const char *what, int n, const char *text, int ms);                 /* the small window: "MEM 1" and up to 8 letters */
int voice_pause(int n);                                       /* before voice message n repeats, in half seconds; 0 = it does not */
int keep_voice_pause(int n, int pause);                       /* 1 = it is in the flash */
int power_is_held(void);                                      /* asked all the time on a page: POWER has been down for so long that it switches off */
int leave_page(void);                                         /* once all keys are up: back to the main screen, or to the menu. Returns 0 */
int edit_message(int n);                                      /* the page for one: CW messages in CW, voice messages in the voice modes */
void message_text(int n, char *text, int size);               /* how a CW message begins, "" = empty */
