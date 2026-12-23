/* Colours of the scope, chosen in the system menu; colour-head has the tables. In byte 3 of CHOICES (define.h): the palette in bits 0 to
 * 3, the colour of the decoder's text in bits 4 to 7. 0 is stock's, and so is anything there is none for: 255 on a radio that never
 * saved it. Colours are 0xBBGGRR, as the graphics library has them. */
unsigned waterfall_colour(int tenths);                        /* of a level; the scope has 36 */
unsigned trace_colour(void);                                  /* also of the level in dBm, and the RIT and XIT label */
unsigned decoder_colour(void);

static inline unsigned short lcd_colour(unsigned c)           /* for the screen itself */
{
    return (unsigned short)((c >> 8 & 0xf800) | (c >> 5 & 0x7e0) | (c >> 3 & 0x1f));
}
