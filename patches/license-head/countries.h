/* Who may transmit where, up to 30 MHz: for each country its licenses, their bands, and what is sent in which part of a band.
 *
 * Only two things are in here. "bands" is the law: the bands that a license may use at all. "plan" says from where to where data, SSB, AM and FM
 * are sent. In the USA and in Japan that is law as well, elsewhere it is the band plan of the IARU, which is a recommendation. CW may be sent
 * everywhere in a band. The power is not in here.
 *
 * A new country: add its tables and one entry in countries[], at the end, because radios save the number. The source belongs beside it, and it has
 * to be the authority's own text. tests/license/chart_test.go has every table a second time, written as the source has it. A signal has to fit into one
 * segment as a whole, so two that touch each other have to be one. */

enum { DATA = 1, SSB = 2, AM = 4, FM = 8, CW = 16, PHONE = SSB | AM | FM };
enum { TECHNICIAN = 1, GENERAL };                             /* the numbers of licenses, from 1 on, that a rule below is about */

struct segment { unsigned short who, from, to; };             /* who: bit 0 = the first license; in a plan: what. from, to: in units of 500 Hz */
#define S(who, from, to) {who, (unsigned short)(2 * (from)), (unsigned short)(2 * (to))}                 /* kHz */

/* ---- USA: 47 CFR 97.301 (b) to (e), 97.305 (c). 60 m is in on_60_m() ---- */

enum { T = 1, G = 2, A = 4, E = 8, HIGHER = G | A | E };
static const struct segment usa[] = {
    S(HIGHER, 1800, 2000),
    S(E, 3500, 4000), S(T | G | A, 3525, 3600), S(A, 3700, 4000), S(G, 3800, 4000),
    S(E, 7000, 7300), S(A, 7025, 7300), S(T | G, 7025, 7125), S(G, 7175, 7300),
    S(HIGHER, 10100, 10150),
    S(E, 14000, 14350), S(G | A, 14025, 14150), S(A, 14175, 14350), S(G, 14225, 14350),
    S(HIGHER, 18068, 18168),
    S(E, 21000, 21450), S(T | G | A, 21025, 21200), S(A, 21225, 21450), S(G, 21275, 21450),
    S(HIGHER, 24890, 24990),
    S(HIGHER, 28000, 29700), S(T, 28000, 28500)};
static const struct segment usa_plan[] = {
    S(DATA | PHONE, 1800, 2000), S(DATA, 3500, 3600), S(PHONE, 3600, 4000), S(DATA, 7000, 7125), S(PHONE, 7125, 7300), S(DATA, 10100, 10150),
    S(DATA, 14000, 14150), S(PHONE, 14150, 14350), S(DATA, 18068, 18110), S(PHONE, 18110, 18168), S(DATA, 21000, 21200), S(PHONE, 21200, 21450),
    S(DATA, 24890, 24930), S(PHONE, 24930, 24990), S(DATA, 28000, 28300), S(PHONE, 28300, 29700)};

/* ---- Canada: RBR-4, issue 3 of July 2022, schedule I. Basic alone begins above 30 MHz; Honours is 80 % and more, or Morse ---- */

static const struct segment canada[] = {
    S(6, 1800, 2000), S(6, 3500, 4000), S(6, 7000, 7300), S(6, 10100, 10150), S(6, 14000, 14350), S(6, 18068, 18168), S(6, 21000, 21450),
    S(6, 24890, 24990), S(6, 28000, 29700)};

/* ---- United Kingdom: Ofcom, license conditions OfW 611 of 21 February 2024, schedule 1. All of 5 MHz is for Full ---- */

static const struct segment uk[] = {
    S(7, 1810, 2000), S(7, 3500, 3800), S(7, 7000, 7200), S(7, 10100, 10150), S(7, 14000, 14350), S(7, 18068, 18168), S(7, 21000, 21450),
    S(7, 24890, 24990), S(7, 28000, 29700),
    S(4, 5258.5, 5264), S(4, 5276, 5284), S(4, 5288.5, 5292), S(4, 5298, 5307), S(4, 5313, 5323), S(4, 5333, 5338), S(4, 5354, 5358),
    S(4, 5362, 5374.5), S(4, 5378, 5382), S(4, 5395, 5401.5), S(4, 5403.5, 5406.5)};

/* ---- Germany: AFuV, Anlage 1, as of 24 June 2024. The classes from N up ---- */

