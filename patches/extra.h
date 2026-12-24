#pragma once
/* Byte 0x37 of the frame that the head sends: ours. Stock's main unit never reads it, and its head never sets it, so it is 0 from an older
 * head. keyer-head puts it into the copy that is sent, in every frame, also while a CW message plays.
 *
 *   bits 0-1  the peak filter: 0 = off, else its width in peak_hz[] + 1
 *   bit 2     the head asks where the CW station is (station.h)
 *   bit 3     when switching off, send "dit dit" (power-main) */
#define EXTRA_BYTE 0x37
#define PEAK_BITS 3
#define ASK 4
#define DIT_DIT 8
