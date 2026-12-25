#pragma once
/* Voice messages, shared by both units. The main unit records, keeps and sends them. The head only says what to do, in part VOICE_PART of a
 * message (keyer.h), with a new play number for every command, so that lost frames do no harm:
 *
 *   bits 6-7    which message, 0 to 3
 *   bits 8-10   what to do
 *   bits 11-16  when sending: the pause before it repeats, in half seconds; 0 = send it once. When recording: 1 = with the microphone's key,
 *               so somebody is about to speak
 *
 * The main unit answers in the third word of its frame: play number and RUNNING, as for CW messages, and above them the state, how long it
 * is or how far it has got, in tenths of a second, and how loud the microphone is, in steps of 3 dB. An older main unit never sets
 * VOICE_ANSWER, so the head can tell. */
#define VOICE_PART 29
#define VOICE_MESSAGE 6
#define VOICE_ACTION 8
#define VOICE_PAUSE 11
#define BY_PTT 8                                              /* RECORD | BY_PTT: just above the action is the lowest bit of the pause */
enum { LOOK, SEND, RECORD, STOP, HEAR, SAVE, DELETE };
enum { NOTHING, SAVED, UNSAVED, RECORDS, PLAYS, WRITES, FAILED, STRANGE };    /* STRANGE: that part of the flash holds something else */
#define VOICE_STATE 4
#define VOICE_TENTHS 7
#define VOICE_LEVEL 15
#define VOICE_ANSWER (1u << 27)
#define VOICE_SECONDS 15
#define VOICE_MODE(mode) ((mode) == 0 || (mode) == 2 || (mode) > 5)           /* LSB, USB, AM and FM; not the data modes */