static const struct segment germany[] = {
    S(6, 1810, 2000), S(6, 3500, 3800), S(4, 5351.5, 5366.5), S(4, 7000, 7200), S(4, 10100, 10150), S(4, 14000, 14350), S(4, 18068, 18168),
    S(6, 21000, 21450), S(4, 24890, 24990), S(7, 28000, 29700)};

/* ---- Australia: Radiocommunications (Amateur Stations) Class Licence 2023, schedule 2, tables A to C ---- */

static const struct segment australia[] = {
    S(4, 1800, 1875), S(7, 3500, 3700), S(4, 3776, 3800), S(7, 7000, 7300), S(4, 10100, 10150), S(6, 14000, 14350), S(4, 18068, 18168),
    S(7, 21000, 21450), S(4, 24890, 24990), S(7, 28000, 29700)};

/* ---- New Zealand: general user radio licence for amateur radio operators, notice of 2025. The first three months and 50 contacts: nothing
 * between 5 and 25 MHz ---- */

static const struct segment new_zealand[] = {
    S(3, 1800, 1950), S(3, 3500, 3900), S(2, 5351.5, 5366.5), S(2, 7000, 7300), S(2, 10100, 10150), S(2, 14000, 14350), S(2, 18068, 18168),
    S(2, 21000, 21450), S(2, 24890, 24990), S(3, 28000, 29700)};

/* ---- Japan: ministry notice 80 of 2023, changed by 259 of 2025. The classes: order for the enforcement of the Radio Act, article 3. The
 * fourth has 21 to 30 MHz and up to 8 MHz, and no Morse code; the third 18 MHz and more, and up to 8 MHz ---- */

enum { FOURTH = 1 };
static const struct segment japan[] = {
    S(7, 1800, 1875), S(7, 1907.5, 1912.5), S(7, 3500, 3580), S(7, 3599, 3612), S(7, 3662, 3687), S(7, 3702, 3716), S(7, 3745, 3770),
    S(7, 3791, 3805), S(7, 7000, 7200), S(4, 10100, 10150), S(4, 14000, 14350), S(6, 18068, 18168), S(7, 21000, 21450), S(7, 24890, 24990),
    S(7, 28000, 29700)};
static const struct segment japan_plan[] = {
    S(DATA, 1830, 1912.5), S(SSB | AM, 1845, 1875), S(DATA | SSB | AM, 3530, 3805), S(DATA | SSB | AM, 7030, 7200), S(DATA, 10120, 10150),
    S(DATA, 14070, 14350), S(SSB | AM, 14100, 14350), S(DATA, 18080, 18168), S(SSB | AM, 18110, 18168), S(DATA, 21070, 21450),
    S(SSB | AM, 21150, 21450), S(DATA, 24900, 24990), S(SSB | AM, 24930, 24990), S(DATA, 28070, 29700), S(SSB | AM, 28200, 29700),
    S(FM, 29000, 29300), S(FM, 29510, 29700)};

/* ---- everywhere else: the three regions of the ITU, with the bands that most countries there have. The plans of the IARU: region 1 of 16 October
 * 2020, region 2 of September 2020, region 3 of 3 September 2019 ---- */

static const struct segment region_1[] = {
    S(1, 1810, 2000), S(1, 3500, 3800), S(1, 5351.5, 5366.5), S(1, 7000, 7200), S(1, 10100, 10150), S(1, 14000, 14350), S(1, 18068, 18168),
    S(1, 21000, 21450), S(1, 24890, 24990), S(1, 28000, 29700)};
static const struct segment plan_1[] = {
    S(DATA, 1838, 2000), S(SSB | AM, 1840, 2000), S(DATA, 3570, 3800), S(SSB | AM, 3600, 3800), S(DATA, 7040, 7200), S(SSB | AM, 7050, 7200),
    S(DATA, 10130, 10150), S(DATA, 14070, 14350), S(SSB | AM, 14101, 14350), S(DATA, 18095, 18168), S(SSB | AM, 18111, 18168),
    S(DATA, 21070, 21450), S(SSB | AM, 21151, 21450), S(DATA, 24915, 24990), S(SSB | AM, 24931, 24990), S(DATA, 28070, 29700),
    S(SSB | AM, 28225, 29700), S(FM, 29000, 29700)};

