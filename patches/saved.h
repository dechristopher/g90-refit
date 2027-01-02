/* Settings of ours that did not fit into the few bytes that stock has left in its own (menu.h). saved-head saves and loads them together with
 * stock's, and in a log of its own. All bits are 1 in what has never been saved. */
#pragma once
struct saved {
    unsigned short notch[4];                                  /* notch-head */
    unsigned char favorites[76];                              /* menu-head: numbers of settings, in the order in which they were pinned */
    unsigned short fm;                                        /* fm-head: FM_BYTE in fm.h. Up to V2.1 these were two more favorites */
    unsigned char country, licensed_in;                       /* license-head: 0x80 + its number; and the one that the license is for */
    struct other {                                            /* vfo-head: what the VFO has that is not in use */
        signed char edge[5][4];                               /* of the filters in units of 50 Hz */
        short offset[2];                                      /* RIT and XIT, as in stock's word */
        unsigned short notch[4];
        unsigned char blanking;                               /* level and width of the noise blanker */
        unsigned char zoom : 4, last_zoom : 4;                /* in span_hz[] */
        unsigned char average : 4, blanker : 1, reduce : 1, amount : 2;
        unsigned char second : 5, auto_notch : 1, peak : 2;
        unsigned char step : 3, listens : 1, sends : 1, returns : 3;          /* the VFO that the settings in use belong to; sends: XIT. returns:
                                                               * dial-head, not the VFO's: 1 to 3, else it is stock's */
        unsigned char chosen : 2, separate : 2, scroll : 3, : 1;              /* in the menu, and what is done; 1 + enum scroll, else not known */
        unsigned char side_jack, hand;                        /* jack-head: what it is for; the last Key Type that was a paddle. Not the VFO's */
    } other;
};
#define SAVED ((volatile struct saved *)0x20008880)           /* keyer-head makes room here, 0x80 bytes, and notch-head's follows */

/* There is no more room there, so what came later is somewhere else in memory. In the flash it follows. */
struct newer {
    unsigned char daylight;                                   /* daylight-head: 1 = on */
    unsigned char dim_after;                                  /* dim-head: in times[] */
    unsigned char low_power;                                  /* voltage-head: watts, 0 = no limit */
    unsigned char cw_view;                                    /* cwview-head: 1 = on; and 2 = the text is large */
    unsigned char stuck_key : 4;                              /* stuck-head: 1 + the choice, 0 = the usual one */
    unsigned char contrast : 2, contrast_by_day : 2;          /* colour-head: steps up from Stock; steps down from High. 3 = never saved */
    unsigned char time_limit : 4, recenter : 4;               /* the same; scroll-head: 1 to 3, else it is off */
    unsigned char volume;                                     /* vfo-head: 1 + the step of the VFO that is not in use; else it is not known */
    unsigned char less_power;                                 /* milliwatt-head: which one below 1 W, 0 = none (milliwatt.h) */
};
#define NEWER ((volatile struct newer *)0x20008948)           /* keyer-head makes room here; dim-head's and cwview-head's follow */

/* And once more somewhere else. All 1 = never saved. 1 bit is left. */
struct latest {
    unsigned func_off : 3;                                    /* dial-head: in func_s[] */
    unsigned near_buttons : 5, near_knobs : 2;                /* define.h: 0 = what the button or the knob does is one of the later functions */
    unsigned after_pre : 5, after_vm : 5;                     /* button-head: FUNC, then PRE or VM. 0 = not set, too */
    unsigned low_power : 5, usual_power : 5;                  /* milliwatt-head: what "Low Power" goes to, and back to */
    unsigned func_wink : 1;                                   /* dial-head */
    unsigned : 1;
};
#define LATEST ((volatile struct latest *)0x200097fc)         /* unused, after cwview-head's. Not cleared at start-up, saved-head does that */

/* saved-head: how they get into the flash. What changes one outside of the menu needs none of these, as the main loop looks at all of them. */
void keep_ours(void);                                         /* now, if anything is new */
void keep_in_time(void);                                      /* with every pass of the main loop: what has not changed for a while */
