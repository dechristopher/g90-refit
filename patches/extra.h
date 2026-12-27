#pragma once
/* Byte 0x37 of the frame that the head sends: ours. Stock's main unit never reads it, and its head never sets it, so it is 0 from an older
 * head. keyer-head puts it into the copy that is sent, in every frame, also while a CW message plays.
 *
 *   bits 0-1  the peak filter: 0 = off, else its width in peak_hz[] + 1
 *   bit 2     the head asks where the CW station is (station.h)
 *   bit 3     when switching off, send "dit dit" (power-main)
 *   bits 4-5  noise reduction: 0 = off, else how much, 1 to 3 (noise-main)
 *   bit 6     auto notch (noise-main)
 *   bit 7     only when switching off: answer at the moment when the supply is cut, and as soon as the sound is over (power-main) */
#define EXTRA_BYTE 0x37
#define PEAK_BITS 3
#define ASK 4
#define DIT_DIT 8
#define REDUCE_AT 4
#define AUTO_NOTCH 0x40
#define TOGETHER 0x80