static const struct segment region_2[] = {
    S(1, 1800, 2000), S(1, 3500, 4000), S(1, 5351.5, 5366.5), S(1, 7000, 7300), S(1, 10100, 10150), S(1, 14000, 14350), S(1, 18068, 18168),
    S(1, 21000, 21450), S(1, 24890, 24990), S(1, 28000, 29700)};
static const struct segment plan_2[] = {                      /* AM has its own places */
    S(DATA, 1800, 1810), S(DATA, 1839, 2000), S(SSB, 1840, 2000), S(AM, 1850, 2000), S(DATA, 3570, 4000), S(SSB, 3600, 4000), S(AM, 3600, 3625),
    S(AM, 3875, 3900), S(DATA, 7040, 7300), S(SSB, 7050, 7300), S(AM, 7100, 7300), S(DATA, 10130, 10150), S(DATA, 14070, 14350),
    S(SSB, 14101, 14350), S(AM, 14285, 14300), S(DATA, 18095, 18168), S(SSB, 18111, 18168), S(DATA, 21070, 21450), S(SSB, 21151, 21450),
    S(AM, 21380, 21450), S(DATA, 24915, 24990), S(SSB, 24931, 24990), S(DATA, 28070, 29700), S(SSB, 28225, 29700), S(AM | FM, 29000, 29300),
    S(FM, 29510, 29700)};                                     /* from 29520, but that is the middle of the first channel */

static const struct segment region_3[] = {
    S(1, 1800, 2000), S(1, 3500, 3900), S(1, 5351.5, 5366.5), S(1, 7000, 7200), S(1, 10100, 10150), S(1, 14000, 14350), S(1, 18068, 18168),
    S(1, 21000, 21450), S(1, 24890, 24990), S(1, 28000, 29700)};
static const struct segment plan_3[] = {                      /* to 7300, as Australia and New Zealand have it */
    S(DATA, 1830, 2000), S(SSB | AM, 1840, 2000), S(DATA | SSB | AM, 3535, 3900), S(DATA | SSB | AM, 7030, 7300), S(DATA, 10130, 10150),
    S(DATA, 14070, 14350), S(SSB | AM, 14100, 14350), S(DATA, 18095, 18168), S(SSB | AM, 18110, 18168), S(DATA, 21070, 21450),
    S(SSB | AM, 21150, 21450), S(DATA, 24915, 24990), S(SSB | AM, 24930, 24990), S(DATA, 28070, 29700), S(SSB | AM, 28225, 29700),
    S(FM, 29100, 29300), S(FM, 29510, 29700)};

/* ---- all of them ---- */

enum { USA, CANADA, UK, GERMANY, AUSTRALIA, NEW_ZEALAND, JAPAN, REGION_1, REGION_2, REGION_3, COUNTRIES };
static const struct country {
    const char *name, *licenses;                              /* 11 letters at most, or the menu has no room; a 0 behind each license, 7 at most */
    const struct segment *bands, *plan;
    unsigned char bands_count, plan_count;
    unsigned char on_channels;                                /* the first license that may use the channels on 60 m, 0 = none. See on_60_m() */
} countries[COUNTRIES] = {
#define TABLES(bands, plan) bands, plan, sizeof bands / sizeof *bands, sizeof plan / sizeof *plan
    [USA] = {"USA", "Technician\0General\0Advanced\0Extra\0", TABLES(usa, usa_plan), GENERAL},
    [CANADA] = {"Canada", "Basic\0Honours\0Advanced\0", TABLES(canada, plan_2), 2},
    [UK] = {"UK", "Foundation\0Intermed.\0Full\0", TABLES(uk, plan_1), 0},
    [GERMANY] = {"Germany", "Class N\0Class E\0Class A\0", TABLES(germany, plan_1), 0},
    [AUSTRALIA] = {"Australia", "Foundation\0Standard\0Advanced\0", TABLES(australia, plan_3), 0},
    [NEW_ZEALAND] = {"New Zealand", "New\0General\0", TABLES(new_zealand, plan_3), 0},
    [JAPAN] = {"Japan", "4th class\0003rd class\0001st or 2nd\0", TABLES(japan, japan_plan), 0},
    [REGION_1] = {"IARU Reg. 1", "Full\0", TABLES(region_1, plan_1), 0},
    [REGION_2] = {"IARU Reg. 2", "Full\0", TABLES(region_2, plan_2), 0},
    [REGION_3] = {"IARU Reg. 3", "Full\0", TABLES(region_3, plan_3), 0},
};
