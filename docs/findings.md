# G90 V1.81 findings

What is known about the official V1.81 images, and what our patches do to them. How the patches came about is in the git history.

Evidence labels: **radio** = seen working on the owner's radio; **emulated** = the real routine was run in a Cortex-M4 emulator;
**static** = read from disassembly; **reported** = someone else's claim.

## Status on 2027-01-01

**radio** with only the date 2026-12-31: that is when the owner said of everything here that had only been emulated until then that it works on the radio, without going through it one by one. Where a row also says **emulated**, that is where its numbers and its cases come from.

| Feature | Evidence | Build |
|---|---|---|
| Zoom ("FFT Span"), Simple filter | **radio**: "work great and are reliable" | `on-radio-2026-12-21` |
| RIT moves the passband, transmitted carrier on the dial, amber line, CW messages and editor | **radio** | `on-radio-2026-12-21-keyer` |
| Filter that no longer sticks, texts keyed into the editor, CW tone down to 300 Hz | **radio**: "works like a charm" | `on-radio-2026-12-22` |
| Dead zone one pitch from the dial filled | **radio**: gone | `on-radio-2026-12-22-xit` |
| XIT, sent keying in the decoder, filter centre stops at the edge | **radio** | `on-radio-2026-12-22-xit` |
| No false carrier after transmitting, RIT and XIT label, decoder ticker | **radio**: "working great" | `on-radio-2026-12-22-decoder` |
| 39 volume steps, solid bar, user define 2, "Hz" in the popup, messages survive a head flash | **radio** | `on-radio-2026-12-22-volume` |
| Quick paddle presses, colour of the supply voltage | Presses: **radio**, the owner is glad of them and suspects the key itself for what is left. Colours: **radio** (2026-12-31) | `on-radio-2026-12-22-paddle` |
| Debounce of a straight key | **radio**: "works great", the bug is much smoother and without artifacts | `on-radio-2026-12-22-debounce` |
| New CW decoder, battery type in the system menu | **radio** (2026-12-31) | `on-radio-2026-12-22-debounce` |
| Prosigns in the decoder, golden name at power-on, version number, eight more functions for "User define", spectrum smaller while the decoder is on, two functions for held buttons, line in the middle of the passband (V1.86) | **radio**: "works great in all aspects" | `on-radio-2026-12-22-v1.86` |
| Receiver settles at once after transmitting, sound fades in at power-on (V1.87) | **radio**: the owner has ticked both off | `on-radio-2026-12-22-v1.87` |
| Knobs with a worn contact step the right way (V1.88) | **radio** (2026-12-31). The owner takes the knob itself for the cause | `G90_DispUnit_v1.88.xgf` |
| Test tone at the CW tone, for a new CW volume (V1.89) and a new CW tone (V1.90); volume knob in the menu of User define 2, system menu opens where it was left, SAVE there keeps User define 2 to 4 (V1.89) | **radio**: "works great" | `on-radio-2026-12-23-v1.90` |
| Palettes for the scope and the waterfall, colour of the decoder's text (V1.91) | **radio** (2026-12-31) | `G90_DispUnit_v1.91.xgf` |
| Notch filter; PRE, CMP and NB do something when held (V1.92) | **radio**: "looks nice and works well" | `on-radio-2026-12-23-v1.92`, both units needed for the notch |
| System menu with pages, lists of all choices for User define (V1.93) | **radio**: "looks very very nice" | `G90_DispUnit_v1.93.xgf` |
| No line on the scope when the tuner goes in or out (V1.94) | **radio**: "works great" | `on-radio-2026-12-23-v1.94`, with the head's V1.93 |
| Filter mode "Edges", Filter Low and High for the knobs, softer CW edges (V1.95) | **radio**: "feels and sounds good" | `on-radio-2026-12-23-v1.95` |
| Softer sidetone, with a choice of its sound in the system menu (V1.96) | **radio** (2026-12-31) | `G90_{Main,Disp}Unit_v1.96.xgf` |
| Clean TX: limiter and steady power control for SSB, On or Off in the system menu (V1.97) | **radio**: the owner has tried it (reported on 2026-12-31). **emulated**: the numbers for how much it does | `G90_{Main,Disp}Unit_v1.97.xgf` |
| Peak filter and CW Auto Tune for the held buttons (V1.98) | **radio** (2026-12-31) | `G90_{Main,Disp}Unit_v1.98.xgf`, both units needed |
| Moving pictures at power-on and power-off, "dit dit" when switching off (V1.99) | pictures **radio**: "look great"; the dits **radio** (2026-12-31) | `on-radio-2026-12-24-v1.99`, the main unit only for the dits |
| A fourth picture at power-on, "Noise" (V1.100) | **radio** (2026-12-31) | `G90_DispUnit_v1.100.xgf`, the head only |
| Fast Dial, and the frequency in amber outside the segments of a US license (V1.101) | **radio** (2026-12-31) | `G90_DispUnit_v1.101.xgf`, the head only |
| Digital NR and Auto Notch, on the Audio page and for the held buttons (V1.102) | **radio** (2026-12-31) | `G90_{Main,Disp}Unit_v1.102.xgf`, both units needed |
| Four voice messages (V1.103) | **radio**: recording and PLAY work, but PLAY was "quite loud". Sending one failed up to V2.0, see V2.1 | `G90_{Main,Disp}Unit_v1.103.xgf`, both units needed |
| PLAY as loud as a station, and quieter if the recording is (V1.104) | **radio** (2026-12-31) | `G90_MainUnit_v1.104.xgf`, only the main unit after V1.103 |
| Voice messages recorded by holding the microphone's key (V1.105) | **radio** (2026-12-31) | `G90_{Main,Disp}Unit_v1.105.xgf`, both units needed |
| Dashed lines where the segments of the license end; the light blue line at the receive frequency instead of the middle of the passband (V1.106) | **radio** (2026-12-31) | `G90_DispUnit_v1.106.xgf`, the head only after V1.105 |
| 16 spans, each with a grid in round numbers and the dial on its middle line (V1.107) | **radio** (2026-12-31) | `G90_{Main,Disp}Unit_v1.107.xgf`, both units needed |
| VFO Scroll: how the scope and the waterfall go along with the dial (V1.108) | **radio**: "the new modes look good" | `G90_{Main,Disp}Unit_v1.108.xgf`, both units needed |
| Notch up to 1500 Hz wide, and one for each kind of mode (V1.109) | **radio** (2026-12-31) | `G90_{Main,Disp}Unit_v1.109.xgf`, both units needed |
| System menu with ten topics, an explanation for every setting, favorites, and no SAVE (V1.110) | **radio** (2026-12-31) | `G90_DispUnit_v1.110.xgf`, the head only after V1.109 |
| Everything that was only on buttons is in the menu as well, with the button in its help; AM and FM are no longer mixed up (V1.111) | **radio** (2026-12-31) | `G90_DispUnit_v1.111.xgf`, the head only after V1.109 or V1.110 |
| In the menu the dial goes from setting to setting, VOL and the filter knob change the marked one, and BACK is called EXIT (V1.112) | **radio**: "It looks good on radio" | `on-radio-2026-12-26-v1.112`, the head only after V1.109 to V1.111 |
| VFO A/B: RIT, XIT, span, averaging and filters can be separate for the two VFOs, and noise settings and tuning step as well (V1.113) | **radio** (2026-12-31) | `G90_DispUnit_v1.113.xgf`, the head only after V1.109 to V1.112 |
| The CW decoder no longer hears our own sidetone, so with Break-In off the last letter is not shown twice; nothing between our own words (V1.114) | **radio**: each letter once | `on-radio-2026-12-26-v1.114`, the main unit only after V1.109 to V1.113 |
| CW Volume in percent of loudness, 50 % is stock's default, down to 15 dB below stock's quietest (V1.115) | **radio**: 5 % is "plenty quiet and is audible in a quiet space" | `on-radio-2026-12-26-v1.117`, both units needed |
| The CRT picture collapses at the moment when the supply is cut; "Fade in" at power-on (V1.116) | **radio**: "everything aligns properly and it feels great" | `on-radio-2026-12-26-v1.117`, both units needed |
| Start-up screen with G90 Refit and the version, and a fade from there to the main screen (V1.117) | **radio**: "ample time to read" it, and "the fade feels right" | `on-radio-2026-12-26-v1.117`; the main unit only has the new number |
| Daylight: dark on a light screen. Dim After: the light goes down when nothing is touched. Low Batt Power: the most that is sent from a low battery (V1.122) | **radio**: "all look great" | `on-radio-2026-12-27-v1.122`; the main unit only has the new number |
| Releases as a patch for Xiegu's files, and a web page that flashes them (`web/`, in preparation for V2.0) | **radio**: the owner has flashed both units with the page all through the development, and from 2.0 to stock 1.81 and back, where the main unit's transfer stood still once at 54 % (reported on 2026-12-31). **emulated**: errors on the line | no new firmware |
| The page flashes the head unit of older radios, whose serial number does not start with V, see "Older radios" | **reported** (2027-01-01): on a radio with X the page flashed the main unit and did not get into the head's bootloader. **emulated**: the cause, and that the page gets in now. Nobody has tried it on a radio yet, and how Refit runs there is **not known** | no new firmware |
| The red light and the red TX only come when the radio transmits (V2.0) | **radio**: gone (2026-12-31). Before this they sometimes stayed on after the head was flashed, with no power going out, until the owner had really sent something. **emulated**: the cause | `G90_MainUnit_v2.0.xgf` |
| FM repeaters on 10 m: CTCSS tones, -100 kHz, more deviation, a filter against the repeater's own tone, and the same FM volume with every filter width (V2.2), see "FM for repeaters". The owner's choice from a list of what people miss | The tone, the shift and the voice work on the owner's radio (2027-01-01, heard on harmonics). No repeater has been opened yet, and the receiving side is only **emulated** | `G90_MainUnit_v2.2.xgf` and `G90_DispUnit_v2.2.xgf` |
| The page of the flasher can save the voice messages before the main unit is flashed, and restore them after it (V2.2), see "The COMM jack". The owner's wish, after an update had erased one. In the first try it did both without being asked, and the owner found that confusing. Now each is a click | **radio** (2027-01-01): "works well". In the first try the messages only came back after another restart, because the page did not wait. **emulated**: why, and that it waits now; the page's own code with the real firmware, and every byte the same | `G90_MainUnit_v2.2.xgf` |
| SAVE of a voice message cannot lock the radio any more, and POWER works on that page and in the CW editor (V2.2), see "The radio that stood still at ONE MOMENT" | **radio** (2027-01-01): the fault, once in many, and that the fix is "working well" so far. **emulated**: that the head gets out of it. Why the main unit fell silent is **not known** | `G90_MainUnit_v2.2.xgf` and `G90_DispUnit_v2.2.xgf` |
| No short line beside the dial when the relay clicks back to receive (V2.2), see "The line that was still there" | **radio** (2027-01-01): the line, on the G90's own scope with the local build `8eb7b1`, and that it is gone with `6d88c9`, with a CW tone of 500 and of 800 Hz: "nothing in sight". **emulated**: a jolt that fades slowly makes the same line | `G90_MainUnit_v2.2.xgf` |
| The transmitter is off before the radio is tuned back to receive (V2.2), see "The order of switching back". Stock does it the other way round | **emulated**: the order and the times, with the relay's 5 ms from its data sheet. **radio** (2027-01-01): "everything seems fine" with 2.2. Found while looking for the line above, which has another cause | `G90_MainUnit_v2.2.xgf` |
| A voice message goes out at the first press, and the transmitter goes off after it (V2.1). Up to V2.0 the radio took its own PTT in the accessory socket for somebody's, see "Voice messages" | **radio**: the fault, in V2.0 (2026-12-31), and that the fixes are "working well" (2027-01-01). **emulated**: the cause | `G90_MainUnit_v2.1.xgf` |
| PTT and VOX, or PTT and the paddle, at the same moment do not keep the transmitter on (V2.0). Stock's firmware does that | **radio** (2026-12-31). **emulated**: what stock does, with both units | `G90_MainUnit_v2.0.xgf` |
| A USB cable in the side jack does not key the transmitter while Side Jack is set to Paddle or Straight (V2.0) | **radio** (2026-12-31) | `G90_DispUnit_v2.0.xgf` |
| The Version page says when the radio was flashed (V1.161, the day as it is now in V1.162). The page of the flasher and `g90fw apply` put the day into the file. The owner's wish | **radio**: the owner has seen the day on the page | `G90_DispUnit_v1.162.xgf` and `G90_MainUnit_v1.162.xgf`; with only the head it shows the head's day |
| The help of the menu has one job for each color and no sentence that goes from one into the next, what is off is gray, the VFO that is not in use is gray, RIT and XIT are on the scope in words, nothing of the SWR tiles stays on the usual screen, the setting FUNC Wink, and three more details (V1.160). The owner chose them from pictures | **radio**: "looks good" | `G90_DispUnit_v1.160.xgf`; the main unit only has the new number |
| The light of FUNC winks while FUNC waits for a key, and is steady while something is open that it has opened (V1.159). The owner's idea | **radio**: it winks, and the owner wanted the dark half as long. With 50 ms (V1.160) it "looks good". The rhythm of V2.0, twice a second with 30 ms of dark, is the owner's wish too and **emulated** so far | `G90_DispUnit_v1.159.xgf`; the main unit only has the new number |
| A last pass over all screens: the menu's names in the small windows, warnings in amber and red, the scale that does not count is dimmed, one editor for the messages and the callsign, and nine more details (V1.158). The owner chose all 13 from pictures | **radio**: "tested and looks good" | `G90_DispUnit_v1.158.xgf`; the main unit only has the new number |
| With Notch Pitch on a knob, holding that knob turns the notch off (V1.157). The owner found that it could only be turned on there | **radio**: "is good" | `G90_DispUnit_v1.157.xgf`; the main unit only has the new number |
| CW Focus, Split, Daylight, Low Power and Favorites for the buttons, Notch Pitch and Mic Gain for the knobs, and FUNC with PRE or VM as two more buttons. The hints know whether the filter knob is on its function (V1.156). The owner's wishes | **radio**: the hints are right, POW agrees with the small window, Low Power "persisted after shutdown", CW Focus and Daylight leave the screen complete, and the notch is "definitely" quicker to set with a knob. The rest **radio** (2026-12-31) | `G90_DispUnit_v1.156.xgf`; the main unit only has the new number |
| The volume knob moves the cursor in the CW editor, which adds no space where a word is mended. De-FUNC. Settings in a new order, and hints that name the knob (V1.155). The owner's wishes | **radio** (2026-12-31) | `G90_DispUnit_v1.155.xgf`; the main unit only has the new number |
| Every setting is saved within a second or so, stock's too, and the emergency save does not erase anything any more. Notch and Peak Filter stay on after power-off (V1.154). The owner lost Key Type and Iambic Mode | **radio**: "is working nicely". **emulated**: the loss in V1.153, and the power gone after every number of words in V1.154 | `G90_DispUnit_v1.154.xgf`; the main unit only has the new number |
| Country and License: ten countries and regions instead of the USA alone, and the radio asks once at the first start (V1.153) | **radio**: "looks good". **emulated**: every edge of every license and mode, against tables written out a second time | `G90_DispUnit_v1.153.xgf`; the main unit only has the new number |
| Every setting survives when the DC cable is pulled (V1.152). Recenter did not, on the owner's radio | **radio** (2026-12-31). **emulated**: each line of the menu, with any length of the emergency save, or none | `G90_DispUnit_v1.152.xgf`; the main unit only has the new number |
| The callsign is kept in a safer place (V1.151). With V1.150 it was gone again after flashing, on the owner's radio | **radio** (2026-12-31). **emulated**: also if the power fails at any word of the emergency save | `G90_DispUnit_v1.151.xgf`; the main unit only has the new number |
| Faster and smaller, and nothing looks or sounds different (V1.150). The owner asked for it: the scope is painted in a third of the time, the audio interrupt has more to spare, and the head has 25 KB free instead of 15 | **radio** (2026-12-31). **emulated**: the same pixels and the same audio as V1.149, compared one by one | `G90_{Main,Disp}Unit_v1.150.xgf`; either one works with the other of V1.149 |
| The callsign is still there after flashing (V1.149). The owner noticed that it was gone each time, and the CW messages were not | **radio**: it was not. See "The callsign" below | `G90_DispUnit_v1.149.xgf`; the main unit only has the new number |
| The logo of G90 Refit at power-on, and a choice of how CW Focus shows decoded text: Thin or Big (V1.148). The owner's wishes | **radio** (2026-12-31) | `G90_DispUnit_v1.148.xgf`; the main unit only has the new number |
| With the screen off, holding POWER switches the radio off without a picture; Version page with larger numbers and whose firmware it is; burnt orange instead of dark amber in Daylight (V1.147). The owner's wishes | **radio** (2026-12-31) | `G90_DispUnit_v1.147.xgf`; the main unit only has the new number |
| A new Version page: head unit and main unit, each with its version and commit in the amber of the start-up screen, and there at once (V1.146). The owner's wishes | **radio** (2026-12-31). **emulated**: both units | `G90_DispUnit_v1.146.xgf`; the main unit only has the new number |
| Holding POWER switches the radio off, also with the screen off (V1.145). The owner noticed that it did nothing | **radio** (2026-12-31). **emulated**: stock does nothing, ours switches off | `G90_DispUnit_v1.145.xgf`; the main unit only has the new number |
| The head compiled for size: 14.6 KB smaller, and it does the same (V1.144) | **radio** (2026-12-31) | `G90_DispUnit_v1.144.xgf`; the main unit only has the new number |
| Contrast for the waterfall, on the dark screen and in Daylight; Daylight has its own colours for Classic, the trace and the grid (V1.143). The owner asked for it | **radio** (2026-12-31) | `G90_DispUnit_v1.143.xgf`; the main unit only has the new number |
| New pages for the SWR sweep: a filled curve with a cursor, and all bands as tiles, with few words (V1.142). The owner found the old ones "very text-heavy" | **radio** (2026-12-31). **emulated**: both units | `G90_DispUnit_v1.142.xgf`; the main unit only has the new number |
| Recenter: with Push and Page the scope glides back when the dial has rested, so that the passband is in the middle again (V1.141). The owner's idea | **radio** (2026-12-31). **emulated**: both units | `G90_DispUnit_v1.141.xgf`; the main unit only has the new number |
| In CW Focus the name of a setting goes together with its value; nothing of the SWR page is left on the usual screen (V1.140). The owner saw both | **radio** (2026-12-31). **emulated**: the page stayed there, and does not any more | `G90_DispUnit_v1.140.xgf`; the main unit only has the new number |
| Usual screen: TX in red while it transmits, large values with a bar in the small windows, tidy numbers on the scope, light blue for what the filter knob changes, a grey zero before 7.030. Dial Returns: how soon the dial tunes again (V1.139) | **radio** (2026-12-31) | `G90_DispUnit_v1.139.xgf`; the main unit only has the new number |
| The filter knob is for the filter until it is held, whatever else is done meanwhile; in CW Focus the filter stays in the corner while it is edited, and its width at the top blinks (V1.138) | **radio** (2026-12-31) | `G90_DispUnit_v1.138.xgf`; the main unit only has the new number |
| CW Focus shows what has just been changed in the corner for 0.75 s, and nothing covers the waterfall any more; the antenna tuner says whether it has matched, and the SWR (V1.137) | **radio** (2026-12-31) | `G90_MainUnit_v1.137.xgf` and `G90_DispUnit_v1.137.xgf`, both units needed for the SWR |
| In CW Focus every card goes away 1.5 s after the last change, and the corner says what the dial or the volume knob is for as long as it is not for its own; the volume knob is for the volume again after that time (V1.136) | **radio** (2026-12-31) | `G90_DispUnit_v1.136.xgf`; the main unit only has the new number |
| With "VFO A/B Split" on Full each VFO has its own VFO Scroll; that setting was "VFO A/B" with "Shared", and is "VFO A/B Split" with "Off" now (V1.135) | **radio** (2026-12-31) | `G90_DispUnit_v1.135.xgf`; the main unit only has the new number |
| 0.5, 0.2 and 0.1 W, and a real 1 W (V1.134) | **radio**: "working nicely" (reported on 2026-12-31) | `G90_MainUnit_v1.134.xgf` and `G90_DispUnit_v1.134.xgf`, both units needed |
| SWR sweep: hold POW, and the SWR of the antenna is drawn over a whole band, or as a table of all bands (V1.133) | **radio** (2026-12-31) | `G90_MainUnit_v1.133.xgf` and `G90_DispUnit_v1.133.xgf`, both units needed |
| The ends of the license segments stand still in CW Focus; the SWR as a number; the Version page says which commit a release is from (V1.132) | **radio** (2026-12-31) | `G90_DispUnit_v1.132.xgf`; the main unit only has the new number |
| The test pages, the tuner's log and the tool for it are gone, and with them 8.5 KB in the main unit and 3.4 KB in the head (V1.131) | **radio** (2026-12-31) | `G90_MainUnit_v1.131.xgf` and `G90_DispUnit_v1.131.xgf` |
| SWR meter that knows the sensors; Key Debounce for paddles, too, and rebounds are no new press; own volume for each VFO; Push shows nothing that the receiver does not hear (V1.130) | **radio** (2026-12-31) | `G90_MainUnit_v1.130.xgf` and `G90_DispUnit_v1.130.xgf`, both units needed for the scope and the VFOs |
| The tuner knows the sensors at low frequencies and the largest coil better, stops when nothing can match, and the page shows the antenna itself (V1.129) | **radio**: 0.15 to 0.22 s on nine bands, 1.02 to 1.24 by calculation from 40 to 10 m and about 1.5 on 80 m, as good as these parts can do. On 160 m it says that there is no match, and stock's search does not find one either | `G90_MainUnit_v1.129.xgf` and `G90_DispUnit_v1.129.xgf` |
| The tuner calculates with the real parts and sensors, from the log of a radio, and aims at the middle of what the sensors cannot see (V1.128) | **radio**: 0.17 to 0.20 s on seven bands, on five of them clearly better than stock's search. It failed on 80 m, where only stock's found a match | `G90_MainUnit_v1.128.xgf` and `G90_DispUnit_v1.128.xgf`. The search is in the main unit |
| The tuner has a search of its own, with stock's as a net under it, a page Tuner Test, and a log on the COMM jack (V1.127) | **radio**: seven tunes in 0.12 to 0.57 s, all to where the sensors see nothing any more. The log gave the values for V1.128 | `G90_MainUnit_v1.127.xgf` and `G90_DispUnit_v1.127.xgf`. The search is in the main unit |
| CW with PTT held is sent again, as on stock (broken in V1.119 to V1.125), and stock's QSK and QSK Time are called Break-In and BK Delay (V1.126) | **radio** (2026-12-31) | `G90_MainUnit_v1.126.xgf` and `G90_DispUnit_v1.126.xgf` |
| Stuck Key and TX Limit: a key or a PTT that stays down does not keep the transmitter on (V1.125) | **radio**: the owner has tried both (reported on 2026-12-31) | `G90_MainUnit_v1.125.xgf` and `G90_DispUnit_v1.125.xgf`, both units needed |
| With Straight, Push and Page the scope also fills with what the dial reaches after zooming out (V1.124). The owner saw the waterfall stay empty with Push | **radio** (2026-12-31). **emulated**: both units, before and after | `G90_MainUnit_v1.124.xgf`; the head only has the new number |
| CW Focus: a screen of its own for CW, with a tall waterfall, two lines of large text, icons for what is on, and small windows and the filter as cards over the waterfall (V1.123) | **radio** (2026-12-31) | `G90_MainUnit_v1.123.xgf` and `G90_DispUnit_v1.123.xgf` |
| Side Jack: a second key in the head's CAT jack, a paddle or a straight key, next to the one on the back; the test page counts presses and bounces (V1.121) | **radio**: "works perfectly" | `on-radio-2026-12-27-v1.121`, both units needed |
| A page that shows what a key in the head's CAT jack does, as a test for a second key jack (V1.120) | **radio**: both contacts are detected | `G90_DispUnit_v1.120.xgf`; the main unit only has the new number |
| BK Delay (stock: QSK Time) has a real 0 ms, RX Delay shortens the mute after CW, and the first element waits for the antenna relay (V1.119) | **radio**: "working nicely" (reported on 2026-12-31) | `G90_MainUnit_v1.119.xgf` and `G90_DispUnit_v1.119.xgf` |
| CW has full power from the first dit on (V1.118) | **radio**: "working nicely" (reported on 2026-12-31) | `G90_MainUnit_v1.118.xgf`; the head only has the new number |

The folders are in `build/`, which is not in git. Building the matching commits again gives identical files.

Four builds had faults that only the radio showed:

- `volume-stuck-2026-12-22`: the volume never changed. `volume-main` read it from the calibration table, `0x2000d754`, instead of the
  settings, `0x2000d968`. The tests had made the same mistake, because they set the main loop's registers by hand. They now start
  the main unit's own loop. A hook and its test must not share an assumed address.
- The first Simple filter got stuck after the CW tone was lowered; see below.
- V1.103 to V2.0 could not send a voice message: the radio read its own PTT in the accessory socket. In the emulator the two pins had nothing to do with each other, so
  all tests passed. Now its contacts have that wire, and 16 tests fail with the old code. Only `stuck-main` reads that pin, too, to see
  that a PTT which was cut off has been let go. While CW is on the air it hears of that a little later, and that does no harm.
- V1.103 to the first V2.2 could stand still for good after SAVE for a voice message. In the tests the head got a fresh frame every 40 ms, whatever happened, and the flash was never busy.

## What we believed at first

| Our first notes said | What we found |
|---|---|
| Recover the AES key with an SWD RAM dump | Not needed. The key is published in the source of `sstjohn/x6100-rxhold`. It decrypts every official image we have, and V1.81 re-encrypts byte for byte. |
| FFT Scale was a span/zoom control that got disabled | It was only ever a vertical "spectrum reference level". The V1.78 manual fixes the span at 48 kHz. V1.79b02 pinned the scale to AUTO. |
| Re-enable it by un-gating the menu | The head gate is 3 bytes, but the V1.81 body computes the value and never uses it (**emulated**: scale 1, 2, 5 and 10 give identical output). |
| Independent filter edges were disabled | V1.79b02 replaced them with two adjustable band-pass filters (BPF1/BPF2). |
| Use `SydneyOwl/g90toolkit` | The repository now returns 404. |
| Nobody has built open G90 firmware | `He-no3opbc9l/g90-open` ships experimental open-firmware binaries for both units; no source yet. |

## Images

- `.xgf` = AES-256-ECB over the raw application image, loaded at `0x08004000`. Same key for both units. No header.
- There is no signature and no version in the file. The bootloader takes any image with the right key: ours differ from stock and run
  (**radio**), and so do others' (`DE8MSH/Xiegu_G90_Hacks`, **reported**). The key is what makes a file valid, so it must not change.
- The version is only in the code that shows it, once in the head and twice in the main unit, and nothing compares it (**static**).
- Head: ends `0x08024630`; stock saves its settings in the pages `0x0803d800`, `0x0803e000`, `0x0803e800` and `0x0803f800`. The messages
  were first kept in `0x0803c800`, outside that area. Flashing the head erased them there (**radio**, 2026-12-22), although the image
  ends far below it. `keyer-head` now uses `0x0803f000`, which no stock version we have refers to, and which saving and a factory
  reset leave alone (**emulated**). The settings do survive a head flash (**radio**, 2026-12-22), and
  so did a message (**radio**, later that day).
- What flashing the head erases (**radio**): `0x0803c800` is gone, where the messages were first, and `0x0803d800`, where stock has the callsign. `0x0803e000` with the settings and all behind it stays. So the bootloader seems
  to erase everything below `0x0803e000`, 232 KB, also in stock: Xiegu put the callsign into the last page of that. Its counter says the same: "Erasing" goes from 0 to 100 % in 116 steps, and 116 pages of 2 KB are 232 KB (**radio**, 2027-01-01).
- What flashing the main unit erases (**radio**, 2027-01-01): all of the 1 MB but the bootloader. "Erasing" goes up in 11 equal steps, 9, 18, 27 to 100 %, and behind the bootloader's sector the chip has 11 more, 1 to 11. Sectors 8 to 11 have the
  voice messages, and one that was saved before was gone. So nothing in this chip's flash outlasts an update, and the page has to take the messages out first, see "The COMM jack". After the last block it says "Complete!Reboot in... 5" and starts by itself, where the head says "Execute user code...".
- **The callsign** is 7 words at `0x2000587c`: `0xaa`, its length, up to 19 letters. Its editor reads the page `0x0803d800` (`0x0800ff0c`) and writes it (`0x0800fed4`). Deleted is 0, and a factory reset leaves all bits 1, like
  an erased page. V1.149 and V1.150 had a copy at `0x0803e488`, the last words of the settings, and on the **radio** it was gone after the flash from one to the other. Likely, but not proven: the DC cable was pulled while the
  head was running (next point). Then the end of the settings is missing, and stock's part before it is whole, so nothing shows it until the next flash (**emulated**). Since V1.151 the copy is at `0x0803f7e0`, at the end of
  the page with the CW messages, which survives flashing (**radio**). That page is only written when a message or the callsign is edited. If there is neither a callsign nor a deleted one in stock's page at power-on,
  whatever else is there, the copy goes back. What was deleted or reset is not in the copy either. The first flash of a firmware with this still loses it, because there is no copy yet.
- **When the supply fails** (**static**). The head watches its 3.3 V from the end of the start-up screen on (PVD, 2.9 V, interrupt 1 at `0x08009054`). Stock then turns the lights off, erases the page of the settings, writes all 227
  words again, and resets. That takes 50 ms or more, and the power does not last so long. Up to V1.151 ours were the last of these words, and Recenter, the last but one, was not saved (**radio**). In V1.149 the callsign came behind
  them. Up to V1.153 Key Type and Iambic Mode could be lost, which are stock's own (**radio**). There are two ways to that, and both give what the owner has seen (**emulated**): the page is erased and nothing gets written, then the
  radio starts with stock's defaults, Straight, A and 14.270 MHz; or the interrupt does not come at all, and then what the KEY button has changed since the last POWER was never written. Since V1.154 nothing is erased there: see
  "Where the settings are saved". How long the power lasts is still not known. Holding POWER is safe: it switches this off, saves, and only then
  asks the main unit to cut the supply. If the main unit does not answer within 3 s, the head resets when POWER is let go, and the radio is on again. That is when the DC cable has to be pulled: after a transfer
  that stopped, or when the units do not hear each other. For flashing it is not needed otherwise (**radio**), so the main unit's processor has no power either while the radio is off.
- Main: ends `0x0802f2e0` of 1 MB. Earlier official main images were larger than our patched one, up to 289,488 bytes (V1.04).
- Room in the head (V1.144). Our patches for it had grown to 95.6 KB, and 3 KB of flash were left. Compiled with `-Oz` instead of `-O2` they need 81 KB. Painting a picture takes as long as before: 43.4 instead of
  43.5 ms on the usual screen, 15.8 instead of 15.6 ms in CW Focus, at most 0.6 ms more with Daylight, and the timer interrupt is two instructions shorter (**emulated**). Most of that time is
  stock's graphics library and the pixels on their way. The main unit has room, and its audio interrupt has no time to spare, so that stays `-O2`.
- Room in the head (V1.150): 10.6 KB less, by the build tool and the sources, not by another setting of the compiler. The help of the menu is packed (letters that often stand side by side are one byte) and its
  tables have one text for each line instead of up to 20 pointers: 7.6 KB. What two patches have in common, or stock has already, is only there once: 1.6 KB, and more since the drawing helpers are in one file,
  `patches/draw.h`. Stock's functions are called directly instead of through a pointer: 1.6 KB. How all of this works is in `internal/firmware`, in `linker.go` and `texts.go`. Not used: 1.6 KB of stock's code that are never
  reached any more (the SWR scanner and a part of the menu).
- **Time for the picture** (V1.150). A new one comes every 85 ms. With noise at level 8 of 36, where the main unit puts it, painting it took 82 ms, so the head had hardly any time left for knobs and keys. (The 43 ms above
  were for an almost empty scope.) More than half of that went into the see-through area under the curve: some 6000 pixels, and for each one the graphics library locks the picture, works out the address, unlocks it, mixes the
  colours, and does the first half again to write it, 800 clock cycles. `blend-head` replaces the function for one column (`0x0801588c`) and does the same arithmetic with a pointer: 45 cycles. A picture takes 30 ms now, and
  every pixel is the same. In CW Focus it is 16.5 instead of 19.7 ms, and two thirds of that are pixels on their way to the screen (all **emulated**: instructions and pixels, without waiting for the flash).
- How large ours are, version by version, and what is left: `docs/sizes.md`. The build tool refuses an image that would reach `0x0803c800` in the head, where flashing
  has erased but the settings come soon after, or `0x08080000` in the main unit, where the voice messages are. Whether the main unit's bootloader takes an image of
  more than 289,488 bytes is not known.

## Releases and the web flasher

- ECB encrypts every 16 bytes on their own, so a block that we leave alone is the same in Xiegu's file and in ours. A release is therefore a list of the blocks that are different, and can be put together with the stock file
  without the key: in V1.147 69 of the main unit's 11,054 blocks and 119 of the head's 8,291, and what we add behind them. Inside those blocks 636 bytes of stock's are another, 247 in the main unit and 389 in the head.
- `web/` is a page without a build step or libraries. `js/bootloader.js` is the only part that talks to the radio, over Web Serial at 115200 baud, 8N1. A stock file or a release only goes to the radio if its SHA-256 is right, and the page knows the units apart by the
  first 16 bytes of the file, which no program before looked at.
- The dialog of the bootloader, from g90updatefw, xg-flasher and our own logs: the main unit counts down ("Hit a key to abort booting", other builds say "abort bootting.."), and any key opens the menu. The head opens it
  only if VOL is held at power-on, and says "Normal boot" else. That is for serial numbers with V; for others see "Older radios". While the head is flashed, its power light is red and the amber one above the arrow blinks three times a second (**radio**). The page shows the same, and twice a second while the head erases. `1` chooses "Update FW", it counts "Erasing", says "Wait FW file", and sends `C` until XMODEM-1K with CRC begins. "Complete!" comes after the end.
- g90updatefw does not throw away late answers before it sends a block again, so one glitch can use up all ten tries (**radio**: once in four transfers). The page empties the line first.
- `web/tests` has a bootloader in virtual time that loses, repeats and garbles bytes, and `tests/page` flashes both units in a real browser through it and compares every byte (**emulated**). What the real bootloader does with a
  block that it gets twice is taken from the XMODEM rules.
- On 2026-12-31 a transfer with the page stood still at 54 % for the first time, on the way from stock 1.81 to 2.0. Trying again did not find the radio until the page was loaded again (**radio**). The page had no limit for how long the
  cable may take for a block, looked at Stop only between two blocks, and used the same connection again. A cable that takes half a block and no more gives all of this (**emulated**); whether that was it is not known. Now no step
  waits for good: after 3 s the page opens the cable again and sends the block once more, and the whole unit if the radio has started again in the meantime. After a failure it listens at once, so nobody has to click before the radio is on.
- How long the bootloader waits for the rest of a block is not known either. It sends a `C` every second, so it has a clock. The page pauses, sends the block again twice, and only then fills up what the radio may have of it: a bootloader with a
  clock could count that as errors.

### Older radios

The first report from a radio whose serial number starts with X, with the white DC socket (2027-01-01): the page flashed its main unit, but the head "wont enter boot mode". Xiegu's firmware went back in with Tera Term, so the bootloader was the way back, as always.

- The head has the other make of the bootloader, the one that the main unit has, too. It says "Hit a key to abort bootting.. 5" and counts down, and any key opens the menu. Nothing says that the knob does anything there. Sources: Xiegu's
  [upgrade tutorial](https://media.cdn.ishopastro.com/683272690938793/media/pdf/0aa34793718688102073029.pdf) of 2022 (the space bar for X04, the knob for V7), a dealer's
  [instructions](https://www.dl7ust.de/download/Xiegu_G90_FW_Update_Instruction.pdf) (the knob only if the number starts with V), and the screenshots in there and in
  [these](https://files.k9wkd.net/manuals/Portable/Xiegu%20G90/G90_FW_Update_Instructions2020.pdf), which show the countdown while the file for the head is sent.
- The page heard the countdown and did nothing, because it only pressed a key for the main unit. Then it took the text for that of a running firmware and said that the radio was already on (**emulated**). Now it presses the key wherever
  it is asked for one. So "Hold the VOL knob in and press POWER" is right for every radio, and the page does not need to know which one it is. To a head that says nothing it still sends nothing: a running one takes what comes there for CAT.
- Xiegu's [first instructions](https://xiegu.s3.amazonaws.com/G90%20FW%20Update%20Instructions_20200313.pdf) (March 2020) have other words, "Hit a key to entering bootloader.. 10". The page knows them, too. g90updatefw waits for "Hit a key to abort".
- After an update the main unit says "Please reboot your rig." and stays there, where the newer one restarts. The page tells this from the text, and asks for the DC cable before it restores voice messages.
- The main unit's counter shows 21 % and 26 % on the way, and the newer one goes in steps of 9 %, one for each of 11 sectors. 23 steps give both numbers, and an STM32F429 with 2 MB has 24 sectors. So it is likely, but **not proven**, that
  the older radio has the larger chip. Its first 1 MB is divided in the same way, so the voice messages would have their place there.
- Does Refit run there? **Not known.** Xiegu has one firmware for all radios, and nothing in ours asks for more (**static**): the head's code is for a Cortex-M3 without a floating-point unit and stays within 48 KB of RAM, and the main unit's
  stays below `0x20030000`, the end of the 192 KB of an STM32F429, where stock has its stack. What another chip's flash does to our times is not known either.

### The COMM jack

It is USART1 of the main unit (PA9, PA10), 115200 baud, 8N1. The bootloader takes new firmware here. Stock's own program sets up both directions, but only ever sends: once a second a page that begins with "G90 V1.81 Running", with the time since
it was turned on, "This is not CI-V port", the I/Q offsets and the ALC (`0x080144cc`, **static**; the text is also in our logs).

- Since V2.2 `comm-main` listens as well. DMA puts all that comes into a ring of 4096 bytes, and the main loop looks for requests in there. The form of a request and of its answer is in `patches/comm-main/hook.c`: look, get, put, keep, and boot.
  Each has a checksum and a place, so the page can ask twice, and neither noise nor a terminal does anything.
- Stock's page is silent for 3 s after a request and then comes back. So a program that only reads notices nothing.
- The page hears from stock's text that the firmware runs. Only then does it send a request, because in the bootloader any byte opens the menu. Without an answer the firmware is older, or stock.
- After a transfer the bootloader says "Complete!Reboot in... 5", restarts, and counts down for 5 s more, so the firmware runs after some 12 s. In the first try (**radio**, 2027-01-01) the page took that countdown for the text of an
  old firmware and gave up after 3.4 s (**emulated**, with a bootloader that writes the line again every second, as the real one does with "Hit a key"). Now all words of the bootloader are known to it, and it waits for as long as it takes.
  If the firmware runs and does not answer, it asks for off and on, and keeps waiting.
- A message of 15 s is 60 KB, and takes 6 s at this speed. The page checks the sum that the radio keeps for each message. It keeps them in the browser until they are back in a
  radio, and only fills places that are empty: what is there is newer. The messages do not leave the computer.
- "Boot" is the processor's own reset (`SYSRESETREQ`). Stock has nothing like it. Before it, `comm-main` turns the amplifier off, and `fault-main` clears our RAM, or what is left in there could look like a message on its way. Whether the supply stays on while PB8 is
  open for a moment is **not known**: the bootloader restarts the same way after an update, which speaks for it. If the radio goes off, the page notices and asks for POWER.
- The owner has saved and restored messages this way (**radio**, 2027-01-01). The rest is **emulated**: `tests/transmitter/comm_test.go` has the protocol with errors on the line, `tests/page/comm_test.go` lets the page's own code talk to the firmware, and `web/tests/messages.test.mjs` has radios that fail half-way.

Which part of the memory is whose: [memory.md](memory.md), with maps. How the patches work together: [architecture.md](architecture.md).

## Main unit V1.81

| Address | What |
|---|---|
| `0x0800b444` | main loop; the last good head frame (24 words) is at `0x2000d968`. Tunes to the dial -/+ CW pitch + RIT to receive, but to exactly the dial to transmit, with the carrier at 0 (**emulated**) |
| `0x0800880c` | receive interrupt, one 32-sample I/Q block at 48 kHz every 667 us; finished block at `0x200058fc`. While transmitting the block is at `0x200056f8` |
| `0x08008034` | spectrum: window, 1024-point complex FFT, averaging, 160 pixels out at `0x20005b0c`. S-meter and squelch use the same FFT |
| `0x080082a4` | pixel loop: `bin = ceilf(6.4 * pixel)`, then sums 6 bins (46.9 Hz each) |
| `0x2000014c` | I/Q correction, in the receive interrupt before everything else: Q += I * `+0x24`, then I *= `+0x28`. Stock works both out after every block from the mean levels of the raw samples, DC included, over about 220 ms |
| `0x0800a05e` | AGC, on blocks of 32 samples at 48 kHz: a delay of 10 ms, a peak detector and a gain in dB (`0x20002f64`: peak, gain, attack, decay, target -20 dB; `+0x18` hang left, `+0x1c` hang time in samples). It gets louder with a time constant of 10 ms (fast, and auto in CW), 50 ms (auto in SSB) or 0.5 s (slow, after 0.4 s of hang), quieter always with 0.35 ms (**emulated**; up to V1.100 these notes had all times four times too long). FM does without it. So nothing gets past it, however strong. Gain stops at -10 dB, where it also starts |
| `0x20003028` | blocks until received audio is let through: 80 after every change between receive and transmit, 750 when the main loop starts. The volume (`0x20000180`) then rises in 10 blocks |
| `0x2000d751` | 1 when a frame from the head has come in. Start-up waits up to 1.2 s for the first one, then goes on without |
| `0x200003c0` | display reference: smoothed mean of the 160 pixels, used by nothing else |
| `0x08007618`, `0x080076b8` | load the high-edge and low-edge audio filter from tables: 256 steps of 50 Hz each. `0x0800cff0` does the same for the I/Q low-pass |
| `0x08007ad8` | FM modulator, called at `0x0800a5f0`: samples from the microphone, I and Q out, how many. Times 10, at most 0.16, through a filter with 38 dB up to 3 kHz (`0x20000054`), then the carrier is turned by 0.0119 of a turn for a 1. So it is phase modulation |
| `0x0800793c` | FM demodulator with its squelch, called at `0x0800a056`: pointers to I and Q, audio out, how many, the level of the squelch. A low-pass at 390 Hz for the de-emphasis, a soft high-pass at 305 Hz. The result does not go through the AGC |
| `0x080078bc` | applies the audio filter, once, after demodulation. All the edge-driven filters are receive-only (**static**) |
| `0x0800add8` | 1 ms timer (TIM2): takes frames, then runs the CW keyer `0x0800e024`. Its registers give 1071 Hz, not 1000, so stock times, the keyer's speed among them, run about 7 % fast (**static**). It has the lowest interrupt priority, below the audio |
| `0x0800be9e` | main loop: sees that the keyer wants to transmit, and switches. So a long pass of the main loop delays the start of a transmission, but not the keying itself |
| `0x2000bcf8` | keyer: `+0` key output, `+4` paddle reader (bits 0 and 1), `+0xc` mode (0 straight key, 1 normal, 2 swapped), `+0x10` MODE-B, `+0x14` and `+0x18` what is left of the element and its gap, `+0x20` break-in, `+0x30` hang ms (0 counts as 50), `+0x38` dit ms, `+0x3c` dah ratio, `+0x40` last element, `+0x44` the other paddle was closed |
| `0x0800ad1c` | paddle reader: two pins, once a tick, no debounce. Reads "open" outside the bands and after 0.6 s without a frame from the head |
| `0x0800e31c` | supply voltage and power from the converter; `0x0800e65c` puts them into the frame to the head |
| `0x2000d7f0` | frame to the head. Of its third word stock uses bits 30 (transmitting, and not because of the microphone's key; since V2.0 `voice-main` sees to it in every pass, see "Stuck key") and 31; the messages use bits 0 to 26, and an answer to a head that asks for the station bits 4 to 27 (`patches/station.h`). Bits 28 and 29 say whether a key is stuck or the time is up (`patches/stuck.h`). Its fifth word is unused by both stock units: `zoom-main` says there where on the band a picture is |
| `0x0800e808` | the last step of a picture: copies 160 levels to the frame for the head. The five places that tune the radio, all with the same call through `0x2000bc68`, are `0x0800ba5e`, `0x0800bfb8`, `0x0800c14c`, `0x0800c2f0` and `0x0800c76a` |
| `0x2000db30` up | heap start; about 130 KB of SRAM above it is free. `meter-main` uses 16 bytes at `0x2000eff0`, `tuner-main` `0x2000f000` to `0x2000fd40` and, for the SWR sweep, `0x20010000` to `0x20011000` (the highest that stock's heap was seen to get is `0x2000e7b4`, while it prints), `noise-main` `0x20014800` to `0x20018000`, the zoom patch `0x20018000` to `0x20021000`, `decoder-main` from there to `0x2002c500`, `tone-main`, `power-main` and `notch-main` up to `0x2002c700`, `clean-main` up to `0x2002cc10`, `peak-main` and `decoder-main`'s station finder up to `0x2002d6c0`, the first dits of `clean-main` `0x2002dc80` to `0x2002dd20` and its power below 1 W `0x2002dd80` to `0x2002ddf0`, `voice-main` `0x2002e000` to `0x2002e400`; `keyer-main` moves the heap up by 288 bytes, to `0x2000dc50`: the last 32 are for `stuck-main`, before them come 24 for `sidetone-main` and 12 for `qsk.h`. The stack, from `0x20030000` down, needs under 2 KB (**emulated**) |
| `0x2000bca4` | who wants to transmit: bit 1 the microphone's key (bit 7 of settings word `0x24`, it is on the head), 2 PTT in the accessory socket (PC13, low), 4 the keyer, 5 VOX (`0x20002f88`; its level is `0x20002f94`, what is left of its delay `0x20002f8c`). The main loop looks at `0x0800be9e`, and clears it all when bit 17 of word `0x24` (inside a band) is not set. Bit 6 is never set by stock, but counts as well; `voice-main` uses it. PTT in the socket is one wire for both ways: when stock begins to transmit without bit 2, it pulls that wire down itself (PC14, high), for an amplifier. So it only looks at PC13 when none of the bits 1 and 3 to 6 has been set for nine passes of the main loop, and bit 2 stays as it was until then. At `0x0800bf28` all of them are known and nothing has been done yet: `stuck-main` takes some away there |
| `0x20001eac` | points to the block of samples from the microphone: 32 times left and right, halves swapped. Left is the microphone. The converter samples it all the time, also while receiving, for VOX. Its gain is set in the converter (`0x080056ec`) |
| `0x08008d6e` | transmitting: turns that block into floats at `0x200057f8`. All that follows works on them: filter, compressor, power control |
| `0x20003028` | blocks until the sound is let through after switching over, 80 at first |
| `0x10000000` | 64 KB of RAM that only the processor can reach. Stock does not use them; `voice-main` records there |
| `0x08080000` to `0x080fffff` | the upper half of the flash, sectors 8 to 11 of 128 KB each. No stock code refers to it (**static**); `voice-main` keeps a message in each. Erasing one stops this unit for 1 to 2 s, and stock has no watchdog that would mind. The link starts itself again (`0x0800709c`) |
| `0x08008d8c` | takes DC out of the samples for the spectrum, y = x - x' + 0.995 y', and with it 38 Hz to either side. The audio does not pass through it |
| `0x08008a38`, `0x08008cea` | the two loops in the audio interrupt that make the sidetone, for receiving and for transmitting: a sine (`0x08010ee0`, step `0x20003020`, phase `0x20003024`) while `0x2000301c` is set, times a level (`0x20000178`) that goes up and down in a straight line of 5 ms. 32 samples to `0x20002f9c`. Every tune and beep is made by them, too. The converter gets them at 0.005 of full scale (**emulated**) |
| `0x2000017c` | factor for the sidetone, 0.005, for receiving and transmitting. Stock sets it once, at power-on (`0x0800f038`) |
| `0x0800561c` | sets the audio chip's line amplifiers, -6 to 29 dB or off: right = speaker and phones (volume, table `0x08017ce4`), left = sidetone (CW volume). `0x08005684` does the same for AUX OUT, which is on in the data modes only and is fed by the same converter channel as the speaker (**static**) |
| `0x2000d754` | calibration, read from the EEPROM at start-up; *not* the settings, which are at `0x2000d968` (`r8` in the main loop) |
| `0x200001cc` | factor for the received audio, always 1 in stock (**emulated**: it scales the right channel only) |
| `0x080098e6` | receive interrupt: the audio at 12 kHz, in every mode, before AGC, volume and audio filter. The stock CW decoder starts here |
| `0x2000bd48` | stock CW decoder. Its text goes into a ring of 128 at `+0x1740`; next to read `+0x17c5`, next to write `+0x17c6` |
| `0x20005ae8` | 1 while transmitting. It decides which half of the receive interrupt runs. Bit 30 in the frame to the head follows up to 0.1 s later |
| `0x0800b87e` | start of every pass of the main loop |
| `0x0800c294` to `0x0800c3e4` | back to receiving: PTT of the amplifier off (PC14), the receive frequency as a double (`0x0800c2e6`), tunes the synthesizer (`0x0800c2f2`, 10 bytes over I2C at 100 kHz, about 1 ms), amplifier off (PC1 high), antenna relay off (PD0 low), 9 ms, the front end of the receiver on (PC2, PC15), `0x20005ae8` = 0. After a tune-up the same from `0x0800c142` on |
| `0x08012538(port, pins)`, `0x08012556` | set pins, clear pins |
| `0x0800e214` | antenna tuner, once for every frame from the head: bit 5 of settings word `0x24` puts it in or out. For each 100 kHz there is a tuning in the EEPROM |
| `0x080073d4` | sends the word at `0x20001ed0` to the relays: bits 0 to 7 and 8 to 15 the tuner's two banks, 16 to 21 the band filter, 22 tuner in, 23 its side |
| `0x0800c05a` | tune-up (TUNE held): transmits at 5 W while `0x0800deb0` tries the relays. Its result goes to the head in the two lowest bits of the frame's second word: 1 done, 2 it tunes, 3 failed. Only 1 is saved, by `0x0800de98` |
| `0x080144cc` | where all that stock prints goes to the COMM jack (USART1, 115200 baud, 8N1): a page with its state, once a second. It waits for each byte. DMA2 stream 7 could do that, and stock does not use it: V1.127 to V1.130 sent a log that way |
| `0x080084f0` | loads a band-pass chosen by the CW tone. Only the transmit code uses it: on receive the audio is flat over the whole width that is set, also with a tone of 300 Hz (**emulated**) |

## Head unit V1.81

| Address | What |
|---|---|
| `0x20005678` | the frame from the main unit, one every 85 ms: 372 bytes at 115200 baud take 32 ms, then there is a pause of 50 (**static**; up to V1.115 this said 43 ms, which is how often a new spectrum is ready). Byte 3 is the supply voltage in tenths, a single sample; bit 30 of the third word = transmitting, and not because of the microphone's key. While it is set, stock's head neither reports that key nor its release |
| `0x0800c228` | prints the voltage, white, once for each frame |
| `0x200057ec` | settings, saved to flash at `0x0803e000` and sent to the main unit as a 96-byte frame. Stock does not use words `0x58` and `0x5c`; `0x5c` holds the CRC in the sent copy (`0x20007604`). We keep the zoom in `0x58`, and in `0x5c` a byte each for the filter mode (with the peak filter's width and the pictures for power-on and off), the battery (with the sidetone, Clean TX and "dit dit"), the debounce time and the last span (`patches/menu.h`). The last two have what V1.108 saved for the notch in their upper bits; now `saved-head` has it, further up in the same page of the flash. The bytes `0x40` to `0x47` and `0x35` look unused, but are not: stock's head keeps something for each band, and the memory channel, there. The main unit never reads `0x35`, so `keyer-head` sends what `fm-head` asks for in it, and says so with a bit of byte `0x03` (`patches/fm.h`). The main unit never looks at byte `0x02`, which is always 0; `keyer-head` sends in it where the scope is |
| `0x200071b0` | what the dial does, 0 = tuning; `0x200071bc` = ms until it tunes again, which a 0 there does at once. 10 = the noise blanker, 14 = our notch |
| `0x0800b73c` | NB button: a press opens the first of three settings, the dial changes it, more presses go on to NB LEVEL and NB WIDTH, and then it closes. So does 15 s without a turn |
| `0x0800d2b8` | main loop. Looks keys up in the table at `0x08020204`: 40 times `{event, argument, handler}`. Bit 30 = held for 1 s, bit 31 = after FUNC. Holding MODE (`0x18`, `0x28`) or BAND (`0x48`, `0x88`) and FUNC with them were all unused, and so was holding MW (`0x44`), A/B (`0x42`), PRE (`0x14`), CMP (`0x12`) or NB (`0x11`); the handlers that stock has for some of them are empty. Every entry that matches is called, until a handler returns something other than 0. The key and the handler of the first entry, PRE, are also in the code itself (`0x0800daf4`). Nothing is looked up while the keys are locked |
| `0x200055d4` | counts the timer's ticks, 2000 a second (72 MHz / 9 / 4001). We took them for ms until V1.120, so what this file says about pictures and fades of the head, and about Fast Dial, is really twice as fast. `0x0800a464(n)` waits for n times 0.89 ms |
| `0x200081f0` | keys that are down; `0x08012ea4(n)` = steps of the volume (0), filter (1) and main (2) knobs |
| `0x08012edc` | reads the three knobs, every half ms from the timer at `0x0800900c`. Knobs at `0x20000368` (main), `0x2000038c` (filter), `0x200003b0` (volume), `0x24` bytes each: pins, steps at `+4`, contact B at `+0x1b`, A at `+0x1c`. The direction is contact B at the moment when A opens. Pins A and B: main PB3 and PB4, filter PC14 and PA1, volume PC15 and PA0 |
| `0x20007fd8` | what the menus save, 39 words, flash `0x0803e800`. Stock never sets word 0, so we keep User define 2 to 7 there, half a byte each (`patches/define.h`), and a byte for the colours. But stock's system menu starts with the line of that number, and clears the word if there is none. `+0x14` is "User define". `0x08010d40` checks them all at start-up, after they are read, and puts back what is out of its range |
| `0x08008b74` | changes the volume, low byte of settings word `0x30`, 0 to 28; `0x0800c33a` draws it. Stock does not use bits 16 to 19 of that word; `volume-head` has our finer steps there |
| `0x0800ad94` | FFT Scale handler; `0x0800b34c` switches between it and AVE |
| `0x0802040c` | functions that can be put on the knob with "User define": `{name, handler, 1}`. The handler gets the number of steps, sets the value and shows it. Stock's menu offers the first six; the rest are for the keys F1 and F2 of the handle |
| `0x0800a494` | start-up: loads the settings, shows the logo, and under it the callsign (`0x20005884`, if `0x2000587c` is `0xaa`) or XIEGU, then waits for a second |
| `0x080093f0` | calls that start-up. Screen, graphics library and the ms timer already run, so the head could draw there. Any key but POWER ends the wait early, and FUNC leads to "Main Reset" |
| `0x0800c02c` | switches off, from the end of the main loop, when POWER (PA2, low) has been down for 0.75 s: saves the settings, draws BYE (`0x08009978`, a picture of 1 bit a pixel at `0x0801f7f8`), waits 0.1 s, sets bit 15 of settings word `0x24`, and waits up to 3 s until bit 2 of the main unit's second word is set. Then the light goes out, and once POWER is let go the head starts anew. The main unit (`0x0800c478`) mutes, plays its tune, waits for 1 s and only then answers (**static**) |
| `0x0800c170` | paints the main screen, with every pass of the main loop (`0x0800d66c`), once when the antenna tuner starts, and in the pages where a memory is chosen: what a bit of `0x200071a4` asks for, and the scope and waterfall if `0x20000334` says that there is a new frame |
| `0x0800bcc0` | draws all of the main screen again, after a menu for example. `0x08009a54` makes the small window (title in `r3`, the value is in `0x20000270` already), `0x08009b30` the filter icon, which also closes that window |
| `0x0800cc98`, `0x0800cef4` | the pages where a memory is chosen, to use it and to save it. They have their own loop and print into the main screen |
| `0x08023788`, `0x08022e34`, `0x080210ac`, `0x080219dc` | fonts of 4 x 6, 6 x 8 and 8 x 14 pixels a character, and the digits of the frequency |
| `0x08009054` | an interrupt that saves the settings and starts the head anew, without BYE; probably for a supply that fails |
| `0x20008968` up | heap start as `keyer-head` sets it, 272 bytes after stock's; nothing seems to use the heap. Below it: 4 bytes of `stuck-head` (`0x20008854`, a gap that stock leaves), the settings that `saved-head` loads (`0x20008880`, 128 bytes), the notch (`0x20008900`), the place where the menu was left (`0x2000891c`), what `vfo-head` keeps until power-off (`0x2000892c`), more settings that `saved-head` loads (`0x20008948`, 8 bytes), `dim-head`'s clock (`0x20008950`, 8 bytes) and `cwview-head`'s tiles and flags (`0x20008958`, 16 bytes). `dial-head` has the last two bytes before `vfo-head`'s (`0x2000892a`), and `saved-head` four more at `0x200097fc`. Nothing is free there now. `0x20008864` is `power-head`'s, `0x20008866` to `0x20008873` `jack-head`'s. `tuner-head` has the byte at `0x200098b4`, `usual-head` the one at `0x200098ba`, `saved-head` three at `0x200098bc` and eight at `0x20009898`. `filter-head` has `0x20009800` to `0x2000981c`, `knob-head` `0x20009820`, `scroll-head` `0x200098a0`, `jack-head` `0x200098ac` (its message, 8 bytes), and `power-head` most of `0x20008968` to `0x2000b6e0` while a picture moves. While the page of the SWR sweep is open, its numbers are at `0x20009900` to `0x20009c00`. The stack, from `0x2000c000` down, then needs less than 1.9 KB of the 2.3 KB above that (**emulated**) |
| `0x0801efa8` | CAT, as Icom's CI-V: the handlers of commands `0x00` to `0x26`, 0 where there is none. There are 21: 00 to 07, 0f, 10, 11, 14 to 16, 19, 1a, 1c, 1d, 21, 25, 26. Not 17, which sends CW text (**static**) |
| `0x0801345c`, `0x080134ac`, `0x080134f8` | all that goes to the screen passes one of these: bytes and commands, one colour so many times, pixels from memory. They wait until it is sent, 1 us a pixel, so a full screen takes 20 ms. Pin PA3 tells data from commands. The screen cannot be read back |
| `0x0800f914` | the link, every half ms: builds and sends the settings, a frame every 28 ms (8.3 ms on the line, then a pause of 40 ticks). It copies a good frame from the main unit to `0x20005678` (signal strength, then the spectrum at `0x200056a8`). `0x200075f4` is its state for receiving: 0 = start, 1 = wait for a frame |
| `0x080106b0` | Version page: its own version, and the main unit's from the high half of the second word of the frame. The text that goes with it is fetched one letter at a time (request `0xb0000000` + position in settings word `0x48`) |
| `0x080110e8` | the SWR scanner that holding POW opens in stock; `menu-head` has its own page instead (`0x0800bf96`). Stock's transmits an AM carrier with 7 W, steps the dial through 150 columns of 1 to 5 kHz, and draws the byte for the SWR. It sets the permission to transmit (bit 17 of settings word `0x24`) itself, so it sends outside the bands, too (**static**) |
| `0x0800aba8` | filter knob handler: moves BPF1 or BPF2 by 50 Hz, width fixed |
| `0x20000014` | pointers to 5 filters (SSB, digital, CW, AM, NFM): `{selected, middle, range, lo1, hi1, lo2, hi2}`; the passband is the overlap |
| `0x0800b614` | CW volume and tone handler, 10 Hz a step, 500 to 1100 Hz in stock |
| `0x08008db0` | power-on check: any window that is not the stock width is put back to stock |
| `0x0800955c` | spectrum painter: grid, passband, trace, text; edges at `x = Hz/300 + 80`, only called from `0x0800c2ee` |
| `0x0800a398` | waterfall: 15 rows of 160 pixels in a ring at `0x20005a5c`, the newest at `0x200001f8`. A level is 0 to 36; ten times that is the place in the table of 384 colours at `0x0801f1d4`. That ring (4,800 bytes) and the scope's levels and peaks from `0x20006dc8` on (640 bytes) are only used while stock's main screen is there, and `0x0800bcc0` clears them first. `cwview-head` has them for itself meanwhile |
| `0x080153e0` | sets the colour to draw with, `0xBBGGRR`; the top byte is transparency. The text and the lines of the scope are all set with it, just before they are drawn |
| `0x20008129` | 1 = the next line that a menu draws clears rows 24 to 95 first. Stock needs it for the Version page |
| `0x08020a68` | system menu: ten 0x34-byte entries, run by `0x080108dc(table, count, first line, region, one line only)`, which keeps the line in `r11` and returns after SAVE or EXIT. Opened from `0x08010f18` (hold FUNC) and `0x08010fb4` ("User define" of the filter knob); `menu-head` replaces both. Name, unit, names, type, address of the value, lowest and highest are in an entry, in this order. Only "LCD BL" does something at once (`0x08013130`, the light) |
| `0x080204cc`, `0x08020490`, `0x08020454` | what Up Down, F1 and F2 of the hand microphone can do: `{name, handler, flag}`, three and twice five of them |
| `0x0800f6d4` | CALL SIGN EDITOR, an existing on-radio text entry screen; the message editor follows its conventions, and is there instead since V1.158 |

## Patches

| Patch | Unit | Effect |
|---|---|---|
| `zoom-main` | main | Second FFT of a decimated copy of the I/Q. 16 spans, 48 kHz to 1.6 kHz, bins down to 5.9 Hz. No change until the head sends a zoom code, except that no jolt shows after transmitting or after the tuner's relays |
| `scroll-head` | head | VFO Scroll: moves the scope, and the waterfall with it |
| `zoom-head` | head | "FFT Scale" becomes "FFT Span"; the grid in round numbers; the passband is drawn to scale; amber line at the transmit frequency, light blue one at the receive frequency |
| `filter-head` | head | Filter modes "Simple", which sets width and center directly, and "Edges", which sets the low and the high end |
| `keyer-main` | main | Plays the CW messages; decodes what is sent; remembers quick presses of the paddle; debounces a straight key; waits with the first element for the antenna relay |
| `keyer-head` | head | Four CW messages: keys, editor and storage. The same editor for the callsign. The debounce time |
| `qsk-head` | head | BK Delay (stock: QSK Time) with a real 0, RX Delay, and the name Break-In for stock's QSK |
| `stuck-head`, `stuck-main` | both | Stuck Key and TX Limit: neither a key nor a PTT that stays down keeps the transmitter on |
| `jack-head` | head | Side Jack: makes the CAT jack an input for a key, and tells the main unit about its contacts |
| `meter-main` | main | The SWR on the screen, with the sensors' diodes taken into account |
| `tuner-main` | main | The tuner's search, and the measuring for the SWR sweep (`patches/sweep.h`) |
| `meter-head` | head | The scales of the meters: the one that does not count now is dimmed. The SWR as a number above its bar, while the radio transmits and for 2 s after that |
| `usual-head` | head | Details of the usual screen: TX, the signs in amber, the small windows, the numbers on the scope, the filter's label |
| `tuner-head` | head | TUNE is over as soon as the main unit has finished, and a window says whether it has matched, and the SWR |
| `tone-head` | head | CW tone from 300 Hz instead of 500 |
| `xit-main` | main | Transmits at the dial frequency plus XIT, and 100 kHz lower for an FM repeater |
| `fm-head`, `fm-main` | both | FM Tone, FM Shift and FM Deviation, for repeaters on 10 m (`patches/fm.h`). The same FM volume with every filter width |
| `xit-head` | head | Sets and shows XIT; checks the band limits with it |
| `decoder-head` | head | CW decoder line as a ticker, with waterfall above it and a slightly lower spectrum |
| `volume-main` | main | Volume down to -29 dB |
| `define-head` | head | Twelve more functions for "User define", on either knob |
| `volume-head` | head | 39 even volume steps, a solid bar, and user define 2 on the volume knob |
| `saved-head` | head | Saves every setting within a second or so, and nothing is erased when the power fails. Room for more settings of ours, and a copy of the callsign for the time after flashing |
| `button-head` | head | User define 3 to 7: hold MW, A/B, PRE, CMP or NB to switch or do something, or for the notch's settings. FUNC, then PRE or VM does the same |
| `notch-main` | main | Notch filter in the audio, ahead of the AGC and the CW decoder |
| `notch-head` | head | Its settings on the dial, for each kind of mode, and its place on the scope |
| `noise-main` | main | Noise reduction, behind the AGC, and an automatic notch for whistles in SSB, ahead of it |
| `noise-head` | head | Switches both, sets how much, and shows a sign for what is at work |
| `voice-main` | main | Records, keeps and sends four voice messages |
| `voice-head` | head | The keys and the page for them |
| `fault-main`, `fault-head` | both | After a fault of the processor the unit starts again. In stock it stands still until there is no DC |
| `comm-main` | main | Listens on the COMM jack, so that the page of the flasher can save the voice messages, put them back, and restart this unit |
| `peak-main` | main | Peak filter at the CW tone, for the ear only: after the CW decoder's tap, ahead of the AGC |
| `peak-head` | head | Switches it, sets its width, and shows it in the filter icon |
| `autotune-head` | head | CW Auto Tune: moves the dial, or RIT, to the station |
| `vfo-head` | head | Separate VFOs: exchanges the settings that each VFO has for itself when the VFO changes |
| `menu-head` | head | The system menu with its topics, texts and favorites (`topics.h`), the lists of choices, and the page of the SWR sweep (`sweep.h`). The settings themselves are described in the patches they belong to (`patches/menu.h`) |
| `colour-head` | head | Palettes and contrast for the scope and the waterfall, what Daylight needs there, colours for the decoder's text |
| `decoder-main` | main | A new CW decoder: follows the frequency, strength and speed of a station. Finds the station for CW Auto Tune |
| `tone-main` | main | A test tone with the pitch of the CW tone, when the CW volume or the CW tone changes |
| `settle-main` | main | The receiver is itself again at once after transmitting, and after CW as early as RX Delay says; the sound fades in at power-on |
| `relay-main` | main | After transmitting, the amplifier and the antenna relay go off before the radio is tuned to receive |
| `clean-main` | main | CW starts and ends each element along a curve instead of a straight line; full power from the first dit; the limiter for SSB; less than 1 W |
| `sidetone-main` | main | The sidetone starts and ends along a curve, can have a warmer sound, and can be quieter than the amplifier makes it |
| `sidetone-head` | head | The choice of it: Soft, Warm or Stock |
| `cwvolume-head` | head | CW Volume in percent, in 27 steps instead of 15 |
| `cwvolume-main` | main | Notices the steps between stock's; `sidetone-main` makes them |
| `voltage-head` | head | The supply voltage turns amber, then red, with limits for the kind of battery |
| `milliwatt-head` | head | 0.5, 0.2 and 0.1 W as settings |
| `boot-head` | head | The logo of G90 Refit instead of Xiegu's at power-on, and the version; a saved callsign stays |
| `power-head` | head | Moving pictures when switching on and off, the choices for them and for "dit dit", and the fade to the main screen |
| `power-main` | main | Sends "dit dit" when switching off, and cuts the supply together with the CRT picture |
| `knob-head` | head | A knob with a worn or dirty contact no longer steps the wrong way |
| `dial-head` | head | Fast Dial: more steps a click when the dial is spun. Dial Returns: how soon it tunes again after POW and the like. De-FUNC: how soon FUNC goes off, and its light, which winks until then |
| `license-head` | head | The frequency turns amber where a license may not transmit. The countries are in `countries.h` |
| `version-main` | main | The main unit's version, in every frame, and the commit that it was built from |

**Zoom.** Clockwise zooms in, about a fifth less with every step. The dial frequency stays in the middle at every span, unless VFO Scroll is Push or Page. One setting
covers all bands and, unless "Separate VFOs" says otherwise, both VFOs, and it survives power-off.

**Grid.** Up to V1.106 there were 40 spans, and as stock has a line every 20 pixels, most lines were an odd number of Hz apart: 937.5 at 7.5 kHz.
Now there are 16 spans, and with each the lines are 1, 2 or 5 times a power of ten apart, and a whole number of pixels.

| Span, kHz | 48 | 40 | 32 | 25 | 20 | 16 | 12.8 | 10 | 8 | 6.4 | 5 | 4 | 3.2 | 2.5 | 2 | 1.6 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| A line every, Hz | 6000 | 5000 | 5000 | 5000 | 2000 | 2000 | 2000 | 1000 | 1000 | 1000 | 500 | 500 | 500 | 500 | 200 | 200 |
| Pixels between lines | 20 | 20 | 25 | 32 | 16 | 20 | 25 | 16 | 20 | 25 | 16 | 20 | 25 | 32 | 16 | 20 |
| Hz a pixel | 300 | 250 | 200 | 156.25 | 125 | 100 | 80 | 62.5 | 50 | 40 | 31.25 | 25 | 20 | 15.625 | 12.5 | 10 |

- The middle line is the dial frequency in every mode, and a station so many lines away is on its line. For that the middle of a pixel, not its left edge, is
  what the pixel stands for. 48 kHz is stock's view as it was: there the dial is 2 pixels beside the line with a CW tone of 700 Hz.
- One function (`column` in `zoom-head`) places the lines for the dial, RIT, XIT, the notch and the ends of the segments. So all of them move in the same steps.
  The passband keeps its shape, equal on both sides, and moves in one piece with the receive line.
- 160 pixels are not enough for all steps to look alike. 100 Hz is a whole number of pixels at 16, 8, 4, 3.2, 2 and 1.6 kHz. At the others a line sometimes goes
  one pixel further than the time before, but it never drifts.
- What is saved is 0 for 48 kHz and 41 to 55 for the others, because 1 to 39 were the old spans. After an update from V1.106 or before the span is 48 kHz once,
  also when "Span Wide" goes back to the last one: then it is 5 kHz.

**VFO Scroll.** In the system menu, topic Display: what the scope and the waterfall do when the dial turns. Kept with the other settings, for each VFO
if "Separate VFOs" is Full.

| Choice | The dial | Older rows of the waterfall |
|---|---|---|
| Center | stays in the middle, stations move. This is stock, and what a radio starts with | stay as they are, so a station leaves a slanted trail |
| Straight | the same | move with the stations, so every trail is upright |
| Push | the scope stands still and the passband moves. 16 pixels from the edge it pushes the scope along | as with Straight, but mostly they need not move |
| Page | like Push, but at the edge the scope jumps, and the passband is in the middle again | the same |

- What has to stay in view with Push and Page: the dial, the passband with RIT, and the transmit frequency with XIT. In split the other VFO's
  frequency may be out of view. After a new band, span or choice the passband starts in the middle.
- If the passband has no room between the margins (128 pixels), Push and Page do as Straight does. That is from 3.2 kHz span down in SSB with 300 to
  3000 Hz, from 12.8 kHz down in AM and from 20 kHz down in FM. So does Page at 48 and 40 kHz: after a jump half the scope would be out of the receiver's reach.
- The scope never shows what the receiver does not hear (V1.130). From 32 kHz on that is sooner than 16 pixels from the edge: the receiver may only be 45 pixels from the middle at 32 kHz, 19 at 40 and 3 at 48,
  so there Push is nearly Straight. Until V1.129 the far side stayed empty instead, 18 of 160 pixels at 32 kHz. The owner saw that.
- The receiver hears 25.2 kHz to either side of where it is tuned. Empty is, after a
  jump, what the receiver has not heard long enough yet: 40 ms at 32 kHz, a quarter of a second at 1.6 kHz. At 4 kHz the filters let through only 400 Hz more than
  the scope shows, so a dial that goes by 4 kHz in a second leaves up to 13 columns empty in front of it, until 0.1 s after it stops.
- Up to V1.123 new space could stay empty for good after zooming out. `zoom-main` notes for every 64 samples in its ring what the filters let through at that time, and starts the
  next note when the count of samples is a multiple of 64. Each block adds 4, 8, 16 or 32 to it, more at a wider span. After zooming out from 4 kHz or less, with a count of 4 or 12 for
  example, steps of 8 never meet a multiple of 64 again. Then no note was ever renewed, and only what had been heard right after the zoom counted. That happened in half of all cases
  to 5, 6.4 and 8 kHz, and in up to 7 of 8 to wider spans, but there one has to turn further to see it. Zooming in never did it, and another zoom could end it. The count now begins
  at 0 with each such change. 270 looks at both units after random changes of span, dial, band and RIT found no other hole (**emulated**).
- **Recenter** (V1.141) in topic Display is for Push and Page: Off (what a radio starts with), 3, 5 or 10 s. When neither the dial nor RIT or XIT has been turned for that long, the scope glides until the
  passband is in the middle again, two columns with every picture and one for the last twelve: 64 columns take about 3 s, and the trails in the waterfall stay upright. It stops at once when something is
  turned or the radio transmits, and then waits again from the beginning. Less than 8 columns are left alone, so that the waterfall does not move after every correction. `scroll-head` has the time and the
  dial's last place in two bytes of `0x200098a0`; the choice is in the upper half of the byte that has TX Limit.
- With two VFOs that scroll in different ways, the other VFO's signals leave the waterfall when it changes, but not where the new one has Center: there they stay and move down, as in stock.
- With Push and Page the grid stands still too, at frequencies in round numbers. The other two keep the dial on its middle line.
- While the radio transmits on a frequency that is on the scope, the carrier is drawn where it belongs, and the scope stays. Otherwise, as in split to somewhere else,
  the scope shows the carrier in the middle for that time, as with Center, and nothing in the waterfall moves.

How it works: the head decides which frequency is in the middle of the scope, and counts it in whole pixels from 0 Hz (`patches/scroll.h`). It sends the main unit how
many pixels that is from the dial. The main unit labels each picture with the place that it was made for, as the dial may have turned meanwhile, and the head moves the picture
by the difference. So all that was ever drawn moves by whole pixels, and a station stays on its column.

The main unit turns every sample by the frequency that the receiver is tuned to, and has them all as if the receiver had never moved. Its ring of 1024
samples, and the average, then survive tuning. A picture made while the dial turns is as sharp as any other. With Center it is smeared over as many pixels as the
dial moved in up to 0.2 s, which is stock's way, and that is unchanged, bit for bit.

- The columns of stations are exact at all 16 spans, in all modes, with RIT, and their levels stay within 1 dB while the dial goes by 60 pixels in 0.7 s.
- A very strong station leaves a short mark at the moment the receiver passes right over it. That comes from stock's filter for DC, and Center has it as well.
- The receive interrupt takes 3,100 instructions more than with Center at the same span, at most 8,600 for the zoom in all. A picture takes as long as before.
- All of this needs both units. With a main unit older than V1.108 only Center shows stations where they are. A new main unit works with an older head.

**Volume.** Stock has 28 steps: 1 dB apart at the quiet end, 2 dB at the loud end. The quietest is the least the amplifier can do,
and the next one is off, so it goes from clearly audible to nothing. Now there are 39 steps of 1.5 dB. The loudest is stock's, and
the quietest is 23 dB below stock's quietest. What the amplifier cannot do, `volume-main` does by scaling the received audio,
with a factor stock has but always leaves at 1. Off is still off. The sidetone is not affected; it has its own setting, as before.

In the data modes AUX OUT gets the same samples as the speaker, so there the audio is not scaled, or its level would follow the
volume knob. The lowest 16 steps then all sound the same, as loud as stock's quietest.

The stock volume byte still holds the nearest stock volume, and four unused bits hold the rest (`patches/volume.h`). So the volume
stays as it was after flashing, and stock firmware in either unit still works, with stock's steps.

**User define 2.** Hold the volume knob: it sets a function of your choice, from the same list as "User define", in the usual
popup, and the volume bar goes grey. Back to volume: press the knob (that does not switch to the phones), hold it again, turn
nothing for 15 s, or start RIT, XIT or another function of the dial. The dial goes on tuning meanwhile; with stock's user-defined
functions it often changes the same value. FUNC, then hold the volume knob: the list to choose the
function from (see "System menu"). The choice is kept with the other menu settings. Until then it is
"Freq 100 kHz".

**User define.** Both knobs share one list (`define-head`): Freq 100 kHz, 10 kHz and 1 kHz, RIT, XIT, Filter Width, Center, Low and High,
Notch Pitch, Squelch, Power, RF Gain, Span, Speed, CW Tone, CW Volume and Mic Gain. Six of them are stock's, which has other names for some: SQL Level, PO Level, FFT Scale, Key Speed. A press makes the filter knob set
the filter, until it is held for a second; then it sets its choice again. Held once more, it opens its list.

- With stock's functions the dial sets the same value for 15 s. With ours it goes on tuning, unless it was already setting that value.
- RIT and XIT go in steps of 10 Hz, to the next multiple of 10, so 0 is easy to find. The dial still does single Hz.
- Filter Width and Center are those of the filter mode Simple, Filter Low and High those of Edges, and all four work in both. So width on one knob
  and center on the other, or low and high, needs no pressing. In stock filter mode the popup says "Stock" and nothing changes, because its two
  windows have none of these. AM and FM have only a width, which Filter High sets, too.
- Notch Pitch (V1.156) goes by 10 Hz, as in the settings of the notch, and turns the notch on with the first click. Only to look at it, by holding the volume knob, does not.
  In V1.156 one needed a button or the menu to turn it off again. Since V1.157 holding the knob does that, if the notch is on in the present kind of mode: the filter knob while it is not for the filter,
  the volume knob while it sets the pitch, which makes it the volume knob again as before. The window says NOTCH OFF for 1.5 s, and the next click has the notch on again, at the same place. A press leaves it on, because
  that is the way back to the filter or the volume with the whistle gone. The end of the range would have been another place for "off", but from 1000 Hz that is up to 95 clicks away.
  While the notch is on, the list for the filter knob needs FUNC and holding the knob, or a second hold.
- Mic Gain (V1.156) is stock's window for FUNC and POW, always its first page, so it never switches to the line input.
- On the filter knob, popups go after 1.5 s, and Span's now does too: stock's stayed until something else drew over it (**emulated**).
  Stock gives a popup another 15 s when the dial turns; one that is not about the dial now keeps its 1.5 s.
  Stepping the frequency shows no popup there, as in stock.
- The choice is a number in the menu settings. Stock's six kept theirs, and the list has an order of its own: what the receiver
  is tuned with first, then the rest. Stock firmware does
  nothing with a higher one (**emulated**).
- The volume knob's number has half a byte, and the 15 in it is a radio that never saved one. So there both Filter Low and Filter High are 14, and a bit
  of the filter knob's word says which (`patches/define.h`). A head with V1.94 or older makes Freq 100 kHz of what it does not know: of Filter Low
  and High on either knob, and with Filter High on the volume knob also of the filter knob's choice.
- From the 17th function on the numbers start at 0 again on both knobs, and a bit of `struct latest` (`patches/saved.h`) is 0 instead of 1. An older head does the function with the
  lower number then: Freq 100 kHz for Notch Pitch, and Squelch for Mic Gain.
- V1.83 and V1.84 forgot the filter knob's choice at power-on if it was one of our eight: stock's check at start-up put it back to Freq
  100k. The volume knob's was kept. The test had only read the settings again; it now runs stock's start-up.

**User define 3 to 7.** Hold MW, A/B, PRE, CMP or NB for a second: it switches something, and the new state shows for 1.5 s while the dial
goes on tuning. FUNC, then hold: a list to choose from (`button-head`). A short press does what it always did.

| Choice | Switches |
|---|---|
| Filter Mode (MW starts with it) | Stock, Simple, Edges, and around again, as in the system menu |
| Break-In (A/B starts with it) | On and off. The mode in the corner is red while it is off (stock) |
| Noise Blanker | On and off |
| Sideband | CW and CWR, LSB and USB, L-D and U-D. Nothing in AM and FM |
| Key Type | MAN, AUTO-L, AUTO-R: a straight key or bug, or a paddle either way round |
| RIT/XIT | Both to 0, then both back to what they were |
| Span Wide (PRE starts with it) | 48 kHz, then back to the last span; 5 kHz if there has been none |
| Notch (NB starts with it) | Nothing yet: it opens the settings of the notch filter, see below |
| Notch On/Off | The notch filter, without its settings |
| Peak Filter (CMP starts with it) | The peak filter on and off; a short press then sets its width, see below |
| CW Auto Tune | Nothing: it tunes to the station that is heard, see below |
| Digital NR | On and off; a short press then sets its strength, see below |
| Auto Notch | On and off |
| CW Focus, Daylight | On and off, as in the menu. The whole screen is drawn anew |
| Split | On and off, as FUNC and AGC do |
| Low Power | To the power of the line "Low Power" in Transmit, 1 W at first, and back to what it was |
| Favorites | Nothing: it opens that page of the menu |

The last five are new in V1.156. "Low Power" keeps the usual power in the flash, so it also comes back after a night without a supply. Whatever is set by hand in between is the usual power from then on.
If there is no other power than the low one yet, it stays there: a button of that name must not send more than anybody has asked for.

**FUNC, then PRE or VM** (V1.156). A press of the two does nothing in stock but leave FUNC on (**emulated**). Now each can do the same things as a held button. Nothing is chosen at first, and then the press opens
the list, with "Not set" at its top. Once something is chosen, it happens at once, and FUNC is off again. To choose something else: FUNC, then hold VM. FUNC, then hold PRE is the list for holding PRE, as
before, and NEXT goes from there to the one for FUNC and PRE, and back. Holding VM without FUNC is still the callsign editor. In the menu they are F+PRE and F+VM in the topic Buttons. The other buttons already
have something behind FUNC in stock.

The two offsets to come back to are forgotten at power-off, so an old one cannot turn up the next day. The span is kept. Apart
from the notch, the peak filter and CW Auto Tune nothing changes for the main unit: all of these are settings that it gets anyway.
Up to V1.97 CMP started with RIT/XIT.

**Notch filter.** The G90 has no hardware for one, and stock has nothing hidden: its strings know only the noise blanker. But behind the
converter everything is software. `notch-main` takes a piece out of the audio, ahead of the AGC and of the CW decoder. So a carrier in
it is not only gone from the speaker, but no longer turns the receiver down either. The filter's own windows cannot do that for a
carrier between their edges. It works in every mode, but not if the converter itself is overloaded. The S-meter and the spectrum are made
elsewhere, so the carrier stays visible.

Hold NB, or the button that has it. The settings work like those of the noise blanker: the dial changes one, a short press of the same
button goes on to the next, and after the last one the dial tunes again. Holding it again closes them at any time, and so do 15 s
without a turn.

| Setting | What it does |
|---|---|
| NOTCH | On and off, also after power-on (V1.154; before, it was off then). The first time it is 200 Hz above the CW tone, or at 1000 Hz in the other modes |
| N PITCH | Where it is in the audio, 10 Hz a click, as far as the filter lets something through |
| N WIDTH | 50, 100, 200 or 300 Hz for a carrier, 500, 700, 1000 or 1500 Hz for a station (V1.109). 100 Hz in CW and 200 Hz in the other modes, until it is changed |
| N FOLLOW | On: it stays on the carrier when the dial, RIT, the sideband or the CW tone changes. Off: it stays at the same pitch |

**One for each kind of mode** (V1.109): CW, SSB, data, and AM with FM. Each has all four settings of its own, so a notch for a whistle in SSB is not in the
way in CW, and is there again after going back. When MODE is pressed with the settings open, the value in the popup is the one of the new mode.
All bands share them, and both VFOs unless "Separate VFOs" is Full.

In AM and FM it always stays at its pitch: a whistle there is the difference between two carriers, and tuning does not change it. When the
carrier is tuned out of what can be heard the notch does nothing, and N PITCH says `---`; tuned back, it is there again.

The width, N FOLLOW and the pitch that the dial has set last are saved. If the notch is switched on where its carrier is not to be heard, or after
power-on, it starts at that pitch. That it is on is saved since V1.154, and where on the air. What V1.108 or older had saved for the widths and N FOLLOW goes on until something is
changed, and stays as it was for a way back.

**Where the settings are saved** (V1.154, `saved-head`, all **emulated**). Every setting, stock's and ours, is one of 292 numbered words: the menus of stock, its settings, the bands, ours (`patches/saved.h`), the filters, and the
notches. They are in two pages of the flash.

- **The log**, `0x0803e800`: all words, a number and a sum, and then a list of changes. A change is 8 bytes: the new word, which one it is, and a sum. There is room for 109. The first 39 words are what stock's menus save, in the same place.
- **Stock's page**, `0x0803e000`: stock's 227 words where they always were, and behind them the rest, with a number and a sum. It is written when POWER turns the radio off, and when the list is full. Then the log is erased and begins anew.
- One page is always whole while the other one is erased. At power-on the one with the higher number counts, if its sum is right. With the power gone after any number of words every setting is as before, or it is new.
- When: as the menu closes, or a second after the last change if it stays open; and a second after the last change by a button or a knob, but not on the air, because the processor stands still while the flash is written (0.2 ms for a
  change, about 0.1 s when the list is full). The frequency waits until the dial has rested for 30 s, or goes along with the next setting: a program at the CAT port can turn the dial day and night, and the flash wears out.
- **When the supply fails**, only what is new in that last second is added to the list: 8 bytes for each word, less than a ms. Nothing is erased. Then the head waits until the supply is back, or half a second, and resets as in stock.
- Wear: 1000 changes erase each page 9 times. The processor is good for 10,000 times. If the list is full a second time without power-off, a change waits for 2 s, then for 3 s, and so on, in case that something ever changes by itself.
- Not saved: what RIT/XIT Off goes back to, and what is open on the screen.
- A radio with V1.153 or older keeps its settings. After POWER that is also true for the way back to those, and to stock. After stock's firmware has been in the radio its settings count, and ours are as before, unless one of its
  menus has saved something. A factory reset leaves ours alone, except that both VFOs are equal then.

On the scope the notch is a gap in the painted passband, as wide as the filter, with a white line exactly in the middle. Zoomed out the gap is
narrower than a pixel or two, and only the line is left. A wide one ends at 0 Hz. The line is grey while it does nothing: switched off with its settings open, or out
of reach. AM has one on each side. In FM a pitch has no place on the scope, so there is none.

The wanted signal at the speaker (**emulated**, the whole receive path; the last row is the same with slow AGC):

| Wanted, and carrier | Alone | With the carrier | With the notch |
|---|---|---|---|
| CW at 700 Hz, 40 dB stronger at 850 Hz | -53 dB | -85 dB | -53 dB |
| CW at 700 Hz, 60 dB stronger at 820 Hz | -53 dB | -105 dB | -53 dB |
| SSB tone at 800 Hz, 40 dB stronger at 1500 Hz | -55 dB | -85 dB | -55 dB |
| The same, 60 dB stronger | -55 dB | -105 dB | -55 dB |

The width matters more for how exactly it has to be set than for how deep it is. CW at 700 Hz, notch at 850 Hz, a carrier 40 dB stronger;
without the notch it takes 32 dB from the wanted signal (**emulated**):

| Width | Takes over 30 dB within | Takes over 3 dB within | Wanted signal is down, carrier 0, 10, 20, 30, 50 Hz beside the notch |
|---|---|---|---|
| 50 Hz | 11 Hz | 27 Hz | 0, 3, 24, 30, 32 dB |
| 100 Hz | 21 Hz | 54 Hz | 0, 0, 3, 16, 28 dB |
| 200 Hz | 42 Hz | 109 Hz | 1, 1, 1, 1, 12 dB |
| 300 Hz | 62 Hz | 165 Hz | 4, 4, 4, 4, 4 dB, all of it from the notch itself |

From 500 Hz on it is another filter. The one for a carrier takes 40 dB over a third of its width, which is not enough to remove speech. The wide one is an
elliptic band stop of four sections, worked out by the main unit for every pitch: 40 dB over 0.62 of the width, 3 dB at its edges, and within 0.5 dB
an eighth of the width further out. It rings for 10 to 30 ms, and for longer only below 50 Hz, where there is nothing to hear. A station
in SSB with a stronger one beside it, whose speech is three to five tones here; the wanted tone at 800 Hz alone is at -55 dB (**emulated**, the whole receive path):

| Notch | Neighbor | Without | Notch of 300 Hz | This one |
|---|---|---|---|---|
| 500 Hz wide at 2000 Hz | 260 Hz wide, 40 dB stronger | -84 dB | -74 dB | -55 dB |
| 700 Hz wide at 2000 Hz | 400 Hz wide, 40 dB stronger | -84 dB | -79 dB | -55 dB |
| 1000 Hz wide at 2300 Hz | 600 Hz wide, 40 dB stronger | -83 dB | -79 dB | -55 dB |
| The same | The same, 60 dB stronger | -104 dB | -99 dB | -58 dB |
| 1500 Hz wide at 2400 Hz | 900 Hz wide, 60 dB stronger | -101 dB | -99 dB | -55 dB |

What the wanted station says in the gap is gone, too. So 500 or 700 Hz at the upper end of the passband should be of the most use. If the neighbor
is at the very edge, moving the filter's own edge does the same with nothing lost.

The new frequency and the new pitch travel in the same frame, but the carrier needs 5 ms through the receiver's filters, so the notch
waits for it. Without that, every step of the dial let a strong carrier through for a moment, and the AGC turned the station down. Now,
with a carrier 40 dB stronger, 10 Hz steps 25 times a second and a width of 100 Hz, the station drops by 4 to 7 dB for a moment. A notch
that stands still while the carrier moves costs 13 dB on average. Fast tuning, 50 Hz a step and 200 Hz wide, still gives short dips of 10
to 18 dB (all **emulated**).

It costs 450 instructions a block, 540 for a wide one, about 1 % of the receive interrupt. Switched off, the sound is the same to the last bit, and the
four narrow widths are to the last bit those of V1.108. The setting travels in bits that stock does not use (`patches/notch.h`). While a CW message
plays or its editor is open these are something else, and the notch stays as it was. A main unit with V1.108 or older makes 50 Hz of 500, 100 of
700, 200 of 1000 and 300 of 1500.

**Quick paddle presses.** The owner's quick presses did not always register. The stock keyer looks at the paddles when an element's
gap ends, and in MODE-B at the opposite paddle during an element. Whatever is pressed and released in between is lost: any press
that is over before the gap is, and a second press of the same paddle during an element. An operator who taps every element 20 to 50
ms early at 20 WPM loses up to 15 of 60 (**emulated**). Our earlier builds were the same as stock here, tick for tick.

Now each paddle remembers one new press until its element begins, in MODE-A and MODE-B. Presses that stop a message are not remembered.

**A paddle that rebounds.** Until V1.129 a press was new when the paddle had been open for 10 ms before and closed for 5. The owner noticed that a bouncy iambic paddle had got worse with our keyer, and that was
right. When an arm springs back or a contact closes once more 10 to 25 ms after it was let go, stock does not look at that moment, but our memory did. 60 taps of 30 to 60 ms, between 15 and 25 WPM, sent as
(**emulated**):

| | Stock | V1.129 | Now, 5 ms | Now, 10 ms |
|---|---|---|---|---|
| Clean, or a contact that bounces for some ms | 60 | 60 | 60 | 60 |
| The arm comes back when it is pressed, and then stays | 60 | 81 to 95 | 60 | 60 |
| It closes again for 5 to 12 ms after it was let go | 60 | 88 to 101 | 60 | 60 to 61 |
| It touches the other side for 5 to 12 ms then | 85 to 92 | 91 to 107 | 92 to 99 | 71 to 77 |

Now "Key Debounce" is for paddles as well. With n ms a press is new when the paddle has been open for 15 + n ms before and closed for 10 + n, a break of up to n ms is none, and while something is being
sent, a contact counts as closed after n ms. The first press after a rest still counts at once. With Off, held and squeezed paddles are exactly as in stock. A lever that hits the other side is looked at all
the time in MODE-B, also by stock: there 10 to 12 ms help.

**Straight key and bug.** The owner's bug sounded choppy, with muddy dits, and the question was whether our changes did it. They
do not: from the contact to the sidetone samples, our earlier builds are the same as stock (**emulated**). But stock reads the
contact once a ms and follows it exactly, so a contact that chatters or breaks is heard and transmitted. The tone takes about 5 ms
to rise, and every break starts that again. Chatter in the first 5 ms of a 40 ms dit makes it 5 ms shorter, and later breaks dent
it.

Now a break of up to 5 ms does not count. The radio only knows afterwards that it was one, so all the keying comes 5 ms later, start
and end alike, and lengths stay as they are keyed. A clean, a chattering and a breaking contact then give the same dit, sample for
sample. The time is set with "Key Debounce" in the system menu, 1 to 15 ms, or Off, which is exactly stock. It has to stay well
below the shortest gap between dits, 34 ms at 35 WPM and less with a heavy bug, or dits run together. Longer breaks, and a contact
that closes when it should not, are not dealt with.

The time travels in the frames that go to the main unit when no message plays (`patches/keyer.h`). With an older head unit it is 5 ms.

The timing of the keying is otherwise as in stock (**emulated**, both interrupts and the main loop sharing the processor's time, 25
WPM, BK Delay 0, paddle closed 60 to 150 ms after the last element, also just as the radio goes back to receiving). No element is
lost. Transmission starts at most 3 ms later than with stock when a zoomed picture is being calculated.

**Supply voltage.** Amber when the battery is getting low, red when it is nearly empty. "Battery" in the system menu sets the limits:

| Battery | Amber below | Red below | At amber, at rest, roughly |
|---|---|---|---|
| LiFePO4 (4 cells; the default, and the owner's) | 12.0 V | 11.5 V | 10 % left |
| Li-ion 3S | 11.1 V | 10.8 V | 10 to 20 % |
| Lead-acid | 12.2 V | 11.8 V | half, where it should not go much lower |
| Off | - | - | |

The percentages are from battery sellers' charts (**reported**), which do not agree closely. The radio takes 10.5 to 16.5 V. So red comes
early for Li-ion, because the voltage sags while transmitting, and 4 Li-ion cells are not in the list: full, they have 16.8 V. The
maker gives the reading an error of up to 0.3 V (**reported**).

Each frame has one raw sample, so a colour changes only after 4 s of readings, and goes back at 0.2 V above the limit. Nothing counts
while transmitting and for a second after, but the colour stays. (47 and 12 frames. Up to V1.115 this said half as long.)

**XIT.** FUNC, then hold the dial. Works like RIT, -500 to 500 Hz in 1 Hz steps, and the two are independent. The main unit adds
it at the only place where it tunes to transmit (`0x0800bfae`), so a change takes effect at the next key-down. With split it
applies to the other VFO. The amber line and the transmitted picture move with it, and the band limits are checked against the
frequency plus XIT. It is kept, doubled, in the high half of the RIT word: stock ignores that half but fills it with ones when RIT
is negative, so odd means none. The built-in tuner still tunes up on the dial frequency.

**Receive line.** While the radio would transmit on another frequency than it receives on, because of XIT, RIT or split, a light blue
line (#66ccff) marks the receive frequency: the dial with RIT. The amber one is on top where they meet, and the two are as far apart as
the two frequencies. In CW a station on that line has the CW tone, in SSB it is where a station's carrier belongs. With RIT and XIT equal there is only the
amber line, and also while transmitting. Up to V1.105 it marked the middle of the passband. That is the same only while the filter is
centered on the CW tone: with a tone of 390 Hz and a filter from 90 to 540 Hz it was 75 Hz off, and in SSB it was in the middle of the audio.

**RIT and XIT label.** Under the signal strength while receiving, where stock shows a boxed R and the RIT offset (`0x08009790`).
XIT had a boxed X in the same place, and with both on it was one line, `R-500 X+300`. Since V1.160 they are words, one below the other: `RIT -500` and
`XIT +300` (`usual-head`, which has the whole label; `xit-head` had it before). The letters in the boxes were three pixels wide. Stock uses the line for ALC while transmitting, so there is no label then.

**Separate VFOs.** System menu, topic Tuning (`vfo-head`): what each VFO keeps for itself. Stock has that for the frequency, the mode, PRE/ATT and the AGC. Until V1.134 the
setting was called "VFO A/B", and Off was "Shared", and from then until V1.154 "VFO A/B Split". It has nothing to do with "Split", which transmits on the other VFO.

| Choice | Each VFO has its own |
|---|---|
| Off | as in stock, all else is shared. What a radio has that never saved it |
| Basic | also the volume (V1.130), RIT, XIT, span, averaging, and the filters of all modes |
| Full | also notch, peak filter, Digital NR, Auto Notch, noise blanker with level and width, the digit that the dial tunes, and VFO Scroll (V1.135) |

- Everything else is always shared: power, CW tone and speed, the keyer, microphone, compressor, squelch, and Filter Mode, which says how the filter knob
  works.
- RIT is that of the VFO one listens on, XIT that of the VFO that transmits. So with split on, the sign under the signal strength has RIT of the one and XIT of the
  other, and switching split changes XIT. Stock does the same with the mode: it transmits in that of the other VFO.
- FUNC, A/B (A=B) copies all of it to the other VFO, with split its XIT, too.
- When it goes from Off to Basic or Full, both VFOs start with what is set at that moment. Back to Off, the settings in use stay and the
  other VFO's are gone. Going past Off in the menu does nothing: a choice is put to use when another line is marked or the menu closes.
- The button for RIT/XIT and Span Wide remember for each VFO what they go back to. Notch and peak filter are on or off after power-on as they were (V1.154).
- An open notch setting closes when the VFO changes with Full, because its value was the other VFO's.
- A factory reset gives both VFOs stock's defaults. The choice itself stays, as the other settings of ours do.

How it works: every setting stays in the place where stock or our patches have it, so no code that shows, changes or sends one had to change. That place belongs
to the VFO in use. The other VFO's settings are packed into 40 bytes next to our other saved ones (`patches/saved.h`), and are exchanged with it when the VFO
changes. The A/B key does that in one go with interrupts off, for less than 50 us (**emulated**), so the main unit never gets the frequency of
one VFO with the filter of the other. CAT, split and the menu can change the VFO or who transmits in other places; the main loop looks for that in every
pass. After a change by CAT one frame can still have the old settings, for up to 0.1 s. An older head leaves all bits of the 40 bytes 1, which is Off.

**Peak filter.** In CW and CWR only. Everything but the CW tone gets quieter, down to a sixth (-15.6 dB), but does not vanish as it would with a narrow
filter. So a station can be heard on its own, and one still notices when somebody calls beside it. The station itself stays exactly as it is.

- Hold CMP, or the button that has it: on, and the popup shows the width. While it does, a short press of the same button sets the next one: 40, 80 or
  150 Hz. After that a short press is stock's again. Hold: off.
- It is on or off after power-on as it was (V1.154). The width is saved, too, in the byte of the filter mode. A head with V1.97 or older starts with the Stock filter mode if that width was
  not 80 Hz, and has to be told the filter mode again.
- The filter icon has a golden spike in the middle while it is on, as wide as the filter is.
- It is at the CW tone, wherever that is set, so the station has to be tuned in. That is what CW Auto Tune is for.
- It is ahead of the AGC, so a station beside the tone turns the receiver down less. The CW decoder, CW Auto Tune, the S-meter and the scope do not notice it.

| Width | Noise, with a 500 Hz filter | 40 Hz off | 100 Hz off | 200 Hz off |
|---|---|---|---|---|
| 40 Hz | -8.5 dB | -6.5 dB | -11.7 dB | -14.1 dB |
| 80 Hz | -6.2 dB | -2.9 dB | -7.7 dB | -11.4 dB |
| 150 Hz | -4.1 dB | -1.0 dB | -4.0 dB | -7.8 dB |

These are calculated; at the speaker the emulated receiver has the same 11 dB at 200 Hz. It is a single second-order section with soft sides, so it rings much
less than a steep filter of that width. It costs 190 instructions a block. Switched off, or in another mode, the sound is the same to the last bit.

**CW Auto Tune.** Hold the button that has it (none does at first: FUNC, then hold a button, and choose it). The dial goes to the station that is heard, in steps
of 10 Hz, so that it is at the CW tone and we transmit on its frequency. The popup shows by how much. Stock's TUNE is for the antenna; this has nothing to do with it.

- If RIT is on, RIT moves instead: then the dial is where one wants to transmit. The same with a memory, because stock does not let the dial move there.
  Past RIT's 500 Hz it says TOO FAR and does nothing.
- NO SIG: nothing is 3 times as strong as the noise. CW ONLY: another mode.
- The main unit listens all the time (`decoder-main/finder.h`), so there is nothing to wait for: about 0.1 s for question and answer. After the dial has moved it needs
  0.7 s, less than the second that the button is held.
- Only what the filter lets through counts, up to 500 Hz from the tone. Keying wins over any steady carrier; a carrier is only taken if nobody is sending. Of two stations
  the stronger one wins, but 250 Hz off counts as 3 dB weaker. With several in the filter, make it narrower, or tune closer first.
- While we transmit it takes nothing in, and what it knew stays. The first 0.13 s afterwards do not count: a cut in the sound looks like keying, and a carrier
  would win. A test found that.
- It takes up to 91,000 instructions every 32 ms in the main loop, about 2 % of the processor's time.

| Simulated, within 5 Hz of the station | |
|---|---|
| 0 dB in 500 Hz or better, 8 to 40 WPM | 99 to 100 % of the time |
| -3 dB, -4 dB, -5 dB | 99 %, 91 %, 67 % |
| A carrier 40 dB stronger 140 Hz away | 100 % |
| A carrier 20 dB stronger that fades by 20 dB in 2.5 s | hardly ever: it takes that for keying |
| 40 minutes of noise | nothing found |

**Power On and Power Off.** Two lines in the topic System of the system menu. New is CRT for both; Stock is still there.

| Power Off | | Power On | |
|---|---|---|---|
| CRT | The screen stands still until the supply is cut. Then it is squeezed to a bright line, the line to a dot, and the dot fades: 0.85 s | CRT | A line grows in the middle and opens into the logo: 0.4 s |
| Band fade | The stations sink into the noise, the noise and the S-meter follow, then the light goes down: 0.9 s | Refit (V1.148) | G, 9 and 0 come up one after the other, REFIT grows beside them, and the white line runs out in the zero. Then the callsign, letter by letter, and the version: 0.7 s, or 0.9 s with a callsign |
| | | Noise | Static, and piece by piece the logo and the words take its place: 0.55 s |
| | | Fade in (V1.116) | The logo is there, and the light comes up from dark to what "Backlight" says: 0.7 s |
| Stock | BYE | Stock | The logo |

- Switching off takes no longer than in stock (**emulated**: 1.15 s after the settings are saved), because stock waits anyway
  for the main unit, which needs 1 s. It is now asked at the start instead of after BYE. If it needs longer, the screen stays dark (or, with CRT, stands still) and the
  head waits as before, up to 3 s.
- The start-up screen is there for 1.1 s, as in stock, and from V1.117 on for at least 0.7 s when nothing moves any more: 1.6 s in all with "Refit" and a callsign. "Refit" is saved as 1, as "Dish" was, which it replaces.
- Any key but POWER still ends the start-up picture at once, and FUNC still leads to stock's reset.
- The two lines at power-on, "WorkParam=96 Bytes" and "BandGroup=0 Bytes", are gone with every choice.
- When the supply is cut, nothing plays: there is no time for it, and stock shows no BYE then either.

**Start-up screen (V1.117, the logo V1.148).** In the middle of the screen: the logo of G90 Refit with REFIT upright at its right, 110 x 50 pixels, the callsign in gold and in large letters if one is saved, and
the version in small grey ones. Without a callsign the other two move together.

- Stock has its dish and XIEGU or the callsign there. Up to V1.147 the dish was still there, and "G90 Refit" where the callsign goes, or in the small line. The owner wanted the logo instead.
- The logo for the radio is not the one of the page made smaller: `boot-head/logo.svg` is drawn on the grid of the screen, with strokes of 7 pixels (REFIT: 3), so that all straight
  edges are sharp. `go run ./cmd/docs logo` makes `boot-head/logo.h` of it, which has it as runs, 675 bytes, with four levels of brightness. Which pixels are white and which golden follows from where they are.
- The logo, the callsign and the version have 72 rows, 4 more than the memory for a picture had. Those are in the memory of stock's waterfall, which stock clears before it shows the main screen.
- It is the same with every choice of "Power On", also with Stock, which only means that nothing moves.
- Then the light goes down in 0.16 s, the main screen is drawn in the dark, and the light comes up on it in 0.24 s. That is also the same with every choice.
- Stock clears the logo and draws the main screen within 65 ms, in plain sight, with 00.0V and -256dBm until the first frame of the main unit is there. Now the light waits for this
  frame, but not longer than 0.3 s, so a head without a main unit is not dark. Usually it has long arrived, and it is dark for about 80 ms (all **emulated**).
- The light rises in the timer interrupt, a step a tick. The main loop needs 35 ms to paint a frame, and it would rise in steps.
- With a key held it goes on at once and the light stays on, for stock's reset.

**The moment of the cut (V1.116).** Stock's main unit silences the speaker as soon as it hears that it should switch off (`0x0800c486`), saves its calibration, waits for 1 s (`0x0800c4a0`),
sets bit 2 in its answer, and switches off the audio amplifier (PC8) and 1 ms later the supply of the radio (PB8). Its program goes on as long as POWER is held. So there are two things to hear, 1 s apart: the band
goes silent, and then comes the click. Up to V1.115 the picture collapsed at the first of them and was dark 0.1 to 0.3 s before the second.

With CRT the head now sets bit 7 of byte `0x37` in the frames that ask to switch off, and the main unit does it differently: the band goes on, a tune or "dit dit" is played to its end, and there is no second of waiting. It sets the
answer, waits until a whole frame with it has been sent, and then switches off. The head holds the picture still and collapses it when that frame is there. So sound, click and picture go
within 5 ms (**emulated**, with the link's real speed; on the **radio** the owner sees and hears them together), 0.1 to 0.3 s after the 0.75 s for which POWER is held, or up to 0.15 s after the tune. From then on it takes 0.85 s until the screen is dark.

- With Band fade and Stock, or with an older head, the main unit does what stock does, to the millisecond.
- With an older main unit the picture stands still for 1 s, and then collapses with the click, too, up to 0.1 s after it.
- If there is no answer the picture collapses after 2.2 s.

"Fade in" is a fifth choice for "Power On". Two bits hold the other four; this one is a bit beside VFO Scroll's (`patches/menu.h`), so an older head shows CRT instead.

How it works: the screen cannot be read, so it is drawn once more, but what goes to it is kept in unused memory (50 ms). That is a number for the colour of each pixel, and
every other row: 160 x 64 bytes, and the main screen has about 60 colours. While nothing is kept, the three functions that send to the screen do what stock's do. At power-on the
logo and the name are kept in full, so the last picture is exactly stock's.

"Band fade" lets stock paint: it only gets a weaker spectrum in every frame, and frames from the main unit are not taken meanwhile.

"Noise" is drawn afresh 18 times, 30 ms each, in grains of 2 x 2 pixels. Each has a brightness by chance, and by chance it is already gone or not. It is saved as 3, because
V1.99 saved 2 for Stock. A head with V1.99 shows CRT instead.

Both choices are saved in the byte of the filter mode, so a head with V1.97 or older starts with the Stock filter mode if one of them is not CRT.

**Dit dit.** A third choice of "Power Beep", which stock calls "ON/OFF Beep", for switching off only. The main unit then sends two single dits, with the space between letters: E E, as at the end of a contact. They have the
CW tone, the speed of the keyer, and the sound and the volume of the sidetone, in every mode. Nothing is played at power-on. At 20 WPM it takes 0.3 s. Slower than 7 WPM the main
unit waits a little longer before it answers, so it is never cut off; at 5 WPM it answers after 1.3 s instead of 1 s. With "dit dit" stock's own setting is Disable, so a unit with older
firmware is silent.

How the units talk about the peak filter, CW Auto Tune, "dit dit", noise reduction and Auto Notch: byte `0x37` of the head's frame, between the number of the VFO and the next word. Stock's main unit never reads it, in no mode, and nothing on
stock's head sets it (`patches/extra.h`). Two places that looked free were not. Bits 16 to 19 of word `0x30` are `volume-head`'s; a test for the
peak filter noticed. And word `0x4c` is the value for writing the calibration: a request in word `0x48` puts it into the main unit's table at `0x2000d754`. Leave that one alone.
Word `0x48` has room for more: stock knows the kinds 0 to 3 in its four highest bits, and bit 31. Until V1.130 kind 4 asked for the numbers of the tuner.

**CW decoder.** Stock's takes a dit to be 80 ms and compares with the tops of the marks, and its filter is narrow. So it needs a clean
signal of about 18 to 22 WPM within 20 Hz of the CW tone. `decoder-main` replaces it; how it works is at the top of
`patches/decoder-main/decoder.h`. In short: it finds the strongest keyed signal within 100 Hz of the tone and inside the filter that is
set, follows its fading, and tries twelve speeds from 8 to 47 WPM side by side. Steady carriers are ignored.

Wrong characters (**emulated**, "CQ CQ DE K1ABC K1ABC K" through the receive interrupt of both firmwares; SNR for 500 Hz):

| Signal | Stock | New |
|---|---|---|
| 12, 15, 18, 22, 28 WPM, exactly on the tone | 64, 50, 5, 9, 18 % | 0 % |
| 15 WPM, 15 Hz off | 50 % | 0 % |
| 15 WPM, 30 or 60 Hz off | 95 % | 0 % |

And the new one alone, on longer texts (simulated, the same code compiled for the Mac):

| Signal | Wrong |
|---|---|
| 9 to 43 WPM, SNR 2 dB or better, up to 90 Hz off | under 0.5 % |
| SNR 0 dB; -2 dB at 15 WPM | 0.5 %; 6 % |
| Fading of 15 dB, a drifting or chirping transmitter, a steady carrier nearby | 0 % |
| Lengths uneven by 15 %; by 25 % | 1 %; 15 % |
| Another station 200 Hz away, as strong; 20 dB stronger | 0 %; 10 % |
| Two others 70 and 80 Hz away, 6 dB weaker; a pile-up | 6 %; 18 % |
| Two loud static crashes a second | 18 % |
| Two operators in turn, one 12 dB weaker; one twice as fast on the same frequency | 3 %; 21 %, in the first words after each change |

Noise alone prints nothing. A letter appears 0.6 to 0.8 s after its end. The first one comes about 1.5 s after a station starts (2
s at 10 WPM), because it is held back until the speed is certain. A stray E or T can still come out just before a station starts,
and when the noise gets louder at once.

It costs the receive interrupt nothing extra (52 % of the processor, as before) and the main loop 3 % (**emulated**, estimated from
instruction timings). The longest it holds up the main loop is 0.4 ms.

The main loop takes one character at a time (`0x0800cbdc`) and adds it to a line of 27 that goes to the head. `keyer-main` puts
what the keyer sends into the same line: paddle, straight key and messages, not the editor. The new decoder does not listen
while the radio transmits or the sidetone sounds, nor for 0.3 s and 8 dits after, so gaps in our own keying add nothing. When we start to
key it finishes the last letters first, and only then does our own text follow. Stock swaps two characters, once, when the line is first
full; `keyer-main` avoids that by starting with 27 spaces.

**The last letter twice.** With Break-In off and no antenna the owner saw the last letter again, or one like it (2026-12-26). With Break-In off the radio
does not transmit, so the receiver goes on while one keys. The receiver turns a signal f Hz below its centre into a tone of f Hz. So
if a trace of the sidetone gets into the converter for I and Q, it comes out exactly at the CW tone, where the decoder listens best. What
the decoder made of it was dropped, but only until 7 dits after the last element, and a letter appears 0.6 to 0.8 s after its end. The
last one came too late to be dropped.

- With the sidetone of the whole firmware led back into its receiver 20 to 60 dB lower, "RK" became "RKK"; at 80 dB lower, near the
  noise, "RKEEE" (**emulated**). The real radio leaks, too: with V1.113 and CW Volume at its lowest the doubled letters were gone (**radio**).
- The antenna is not the cause, but it can hide it: noise from the band covers a weak trace.
- Now the decoder gets silence while the sidetone sounds, whatever makes it: keys, test tones, the sample of a new sidetone.
  CW Auto Tune hears through the same receiver, so our own tone is not a station for it any more.
- The receiver was also on again 0.3 s after an element, which is shorter than the gap between words below about 28 WPM. Letters of a
  station got in between our own words, with Break-In on as well. Now it waits for 8 dits (2 s at most, if tuning up with a straight key has
  misled the keyer about our speed).
- And when it was on for less than about 0.5 s, the noise was measured with half of the samples still silent, so it seemed low, and noise
  became letters: with three gaps of 0.2 s, in 612 of 800 cases (simulated). Now the measuring waits until all of them are received: 0
  of 8000. An answer that begins at once is read as well as before.

Stock centres the line, so it grows both ways, and 27 characters of 6 pixels do not fit on 160. `decoder-head` shows the last 25,
entering at the right, with 5 pixels free at either end. The bar is 10 rows high instead of 15, and the newest 11 rows of the
waterfall stay above it.

**Room for the waterfall.** Six of those rows come from the spectrum. It has six sections of 6 rows; while the decoder is on, it has
five, and the trace is squeezed into them, so a strong signal is not cut off sooner. The labels and the grid do not move. One section is
the limit: the main unit puts noise at level 8 of 36, with 1 % of it above 12, or above 16 when zoomed in all the way (**emulated**).
Squeezed, that is at least one row below the RIT and XIT label; with two sections less they would touch. The stock painter still draws
all 37 rows in memory, and `decoder-head` copies the upper 31 to the screen. The waterfall's colors are those of the full levels.

**Colours.** "Palette" in the system menu, topic Display, has ten palettes: Classic, Contrast, Ocean, Fire, Viridis, Phosphor, Amber, Night,
Gray and Pink. A palette sets the waterfall, the trace, the shade below it, and the level in dBm and the RIT and XIT label, which stock draws like
the trace. The grid, the passband, the amber line and the light blue line are the same in all of them, and so is the rest of the screen.
"Text Color" in the topic CW (until V1.154 "Decoder", in Display) sets the decoder's text: Auto (that of the trace), Green, White, Yellow, Amber, Cyan, Pink or Red. Both show a
sample below the lines, also in their lists. Classic with Auto is stock, to the pixel (**emulated**), and is what a radio has that never saved a choice.

Each new palette is six colours, evenly spread over the 36 levels, and gets brighter all the way. So noise, at level 8, is dark, and a
stronger signal is always a brighter one; stock's goes from light blue through yellow to a darker red. A palette costs the head 13,000
instructions a frame, one every 85 ms. After a change, rows that are already in the waterfall keep their colours until they have moved out.

**Prosigns.** The same as in the owner's UV-K1 firmware: SK, BK, KA, SN, UR and SOS, each keyed as one character, show as their letters,
underlined, both received and sent. BT, AR, KN and AS stay `=`, `+`, `(` and `&`. On the way to the head each is one byte
(`patches/prosign.h`), so none is ever cut in two; at the left edge it goes as a whole. An older head unit cannot show them. In the
message editor nothing has changed: SK is `>`, and the others cannot be stored.

**Name and version.** The name under the logo is #f6ba41, which is as near to #f6bc45 as the screen can get. The logo stays white. The
Version line of the system menu shows `V1.93`, or `1.93/1.92` if the main unit has another version: that number comes with every
frame. A press opens a page of ours (V1.146, `about.h` in `menu-head`; up to then it was stock's, with BASE for the main unit and APP for the head). It has the version of each unit and the commit that it was
built from. That word of the main unit is all that the page has to ask for, a letter at a time in stock's way: 0.17 s each, because two frames of 85 ms have to come for it. So the page is there at once, and
the word is written as its letters come, 1.4 s for a release. Stock asks for 32 letters, 5.4 s, and says "loading" meanwhile. A main unit with stock's firmware is not asked. The number is in `patches/version.h`; raise it with every build. After 1.99 comes 1.100, which is `0x1100` there and in the frames; 1.99 is `0x199`, as stock's is `0x181`. 2.0 will be the first release.
A build with all patches of a unit is named after it, `G90_MainUnit_v1.93.xgf`; one with only some is named after stock's file and the
patches. Neither the radio nor the flashing program looks at the name.

**The day of the last flash** (V1.161). The header of the Version page has it, as `FLASHED 31 Dec 2026` (`31DEC26` in V1.161, where it was hard to tell the day from the year); the region that was there is at the bottom now. The radio has no clock, so whatever makes the file to flash has
to put the day in: the page of the flasher and `g90fw apply`, neither of which has the key. The file is encrypted 16 bytes at a time, without a checksum. So each unit has three blocks of 16 bytes, for the year,
the month and the day (`patches/flashed.h`), and a release brings along what these look like in the file for 2026 to 2057, 12 months and 31 days: 78 blocks, 3 KB. The page checks the file against its SHA-256 first, and then puts
three of them in. As built they are 0, so the same sources still make the same bytes, and `g90fw check` ignores the day. A file that is flashed as it was built shows none.
Each unit knows its own day, and the page has the later one, because one often flashes only one of them. The main unit's text has 32 bytes (`0x2000bc80`), of which ours needs 25. The last three have the year, the month
and the day, and the head asks for them before it asks for the word: 0.5 s more. A main unit up to V1.160 answers 0, which is no day.

**Daylight.** System menu, topic Display (V1.122, `daylight-head`). Everything on the screen passes one of three functions, so two of them can turn the colours round, and every page
is dark on light, stock's too, without knowing of it. The lightness is turned round and the hue stays: white is black, green stays green. Two corrections make that readable:

- Strong colours also get darker, a pure one to about half. Stock's green has a contrast of 1.4 to 1 on white, and 4.8 to 1 this way. Amber has 5.5, red 10.7 (calculated).
- Blue counts for a quarter, because it is nearly as dark as black. Without that the empty band in Classic stays dark blue and hides the stations. In all ten palettes stations are
  dark on a light waterfall now.

Scope and waterfall have some colours of their own there since V1.143 (`colour-head`). Classic, turned round, had a dark teal for the empty band; now it goes from white over blue and purple to dark red. The
trace is as dark as text, and covers what is behind it instead of being half transparent, and the grid is a light gray.

Amber turned round is a dark brown, and the owner could not tell small letters in it from black ones. So the three ambers in which our patches write become a burnt orange (V1.147, #cd4800): 4.6 to 1 on white, and
4.5 to 1 against black. That is one place in `daylight-head`, so it holds for the menu, CW Focus, XIT, the voltage and the SWR page alike.

**Contrast.** The same topic: Stock, Medium or High (V1.143, `colour-head`). The main unit takes the mean of all levels as the noise and puts it at 8 of 36, on every band, with 1 % of it above 12. So one curve
is right everywhere: High shows level 8 as if it were 0.8, and 12.6 as if it were 14. What is between noise and a weak station gets most of the colours, and from level 32 on nothing changes. The dark screen and
Daylight have a choice each. The first begins with Stock, which is stock's picture to the pixel, Daylight with High. Only the waterfall changes, not the scope. The choices are in the byte that has Stuck Key.

CW Focus keeps 15 shades for each point of its waterfall. Up to V1.142 they were 2.5 levels apart; now each level from 8 to 13 has its own, and those for strong stations are 3 to 5 apart.

Pixels are turned round 40 at a time on the stack, since some come from the flash and stock needs others again. That takes a few ms for each picture (**emulated**). While it is off,
the three functions do what stock's do. The start-up screen stays dark, because its pictures are made for that. When switching off, the picture that is kept has its light colours
already, and the CRT collapses in a black tube.

**POWER with the screen off.** A click of POWER switches the screen off (byte `0x200071c9`), and the next key or knob switches it on again. For as long as it is off, stock's main loop ends early, at `0x0800d388`,
and never gets to the routine that counts how long POWER is held (`0x0800c02c`). So holding it did nothing until it was let go, and then the screen came on. Nothing depends on that (**static**). `power-head`
calls that routine there as well (V1.145). No picture says goodbye then (V1.147), because the owner does not want the light to come on for it: stock's code tells the main unit, waits for its answer, and that is all.

**Dim After.** The same topic: Off, or after 15 s to 10 min without a touch the light goes down to 10 % within a second, which is as low as stock goes (`dim-head`). It is in the timer
interrupt behind stock's look at the knobs and keys, so it works on every page. A knob, a button, the microphone or a transmission brings the light back in the same half ms, before the
main loop has seen the key: the first touch does what it always does, and LOCK finds the step of brightness that was there. Practising with Break-In off does not count as a touch,
because the main unit does not tell the head of it. How much power it saves has not been measured.

**Low Batt Power.** System menu, topic System: Off, or 1 to 20 W. From the moment when the voltage turns red the main unit is told no more than that (`voltage-head`; the byte in the
frame is changed, not the setting). It ends when the voltage is white again, not at amber: a battery recovers a little when less is asked of it, and would go back and forth. As with the
colours, only receiving counts, so it never changes during a transmission. A window says it once, and POW shows both numbers, as in 20>5W. With "Battery" Off there is no red, and no limit.

**Power below 1 W** (V1.134). After 1 W come 0.5, 0.2 and 0.1 W: with POW, with "Power" on a knob, and in the menu under Transmit. There is no attenuator in it, so the
receiver is as it was. And 1 W is a real one now: stock adds 0.5 W to every setting, and its formula for the sensor is off at the low end, so its 1 W was about 1.4 to 1.6 W. The ARRL measured
1.4 W on theirs (QST, March 2020). The other settings are as before.

- Stock's byte for the power stays 1, and byte 3 of the head's frame says which one it is (`milliwatt.h`; stock's main unit goes by the checksum of a frame and never reads that byte). An older main
  unit would send 1 W, so with one of those the head stops at 1 W.
- The control of the power, stock's and ours, goes on as for 1 W, in all modes, and everything is made 3, 7 or 10 dB weaker after that (`clean-main`, `milliwatt.h` there).
- The sensor of the radio is of little use so far down: 103 steps of its converter for 0.5 W, 15 for 0.2 W, 3 for 0.1 W, with a noise of about one. But the amplifier is nearly
  linear there. So with every steady carrier of 0.4 to 6 W, in any mode, the main unit notes how much power a sample of a certain size makes on this band, and keeps that until the radio is switched off. Below 1 W it goes by that.
- **Emulated**, with the sensor as it was measured: after some CW at 5 W on the band, all three are within 5 %, or 9 % with a sensor that has shifted as by a change of temperature. On a band
  that has not been used since power-on, 0.1 W is 0.075 to 0.12 W from the second dit on, and for some ms of the first one up to 0.24 W. With speech there, peaks are up to 4 dB too strong at first.
- Stock's gain never went below -40 dB. With a good amplifier that is not little enough, so it is -60 dB now.
- TUNE sends 5 W and the SWR sweep 2 W, whatever is set. Keep that in mind with something behind the radio that only takes 0.1 W.
- There is no SWR below 1 W: what comes back is less than the sensor can see. The number and CW Focus leave it out.
- What only another receiver can tell: how far below the signal the leak of the oscillator, hum and noise are. They stay where they are when the signal gets weaker. The limit in the US is
  43 dB for what is outside the signal (47 CFR 97.307 (d)).
- The battery lasts hardly longer: the bias of the amplifier stays, and the ARRL measured 2.1 A at the lowest power.

**CW Focus.** System menu, topic CW: Off or On (V1.123, `cwview-head`). In CW and CWR the main screen is another one, the other modes keep stock's. Off is what a radio has after
flashing, and then every pixel is as in V1.122 (**emulated**).

- Left: tiles. BK, for Break-In, and RIT/XIT are always there. Below the line are five more out of 14: first what is easy to forget (amber: attenuator, AGC off, split, lock, a message that is
  sent again and again, a low battery, no license here), then what is on (green), then what has been on and is off again (dimmed), the latest first. A tile keeps its place while it is shown.
- Top: VFO, mode, speed, filter width and voltage, then the frequency. Next to it signal strength, or power and SWR, and below that RIT, XIT or the frequency where it sends with split.
- The thin line below the frequency shows how far the station is from the CW tone, up to 100 Hz to either side, and "TUNED" within 5 Hz. For that the head asks the main unit in every
  frame what CW Auto Tune asks once. The answer needs half a second after the dial has moved, so the head keeps the station as a frequency, and the mark goes along with the dial at once.
  Beyond 500 Hz, or 2.5 s after the last answer, it is empty.
- Middle: the waterfall, with the scope's 160 columns in 129; of two that fall together the stronger one is seen. The bar above is the passband, and dots mark its edges.
  69 rows are about 6 s, 49 with large text 4 s, and 73 without the decoder 6 s.
- Bottom: the decoded text, green or as "Text Color" says for what is received, amber for our own. "Decoder Style" (V1.148, the owner's idea) is Thin or Big. Thin is one line of 21 small letters that enter at the right,
  as on the usual screen, and the waterfall has 69 rows. Big is what there was until V1.147: two lines of 16 large letters, where a word that does not fit goes to the next line as a whole. A radio starts with Thin.
  The text is kept for both, so one can change over at any time and nothing is lost. The main unit only says of the last 7 characters whose they are, and stock clears our memory for every menu. So up to V1.147 older letters of
  our own were green after a menu. Now `0x200097f0` has whose the last 27 are, and the last four characters to find them again. A prosign that has moved out at the left in part is not shown any more, as on the usual screen.
- Right: the S-meter with the highest value lately, or power and beside it SWR.

**What has just been changed** is in the corner at the top right, in place of the signal strength (V1.137): the value large and its unit small, the name in green below it, and a bar that shows where it is
between its limits and begins in the middle for one that can be negative. That goes for all that stock has in small windows, for the volume, and for the filter, which has its two ends in Hz instead of a
bar. 0.75 s after the last change the signal strength is back. So nothing is in front of the waterfall while the span or the filter changes, and one sees what it does: the bar above the waterfall
and the dotted lines in it are the filter.

Up to V1.136 these were cards over the waterfall, and up to V1.135 a card stayed as long as stock's window: 15 s for all that the dial or the volume knob sets for so long (FUNC and LOCK, POW, KEY, RIT,
RF gain, what is on the volume knob), 1.5 s for the others. The owner found both in the way. The dial and the knob still are for that setting for 15 s after the last click, or until the dial is pressed. As
long as the dial does not tune, the frequency has no box around a digit, and RIT and XIT are green in their row while they are being set. From V1.136 to V1.139 the name of the setting stayed in green for
that time, too. The owner took it for a remnant.

The filter is there longer (V1.138): from the press of its knob on, before anything has been changed, until the knob is held or one goes on with something else, that is tunes, transmits or opens another
setting. The volume only covers it for its 0.75 s. Meanwhile the width in the line at the top blinks, half a second each. After that it is steady for as long as the knob is still for the filter.

**How long the filter knob is for the filter.** A press begins it. In stock, holding the knob ends it, but so does FUNC, and every small window that closes, also when it closes by itself 15 s after POW was
pressed (`0x0800d8f6` and a dozen more places). Nothing says so but the > that is missing at the icon, and the next click is for User define: the radio jumps by 100 kHz (**emulated**: 14.0615 to 14.2615 MHz
with two clicks). Since V1.138 only holding the knob ends it, on both screens. `filter-head` notes that at `0x20009814` and gives the knob back to the filter in the next pass of the main loop.
FUNC and holding the knob still opens the list for User define.

Cards are left for what one has to see: LOW BATT, a stuck key and TX LIMIT for 4 s or as long as they last, OUT OF BAND, a memory that is empty, COMM LOST, and the antenna tuner. That one says "TUNING", and then for 2.5 s
how it went: the SWR in green up to 2.0, else in amber, and MATCHED below it, or NO MATCH and the best that it could get, or NO POWER, in amber as well. Red is what has stopped the transmitter: STUCK and STOPPED.

In CW Focus nobody took the function from the volume knob when its 15 s were over, up to V1.135. The next small window, whatever it was, gave it back to the knob, and that changed the span instead of the
volume. The usual screen looks for that with every pass, and CW Focus does since V1.136.

**The usual screen** (`usual-head`, V1.139) has its details tidied for those who do not use CW Focus. Everything is where stock has it.

- TX, white on red, in the line at the top as long as the radio transmits. The signs of stock in that line are at columns 2 to 9 (PRE, ATT), 12 to 19 (NB), 22 to 29 (tuner), 33 to 38 (compressor),
  41 to 58 (SQL), 61 to 79 (VOX) and 83 to 112 (AGC), the voltage begins at 132, and ours for noise reduction is at 118 to 124. No place is left for one more, so TX has that of SQL, which is only there with
  squelch, and squelch is only about receiving. SQL is back with reception (`0x0800c4ea` draws it, byte `0x2d` of the settings is the level).
- The small windows have the value in large digits and the unit small, as in the corner of CW Focus, and a bar that shows where it is between its limits. Something like ON or OFF has no bar.
  After TUNE the SWR is large, below MATCHED.
- While the filter knob is for the filter, what it changes is black on light blue. Stock puts a > in front of it, which moves the text.
- The numbers on the scope have a black outline, one pixel wide, so that they can be read in front of a strong signal. No zeros in front: "-80 dBm" and "ALC 0", stock has "-080dBm" and "ALC:000". They end two pixels
  before the edge.
- RIT and XIT have the colours of the two dotted lines on the scope: light blue where the radio hears, amber where it sends.
- The VFO that is not in use is gray with its label, and white again with split, because then it is the one that sends (V1.160, `license-head`, which has all the colours of the digits). Amber was no choice for it: amber digits say
  that the license does not cover the frequency.
- The digit that the dial tunes has a box around it only while the dial tunes, as in CW Focus. With POWER or SPEED in the window it is gone (V1.160).
- The zero in front of a frequency below 10 MHz is grey, on both screens, so that 7.030 stands out and nothing moves (`license-head`).
- The voltage ends two pixels before the edge, and below 10 V it is "9.8V" instead of "09.8V".

The outlines cost 2 ms, and up to 3 ms with RIT and XIT, of the 85 ms from one frame to the next (**emulated**).

**One look for all of it** (V1.158). We looked at some 150 screens side by side, and what did not fit together was proposed to the owner with pictures. What is behind it:

- *Names.* Stock's small windows and its menus call the same thing by different names: SWR THR, INPUT, M/L/R, Ratio, VOX DLY, AVE, NB SW. `read_window()` in `cwview-head` reads what stock is about to show and
  gives it the menu's name, in capitals, for both screens (`patches/window.h`). MAN, L and R are STRAIGHT, PADDLE L and PADDLE R. The window has room for eight and a half small letters, so names with nine have a narrow
  space. Values that are too long for the large font have the small letters twice as high. Stock's library can enlarge a font (`XMag` and `YMag` in its header), but cuts it off after as many rows as the small one has, so
  `write_tall()` reads the bitmaps at `0x08022e58`.
- *CW Tone* has its unit and a bar now, from 300 to 1100 Hz as in the menu. Stock's knob stops at 500 Hz (`0x0800b6a2`), the menu does not.
- *Warnings.* Amber: LOW BATT, TX LIMIT while it counts down, OFF BAND, NO MATCH, NO POWER. Red: STUCK and STOPPED, which have ended a transmission. The same on both screens.
- *TX ERROR* has one cause: the microphone's key is down, and the frequency is outside of the bands of the region (`0x0800dd94` with the table at `0x20000290`). It never means that something is broken. So it says OFF BAND and NO TX
  in the small window, and CW Focus has a card OUT OF BAND. Stock wrote it across the scope, and four times black over it again, which left a hole in the picture.
- *NO MEMO* of the VM key was painted into CW Focus as well, over the waterfall. It is a card there. The usual screen kept stock's text until V1.159, red and blinking over the second VFO. Now it is a small window, MEMORY and EMPTY in amber.
- *A=B* only changes the other VFO, and CW Focus does not show that one, so nothing was to be seen. The corner says it for a moment.
- *Scales.* One row of segments is for the signal and for the power, with a scale above it and one below. The one that does not count is at 3/8 of its brightness, and the box and the numbers of the SWR go with the power. The power
  scale stays for 2 s after transmitting, as the number does, and that of the signal comes back after half a second: with Break-In both would flicker at every dit. The number is red above 3.0.
- *Easy to forget:* attenuator, AGC off, lock and split are amber on the usual screen, too. CW without Break-In was red in stock; that is for what stops the radio now, so it is amber.
- *Whose text it is.* The decoder line of the usual screen has our own letters in amber. `whose_text_is()` works it out from the reply of the main unit, as CW Focus does (see below), but it only has the last four characters of
  the frame before to compare. For that the head asks with every frame while the decoder is on in CW, not only in CW Focus.
- *Pages.* The editors for CW messages and for the callsign are one now (`edit()` in `keyer-head`, number 0 is the callsign), with the title, the count and the keys where the voice page has them. Stock's page for
  the callsign had one row of letters without marks, and the key transmitted while it was open. Now the paddle writes into it, in every mode. What is saved is as in stock, so its firmware finds the callsign.
- *The rest:* EXIT everywhere instead of QUIT. "Filter knob", "Volume knob" and "Hold MW" as titles of the lists, where stock's "User define 3" needed a table to look it up. "Power Beep" with Off, Tune and Dit dit, for "ON/OFF Beep" with
  Disable, Enable and dit dit. A free memory says EMPTY where stock has a tiny E. TX is white in Daylight, too: it was black on dark red.


How it works: `paint_view()` takes the place of stock's painter and compares everything with what is on the screen, so a pass without a new frame takes 0.3 ms and one with it 9 to 13 ms,
where stock needs 41 to 49 (**emulated**). Its memory is what stock's waterfall and scope have while they are shown. The pages where a memory is chosen print into stock's screen, so they get it back
for that time.

The line of text in the frame has the last 27 characters and not how many are new, so "EE EE" after "EE" could not be told from the same frame again. So an asked main unit now
counts them in its reply, five bits, and seven more say which of the latest are our own keying. A frame that is being sent must not change, or its checksum is wrong, so the
reply waits for the end of it. With a main unit from before V1.123 the text still runs, but repeated characters can be lost, and what is sent is only known by the transmitter.

**The false carrier after transmitting.** The stock DC filter (`0x08008d8c`) also runs while transmitting, on the microphone
input. Back on receive, what is left in it drains into the first samples, as a strong false signal at the receiver's centre: one
pitch from the dial in CW, whatever XIT is. Stock shows it for one picture; zoomed in, it stayed for up to 0.2 s, longer with AVE.
`zoom-main` now empties the filter, ignores received samples until 27 ms after stock's own 53 ms mute (`0x20003028`), and shows
the last picture from before the transmission until it has a whole buffer of new ones: about 0.11 s at 48 kHz, 0.26 s at the
narrowest spans.

**The line that was still there** (**radio**, 2027-01-01, local build `8eb7b1` of V2.2). When the main unit clicked back to receive, the owner saw a short signal about 500 Hz from the dial, on the G90's own scope: CW with a paddle,
Break-In on, BK Delay 100 ms, RX Delay 53 ms. With that the amplifier has been off for a while when the relay clicks, and no samples go out. What the scope shows at one pitch from the dial is where the receiver is tuned, so this looks like the jolt of
switching over, if it fades more slowly than the 80 ms that `zoom-main` leaves out. The tests always let it end with stock's mute. With a slow end (**emulated**, 1 % of full scale):

| It fades to 1/e in | 48 kHz | 16 kHz | 8 kHz | 3.2 kHz |
|---|---|---|---|---|
| 20 ms | nothing | nothing | nothing | nothing |
| 40 ms | nothing | 14 dB, for 20 ms | 18 dB, for 40 ms | 18 dB, for 40 ms |
| 80 ms | nothing | 19 dB, for 90 ms | 24 dB, for 150 ms | 27 dB, for 170 ms |

- To wait longer, as after the tuner's relays, would let the whole scope stand still after each over. Instead only the bins around the receiver's centre, 3 of them and 40 Hz to each side, keep what they had before the transmission, for 1 s. All the rest is
  live as early as before. A station in the strip that begins in this second shows when it is over. In a span that had no picture before, nothing is kept.
- With that nothing is left of a jolt of up to 3 % of full scale that fades in 100 ms, at every span and with VFO Scroll (`tests/scope/jolt_test.go`). On the radio the line is gone as well (**radio**, 2027-01-01, local build `6d88c9`, CW tone 500 and 800 Hz),
  which speaks for this cause. How strong and how slow the real jolt is, is not known. If a line comes back, it is a little
  further from the centre than the strip, or later than 1 s (`HIDE_HZ`, `DOUBTFUL`), or something else.

**How stock tunes.** From its code, and by running that against a model of the tuner (**emulated**). The network is 8 coils in series and 8 capacitors to ground, one relay each, and
a relay that puts the capacitors on the transmitter's or the antenna's side (K19B); a last one takes all of it out (**static**, schematics on the internet, without part values). TUNE sends 5 W
and calls `0x0800deb0`, which waits for 0.5 s and then has three parts:

1. `0x0800d4d4`: both sides, and 13 steps (0, 1, 2, 4, 8, 16, 32, 48, 64, 96, 128, 192, 255) of the coils times 13 of the capacitors, 338 settings, 5 ms each. It ends early below a reflection of 0.07.
2. `0x0800db1c`, unless that was good enough: climbs from the best one, with steps of 1 to 10.
3. `0x0800d664`: up to ten steps up and down with each bank. What looks better is measured again, three times at least (`0x0800d3f4`).

It never tries the antenna without the tuner, nor what it has saved for this 100 kHz. The reading is a mean of 5 ms with a smoothing behind it, and it looks 5 ms after the relays were told to
move, which can take them just as long, so it sees much of the setting before. The number it goes by is 100 times 1 + reflection, at most 200; the check at the end is for 400, so tuning never fails. Without an
antenna it reports success, too, and saves that over what was there. It also takes the voltages of the sensors as they come, and their own formula, P = V (7 V + 3.5), says that small
ones are too small: at 5 W a true 1.5 reads as 1.18, and at 20 W as 1.26. The SWR on the screen comes from the same numbers. What the sensors really do is below: a true 1.4 reads as 1.0.

**What the tuner is made of** (**radio**, from two logs of 2026-12-28: 506 readings from 80 to 10 m, with a dipole for 10 m that was too long). A model with the parts, their strays and the sensors shows the
same as the radio did, half of the readings within 0.006 and 0.017 in the mean square. Whichever tunes are left out, most of the parts stay within 10 %, and the largest coil within 20 %. Each log alone
predicts the other one within 0.02.

| | Smallest to largest |
|---|---|
| Coils, uH | 0.038, 0.067, 0.11, 0.16, 0.38, 0.78, 1.4, 3.1. The small ones are not twice the one before |
| Capacitors, pF | 11, 28, 51, 115, 205, 480, 940, 1730 |
| Always there | 0.08 uH in series, 33 pF with the capacitors, 49 pF at the transmitter. So with a perfect antenna, the empty tuner alone makes 1.3 on 20 m and 1.7 on 10 m |
| Relays | all done after 5 to 6 ms, 7 with bouncing. The sensor for what comes back then fades with 1.45 ms, so from a bad setting to a good one it takes 10 ms to see it |
| Power | there after 40 to 50 ms, too much at first, and then it creeps up for 0.3 s. The ratio of the two sensors is right long before |

**The sensors see nothing below an SWR of about 1.5** (**radio**, by calculation). Without power they show 3 to 4 steps of the converter, and with a match as well. Their diodes take 0.18 V before anything comes
out. So what stock calls 1.0, and V1.127 called 1.10, was between 1.1 and 1.5 there, and both searches stopped as soon as they were anywhere in that range. Stock's formula P = V (7 V + 3.5) is wrong
for this: the same setting had a smaller reflection with 2 W than with 5 W. V + 0.18 V fits both.

The sensor for what comes back also gets some of what goes out, 3 % at 14 MHz, and in inverse proportion to the frequency, so 13 % at 3.5 MHz. V1.128 had that from the higher bands only, with a weaker
rise, and the largest coil 0.6 uH too large. Both did not matter until 80 m, where a 10 m dipole is about 2 - 23j ohms: there it missed three times and gave up at an SWR of 12.

**How ours tunes** (`tuner-main`, `search.h`). Stock still does all around it: 5 W, the switching, and saving. Since V1.128 it goes like this:

1. A reading without the tuner's parts, one with what is saved for these 100 kHz, and four that tell a lot.
2. From these follow the antenna's resistance and reactance. For that, the best of all 131,072 settings is calculated.
3. It tries that one. If it reads as calculated, that is it: six readings in all, seven with a saved one. Else the antenna is worked out again with the new reading, up to seven times.
4. What is saved stays if the calculation finds nothing clearly better, and so does the tuner without any part if that is 1.2 or better.
5. If the readings do not fit to these parts, it calculates with others, and takes small steps from the best reading. With parts 2.5 times as large or small it still finds a match nearly always (**emulated**).
6. Above 1.6 stock's search has a go, too, and the better of the two counts. Not if there is nothing to tune (more than 24 left), nor if what was saved is as good already, nor if the calculation
   works out and says that no setting can be any better.

A result of more than 3 is "NO MATCH": the relays go back to where they were, and what is saved stays.

**What it says** (V1.137). For 2.5 s after TUNE a window has the result, on the usual screen MATCHED and "SWR 1.2", or TUNER and NO MATCH or NO POWER; CW Focus has more room for it. The sensors see nothing of
a match, so this is what the calculation says, within 0.1 of the real SWR (**emulated**, 12 antennas). It needs no new way between the units: after tuning, the main unit puts it for 3 s
into the byte of its frame that has the SWR anyway, or until something else is sent (`show_swr()` in `meter-main`). CAT gets it from there, too. With an older main unit there is only MATCHED or NO MATCH.

| 40 antennas, 160 to 10 m, SWR up to 12 (**emulated**, with a copy of that radio) | V1.129 |
|---|---|
| Time, half of them within | 0.14 s |
| Time, 95 % within | 0.14 s |
| Real SWR, half of them within | 1.04 |
| Real SWR, 90 % within | 1.11 |

That copy has the same numbers as the calculation, so it flatters. With the nine sets of numbers that come out when some of the tunes are left out, the real SWR is 1.04 to 1.10 for half of the antennas,
and at most 1.13 to 1.23 for nine out of ten. Without an antenna it gives up in less than 0.2 s. The real radio takes 0.03 to 0.05 s longer than the emulated one.

How good the copy is: with the antennas of the second log, V1.128 does the same in it as it did on the radio. It fails on 80 m in the same way, and ends at the same settings on 17 and 12 m. V1.129 matches all
eight at the first try, 80 m at 1.45, where 1.43 is the best that these parts can do.

TUNE on the head used to take 1.2 s at least, because stock waits for a second before it looks. `tuner-head` looks as soon as it has begun, so a usual tune takes about half a second in all, with stock's own pauses. With an older
main unit all is as in stock.

**How it was measured, and how to do that again.** V1.127 to V1.130 had a page "Tuner Test" and sent a log out of the main unit's COMM jack after each tune: every reading with its setting, and both sensors
every half ms. A small program worked out the parts and the sensors from that. All of it is gone since V1.131, because it had done its job. For a radio whose parts are others, build V1.130 from the
history, record tests on three or more bands, and put what `parts` prints into `patches/tuner-main/search.h`, `patches/sensors.h` and `internal/emu/antenna.go`.

**The SWR on the screen** (V1.130, `meter-main`, `patches/sensors.h`). Stock takes the plain ratio of the two sensors, without the 0.18 V that their diodes need, so it shows too little. All **emulated**, with
sensors as they were measured:

| Real SWR | 1.2 | 1.4 | 1.5 | 1.7 | 2.0 | 2.5 | 3.0 |
|---|---|---|---|---|---|---|---|
| Stock at 5 W | 1.0 | 1.0 | 1.0 | 1.1 | 1.3 | 1.8 | 2.2 |
| Stock at 20 W | 1.0 | 1.1 | 1.2 | 1.4 | 1.7 | 2.2 | 2.7 |
| Now at 5 W | 1.0 | 1.3 | 1.5 | 1.7 | 1.9 | 2.4 | 3.0 |
| Now at 20 W | 1.1 | 1.3 | 1.5 | 1.7 | 1.9 | 2.4 | 3.0 |

- Below that the sensor shows nothing, and the meter 1.0. A match after TUNE looks like that.
- The value is a mean of some 20 ms, and stays for half a second without power, so it can be read in CW, too. Stock's falls to 1.0 between the elements.
- Since V1.132 the usual screen has the number, too: "SWR 1.7" above the bar while the radio transmits and for 2 s after that (`meter-head`). Since V1.158 it is red above 3.0.
- "SWR Limit" warns at the real value now. Stock's protection of the transmitter still goes by stock's number (`0x2000d694`): nothing about it has changed.
- On 80 and 160 m the leak of the sensor adds or takes away up to 0.13 of the reflection, so 1.5 may be 1.2 to 2.0 there.

**SWR sweep** (V1.133, hold POW, or Transmit, "SWR Sweep"). It draws the SWR of the antenna over a whole band,
and does the same for all bands with a tile for each. It replaces stock's scanner on the same key, which sends 7 W around the dial's frequency, in a ham band or not,
and draws the byte of the old SWR meter.

- Nothing is sent until SWEEP is pressed. Then it sends 2 W: 64 frequencies in one band, 0.8 s on the air, or 16 in each band, 0.3 s each and 9 s for all ten
  (**emulated**). A key ends a round of all bands.
- It only sends inside the bands of stock's table for the region (`0x20000290`), 100 Hz from their ends, and with "License" set only where that class may send CW.
  On 60 m it only uses 5351.5 to 5366.5 kHz.
- Where the antenna is good the sensors see nothing (below 1.5 at 2 W). So each frequency is measured with four settings of the tuner. Each one is the match
  for another bad antenna, so at most one of them is blind at a time. The antenna itself follows from the four readings, by the same calculation as in the
  tuner's search. The curve is the antenna without the tuner, also when the tuner is in.
- With the parts of the owner's radio the curve is mostly within 1 % of the simulated antenna, and no point is more than 4 % off. With parts that are up to 8 % off, within 9 %
  (**emulated**). It also follows a loop that is only 12 kHz wide on 40 m.
- The page of a band (V1.142): the frequency and the SWR at the cursor are at the top, and the cursor begins where the SWR is best. The dial moves it from one measured frequency to the next, and does not
  tune. The strip below the curve is green where the SWR is up to 2. An amber triangle shows where the dial is tuned. The scale goes from 1 to 10, each row is 3.16 % more, and ">10" is all above.
- All bands: each tile has the best SWR of its band and the frequency in MHz, on green up to 2, on amber up to 3, else on red, and gray above 10. The dial moves the frame, and a press of it opens that band.
  Another press goes back to the tiles. PREV, NEXT and the other two knobs go from page to page. Only SWEEP sends. Up to V1.141 a press of any knob did, too.
- From V1.142 to V1.159 the usual screen came back with the color of the last tile between its parts, dark green or gray, because stock's `clear` (`0x0801720c`) fills the screen with the last background
  color of a text. Stock's own pages set black before they call it. `clear_screen` in `patches/draw.h` does that for all pages of Refit now.
- While it sends there is TX in red at the top. The strip fills from the left as far as the time says, because the main unit does not tell how far it is. Among the tiles the one of the band has an amber frame.
- "< too long" means that the SWR is above 2, best at the lower end of the band, and still falling there, "too short >" the same at the upper end. That is true for a dipole or a vertical; one with a tuner of its own in the feed line can fool it.
- The head asks with a word that stock uses for the letters of the Version page (settings word `0x48`, kind 4, which stock's main unit ignores), and the numbers
  come back in place of the scope's levels. For the time of a sweep the head puts the dial on the band, and back again after it.

**TUNE does not look at the band limits.** The owner wants it to stay so. Stock's TUNE transmits 5 W on any frequency (**static**: neither the head's routine at `0x0800cb50` nor the main unit asks for the permission in bit 17 of settings word
`0x24`). Ours is the same.

**The line when the tuner goes in or out.** It is not transmitted. A short press of TUNE only sends the relays new words: no transmit pin
and no sample for the transmitter changes, in stock and in ours (**emulated**). But the receiver keeps running, and a small DC step on I and Q
gives just the picture the owner saw: a narrow line where the receiver is tuned, on the dial or one pitch from it in CW. That the
relays cause such a step was only a guess, but with the change below the line is gone on the radio. The same relays move with the tuner in when the dial gets to another
100 kHz with a different tuning. `zoom-main` now watches the words. If one of the tuner's relays is to move while receiving, it starts stock's
53 ms mute, with all that `settle-main` does then, and the last picture stays for about 0.3 s, up to 0.45 s at the narrowest spans. In
the emulator nothing is left of a step of 0.1 % of full scale that takes 30 ms to fade. If the real one takes longer, `SETTLING_RELAYS` is the
number to raise. The relays of the band filter are left alone, and holding TUNE still transmits, as it must.

**Too loud or deaf after transmitting, and loud at power-on.** Both have the same cause. Switching over jolts the converter's input: a DC
step on I and Q that fades. Stock mutes the audio meanwhile, but the jolt upsets two things that remember it for longer:

- The I/Q correction takes I and Q for hopelessly unequal and mixes up to ten times I into Q. That comes before the AGC, the S-meter
  and the picture, so all of them show too much. The AGC cannot help on a quiet band, where its gain is at its limit anyway.
- The AGC turns the gain down for the jolt. In the slow setting it then stays down.

| Stock, **emulated** | 0.1 s after the sound is back | 0.5 s |
|---|---|---|
| Jolt of 5 % of full scale, mostly on Q, quiet band | 20 dB too loud | 20 dB too loud |
| 0.2 % on Q that takes 100 ms to fade, weak station | 13 dB too loud | 13 dB too loud |
| 5 % on I, slow AGC | 40 dB too quiet | 20 dB too quiet |
| Power-on, no station, 50 % on Q, settings 0.6 s late | 35 dB too loud | 36 dB too loud, 12 dB after 1 s |

At power-on the settings can also come too late: the half second of silence begins with the main loop, whether the head has sent anything
or not. The first tuning then happens with the sound on.

`settle-main` makes the I/Q estimate itself, without DC, not while muted, and with a limit to what a single loud block can do. It takes DC
out of the audio (not in AM and FM, which need the carrier), leaves out the 13 ms after transmitting that nobody hears, and makes the AGC
recover in 10 ms instead of up to 2 s until 0.13 s after the mute, so a weak station is heard at once after a strong one too. The S-meter
keeps its last reading for 93 ms. At power-on the silence starts when the settings are there, and then the sound fades in over 3 s.
With all the jolts tried the level is back within a few dB at once. What is not known is how the real jolt looks: how strong it is, and
how much of it is noise in the audio itself. That part no firmware can take out; it can only wait. The mute is still stock's 53 ms.

In AM the I/Q estimate is a little less exact than stock's, because its DC filter weakens the carrier too: with modulation like a voice the
mirror image is at about -40 dB, stock's at -47 dB (calculated with a model of both, not measured). A tone that is a multiple of 200 Hz
misleads both. A lower corner of the filter, 38 Hz instead of 300, was no better.

The same jolt comes from the relays when the band changes, where nothing is muted. Stock is then 13 dB too loud or more for over 0.3 s;
now it is not (**emulated**).

**Knobs.** On 2026-12-22 the owner's filter knob began to jump back and forth when turned one way, whatever it was setting; the volume
knob set the same things well. Both are read by the same code, which is stock's, so the fault is most likely in the knob: a worn or dirty
contact. A knob has two, A and B. Stock counts a click when A opens again, and takes the direction from B in that one ms. If B makes no
contact just then, a step forward becomes one back (**emulated**: with B failing half of the time, half of the steps forward).

`knob-head` leaves the counting to stock and decides the direction only. It looks at B for the whole time that A is closed, and relies on a
bad contact being open when it should be closed, not the other way round. A click counts if the knob went in on one side and came out on
the other. If B made no contact at all the click is lost, but does not go the wrong way.

| **Emulated**, 15 clicks a second, turned forward | Stock: wrong way | Ours: wrong way | Ours: lost |
|---|---|---|---|
| B fails 20 % of the time | 22 % | 0 | 0 |
| B fails 50 % | 50 % | 0 | 0 |
| B fails 80 % | 80 % | 0 | 7 to 14 % |
| B misses half of the clicks completely | 48 % | 0 | 48 % |
| B is dead | 100 % | 0 | 100 % |

Turned back, stock is always right with a bad B, because open means back. Ours loses about as many clicks as forward: without B there is
no telling.

Good knobs count as in stock, in the same ms: no difference in the 2,901 random turns, 55,000 clicks in all, that stock counted right, with
up to 70 clicks a second, chatter up to 2 ms and contacts that were not quite even. Where stock went wrong, at high speed, ours was never
further off. The one intended difference: going halfway into a click and back is no step now. Stock counts one, which on the main dial
adds up when it is rocked back and forth. With a bad contact, turning very fast (over 40 clicks a second) still gives some wrong steps.

**The hole one pitch from the dial.** In CW the receiver is tuned one pitch away from the dial, and there the stock DC filter
leaves a hole about 80 Hz wide. At 48 kHz it is lost in a 300 Hz pixel; zoomed in, it is 5 to 24 dB deep. The zoomed picture
divides the filter's known response out again, so noise is level across it and a station there shows at its true strength. A
signal within a few Hz of the exact spot stays invisible. The filter itself stays, so a DC offset still does not show.

**RIT.** Stock retunes the receiver by the RIT offset (settings word `0x54`, signed low half, Hz) and draws the spectrum around
the receiver, so stations slide and the passband stands still. Now the dial frequency keeps its pixel, stations stand still, and
the passband moves by the offset. At full span 500 Hz is under 2 pixels, so it only really shows when zoomed. No RIT while
transmitting, as in stock. AM and FM receive 100 Hz above the dial; the view now allows for that too. Flash both units.

**Transmit view.** Stock draws the transmitted CW carrier one pitch away from where the same station was received, because the
radio retunes by the pitch and the display does not allow for it. That is 2 pixels at 48 kHz, but the first zoom version magnified
it to 75 pixels at 1.5 kHz with a 700 Hz pitch. Now the carrier is on the dial's pixel at every span, and it is drawn at the full
zoom resolution. So the picture while transmitting is no longer identical to stock, even at 48 kHz.

**Transmit line.** Amber, at the frequency you would transmit on: the dial, or the other VFO with split on (no line if that is
outside the view). Neither RIT nor the filter moves it.

**CW messages.** The keys send them in CW and CWR; in LSB, USB, AM and FM the same keys have voice messages, see below. In the data modes only the editor opens.

| Keys | Effect |
|---|---|
| Hold MODE left, MODE right, BAND left, BAND right for a second | Send message 1, 2, 3, 4 |
| FUNC, then the same key | Edit that message |

Any touch of the paddle or key stops the message within 4 ms and leaves one dit of silence before the paddle takes over. Any
button stops it too, and does nothing else. So do changing mode, leaving the band, and losing the link to the head. Speed, dash
ratio, sidetone, hang time and Break-In are the radio's own settings. With Break-In off you only hear the sidetone, as with the paddle.

Editor: main dial = choose a character, press it = insert; filter knob or volume knob = move the cursor. A press of the filter knob inserts a space, one of
the volume knob goes to the end, and from there to the start (V1.155; before, the clicks of the volume knob changed the volume when the editor was closed). The keys
under the screen are SAVE, -REP, DEL, REP+ and QUIT. REP sets the pause before the message repeats, 0.5 to 30 s, or no repeat. 75
characters per message. While the editor is open the paddle or key writes too: it only makes sidetone, never transmits, and what
is sent goes in at the cursor. It is stored as text, so it plays back at the speed that is set. With a straight key, set the speed
roughly to your own first. `=` is BT, `+` AR, `(` KN and `>` SK. The texts travel to the main unit in the frames it gets anyway
(`patches/keyer.h`).

The main unit sends a space before a letter if the key has rested for 5 dits. Whoever goes back to mend a letter has rested, so until V1.154 a call that was mended slowly became `KF 1 BER`.
Since V1.155 the head leaves the space out in front of another letter, at the beginning, behind a space, after a change by hand (DEL, a character from the dial, a space from the filter knob), and after the cursor has been moved to a place inside
the text. After that the spaces come as before. At the end of the text a new word gets its space, also after the cursor has been moved there.

**Stock filter.** Stock has two filters of one fixed width (2700 Hz in SSB, 500 Hz in CW) in a row. The knob moves one of them and a press selects the
other. What is heard is where both overlap, as with the twin passband tuning of other radios (**emulated**).

**Simple filter.** Press the filter knob to swap between width (`W500`) and centre (`C700`, in audio Hz). Width moves in 50 Hz
steps up to 1 kHz, then 100 Hz. Centre moves in 50 Hz steps. The centre stops when the passband reaches the edge of the range. A
growing width pushes the centre along instead, and it goes back when there is room again. Limits: in CW from 50 Hz audio (or 700
Hz below the tone) to 700 Hz above the tone, in SSB and digital 50 to 4600 Hz audio. AM and FM have width only, never wider than
stock. Either "reset BPF" key resets the filter. Stock mode is unchanged. Changing Simple to Stock puts back any window that is
not the stock width, and so does flashing stock firmware.

**Edges.** The third filter mode: the knob sets the low end (`L300`), and after a press the high end (`H2700`), each without moving the other. While it
sets neither, the box shows both: `300-2700`. In CW they are what you hear, tone included, and follow the tone. Steps of 50 Hz, or 100 Hz above
1 kHz as long as the passband is wider than that. The limits are those of Simple, and the ends stay 50 Hz apart. AM and FM have a width, as in
Simple. The passband is the same thing in both modes, so changing between them keeps it; only Stock puts its own windows back. A head with V1.94 or
older makes Stock of Edges.

For a day a moving centre squeezed the width at the edge, which the owner did not like. The first version refused any step that
ended outside the range. Lowering the CW tone could leave the filter outside it, and then every step was refused until the next
power-on put the stock filter back. Now a step always ends inside, and the filter follows the tone.

The lower limit is physical: a station further below the dial than the CW tone would be at a negative audio frequency. The icon
shows 700 Hz to either side, so the filter reaches the right end at every tone, but the left end only with a tone of 700 Hz or
more. A wide filter meets the limit sooner.

**CW tone.** 300 Hz is the lowest at which the normal 500 Hz filter still fits above the 50 Hz where the radio's audio begins.

**Test tone.** Every step of the CW volume or the CW tone sounds the CW tone for 0.1 s (`tone-main`). Stock always plays 523 Hz, a C, from a
list of tunes that also has those for power-on and off, and nothing for a new CW tone. It is as loud as the sidetone: the same oscillator
and amplifier. While the knob turns on, the tone goes on and follows it; stock starts it again for every step, which clicks. There is no
test tone while you are sending. In stock its end switched the sidetone off until the next dit or dah (all **emulated**).

**CW Volume.** Stock's setting goes from 1, -5 dB of the sidetone's amplifier, to 15, +23 dB, in steps of 2 dB. The owner found 1 "still pretty loud for inside use".
A first version of V1.115 had 34 steps of 1.5 dB with numbers from 0 to 34, "a weird range", and its lowest steps could hardly be heard. Now it is percent of stock's loudest:

| Now | 5 % | 10 % | 14 % | 25 % | 50 % | 100 % |
|---|---|---|---|---|---|---|
| Stock's | | | 1 | 5 | 10, the default | 15 |
| Amplifier | -20 dB | -9.5 dB | -5 dB | 3 dB | 13 dB | 23 dB |

- A percent is what the ear makes of it, by the usual rule that 10 dB less sound half as loud. Stock's default is 10 dB below its loudest, so it is 50 %.
- The steps are 1 % up to 10, 2 % up to 20 and then 5 %: 27 of them, and Off. So a click changes the sound by 0.5 to 3 dB everywhere; from 10 % to 5 % in one it would be 10 dB.
- 5 % is 15 dB below stock's quietest: the voltage at the speaker is less than a fifth.
- What was set before the update stays exactly as loud, and the menu shows the nearest percent. A factory reset sets 50 %, which is stock's 10.
- The percents are for KEY after FUNC, for both knobs and for the menu. The test tone, the beeps and the message that is sent by voice follow them, as they did.
- Below 14 % the amplifier stays at -5 dB and the main unit scales the sidetone, by the factor that stock leaves alone. It takes 16 ms for 1.5 dB, so the tone does not
  click while the knob turns.
- Stock's four bits still hold one of its settings, and bits 20 to 23 of settings word `0x50` the rest (`patches/cwvolume.h`). Neither unit's stock firmware uses them, but its factory
  reset keeps them; ours clears them. An older main unit makes the next step of stock's, so 5 to 14 % all sound like stock's 1.

All of this is **emulated**, from the knob to the samples and the amplifier's register.

**Sidetone.** Stock's sounded a bit harsh to the owner. As the converter gets it, it is a clean sine: its harmonics are 94 dB down, and it is far from
clipping. But it goes up and down in a straight line, and the corners of that line are heard as a click with each dit. `sidetone-main` makes the tone
anew from stock's switch and pitch. "Sidetone" in the topic CW of the system menu has three sounds:

| | Rise and fall | Clicks 150 to 1000 Hz from the tone | Further away |
|---|---|---|---|
| Stock | straight, 5 and 5 ms | -38 dB | -70 dB |
| Soft, the default | curve 3p² - 2p³, 8 and 12 ms | -47 dB | -92 dB |
| Warm | the same, with the 2nd harmonic at -20 dB and the 3rd at -30 dB | -47 dB | -78 dB |

- Emulated, dits at 600 Hz. "Stock" is the same as stock's to within 1 %. What is received and what is transmitted does not change by a bit.
- Halfway up is 1.5 ms later than in stock and halfway down 3.5 ms later, so an element sounds 2 ms longer. Nothing cuts the end off, whatever
  Break-In and the hang time are.
- A pure sine has no harmonics to take away. Warm adds two, as an amplifier with valves does; it is a matter of taste, and of the speaker. What the
  radio's own amplifier and speaker add has not been measured. A lower CW tone and the CW volume matter as much.
- Each new choice plays R in Morse code at the CW tone, but not while the oscillator is in use or the radio transmits.
- The choice is in bits 4 and 5 of the battery's byte, and goes to the main unit in bits 24 and 25 of the zoom word while no message plays and the
  editor is closed. A head with V1.95 or older takes the battery for LiFePO4 if Warm or Stock was saved, until it is chosen again.

**Digital NR.** System menu, topic Noise: Off, Low, Medium or High (`noise-main`). Every 47 Hz of the audio get their own volume, 94 times a second, the lower, the less they
stand out from the noise there. Or choose "Digital NR" for one of the buttons that do something when held (FUNC, then hold it): holding it switches, and while
the popup still shows how much, a press sets the next one. "N" at the top, beside the AGC, says that it is at work. Off is stock to the last bit.

| **Emulated** | Noise | Speech | CW, 5 dB above the noise in 500 Hz |
|---|---|---|---|
| Low | -7 dB | within 1 dB | within 2 dB |
| Medium | -11 dB | within 1.5 dB | within 3 dB |
| High | -17 dB | within 2.5 dB | within 2.5 dB, but only 10 dB above the noise |

- It evens out the noise around a signal. It does not find signals that one could not hear before, and the weakest get weaker with it: CW as loud as the noise in 500 Hz loses
  4 dB at Medium. For those switch it off, or take the peak filter, which goes well with it.
- All modes but the data modes, whose decoders want the noise as it is; there the popup says "DATA:OFF". The CW decoder, CW Auto Tune and the S-meter do not notice it.
- It learns what is noise in the pauses, a tenth of a second after another band, mode, filter or preamplifier. Transmitting does not disturb it. If the noise itself
  gets much louder (20 dB), it takes 3 s.
- It listens ahead of the AGC and works behind it. The other way round, the AGC would turn up what is left of the noise again.
- One hears everything 18 ms later than without, so after one's own keying the band comes back 18 ms later, too. The sidetone is not delayed.

**Auto Notch.** The same page: Off or On, or a held button. Only in SSB. Whistles, such as someone tuning up or the carrier of a broadcast station, are gone after 0.3 to 0.4 s, up to three
at a time, and as they are taken out ahead of the AGC, the voice is as loud again as without them (**emulated**: loud ones by 35 dB and more). A whistle is a tone
whose phase goes on evenly for a quarter of a second; voices did not pass for one, high or low. It follows a tone that drifts, and lets go 0.4 s after
it stops. The sign is a small notch. The notch filter by hand is another one: it works in CW, too, and both can be on.

They share one transform of 256 points at 12 kHz, 12 to 13 steps of work that take one block each, so that no block gets long. Estimated for 180 MHz, which is what the start-up
code sets (**static**), and without waiting for the flash: the audio interrupt takes 54 % of the time in stock, 60 % with our other patches, 67 % with noise reduction (73 % in the longest block),
and 76 % (82 %) with the blanker, the notch, the peak filter and the smallest span on top. That is the least room there has been so far. If the sound crackles
or the picture gets slow on the radio, this is the first suspect. V1.150 made our part cheaper without changing a bit of the sound: 57.2 instead of 59.7 % with everything off, and 74.3 instead of 76.8 % in the longest block of
CW with all that can be on (counted with the same table as before; stock is at 53.8). Three quarters of the time are stock's own filters, which are ARM's library and as fast as they get.

**Voice messages.** Four, of up to 15 s each, in LSB, USB, AM and FM, with the keys of the CW messages: hold MODE or BAND to send one, FUNC and then the same key for its page.

| On the page | |
|---|---|
| PTT | Records while the microphone's key is held, from 0.1 to 0.2 s after it goes down. The last 0.14 s are cut off here, too, which is about as long as the main unit takes to hear of the release. It works while listening, too. Nothing is transmitted while the page is open, and the page only closes once the key is up |
| REC | The same without holding anything: starts recording 0.3 s later. Any key stops it, and the last 0.14 s are cut off, so the keys are not heard. The meter shows the microphone in steps of 3 dB from -45, also before |
| PLAY | Out of the loudspeaker, with the volume as it is: as loud as a station if the recording is strong enough for full power, else as much quieter as the transmitter will be. Any key stops it |
| SAVE | Only now it is kept, and an older one overwritten. Takes 1 to 2 s |
| DEL | Drops what is not saved; else it asks, and a second press erases the message |
| Dial | The pause before it repeats, 0.5 to 30 s, or no repeat. SAVE keeps this, too |

- While sending, the microphone's key, the key input or paddle and any button stop it, as do changing mode, leaving the band and losing the link. The microphone's key goes
  straight on to live speech, without a gap (`keyer-head` reports it and `voice-main` sees to bit 30 of the reply; stock would do neither). During the pause of a repeat VOX does so, too. While the message is on the air, VOX is deaf, or it would hear the
  loudspeaker. The live microphone is never on the air before the message, or in the moment after it until the transmitter is off.
- PTT in the accessory socket cannot stop a message that is on the air, because the radio pulls the same wire down itself then. It counts as soon as the message is over, and in the pause before a repeat:
  then the repeats end and one is live. Up to V2.0 `voice-main` read that pin all the time. At the first press the transmitter came on, the radio's own PTT ended the message after 3 ms, before any of it was
  sent, and the live microphone was on the air instead. That lasted as long as PTT was down, and the radio held it down itself: until TX Limit, or until one left the band or opened the page of a message.
  At the next press PTT was down already and did not count, so the message came, and then the transmitter stayed on again. The owner found it on the radio (2026-12-31), and with that wire in the emulator all of it
  comes out the same. Now it goes by bit 2 of `0x2000bca4`, which is what stock has made of the pin. Live speech after a message also ends when the link to the head is lost.
- The recording takes the place of the microphone at the first step of stock's code. So everything after that is as when one speaks: filter, compressor, Clean TX, power. **Emulated**, the same words live
  and as a message: within 2 dB in every 500 Hz, in all four modes, and the loudness over time within 1.5 dB. One hears the message at the level of the sidetone, with the CW volume.
- 8 kHz and 4 bits a sample (IMA ADPCM), 0 to 3.3 kHz. The microphone gain is part of the recording.
- Full power at 20 W takes peaks of 0.14 of full scale from the microphone, about where the meter turns amber; with 0.03 it is 1.5 W (**emulated**, with a model of the amplifier). Up to V1.103 PLAY
  made every recording equally loud, 17 dB above a station, so one could not hear that it was too quiet.
- While the page is open nothing can transmit: the head tells the main unit that it is outside the bands. The receiver is silent while one records or listens.
- A message goes to the RAM first, and into the flash with SAVE. During an erase the processor stands still, and with it the picture; the converter would play its last block over and over, so the
  loudspeaker is made silent before. Each message has a sector for itself, far behind the firmware. It counts only when all of it has been written and read back.
  If something else is in that place, the page says "IN USE", and nothing is erased unless one presses DEL twice. If the chip is not the one we expect, it says "FAILED".
- The pauses are in a spare byte of the head's store of CW messages. Editing one does not touch the other.
- Flashing the main unit erases all four messages (**radio**, 2027-01-01, from 2.2 to 2.2), because its bootloader erases everything but itself, see "Images". Flashing the head does not touch them. The page of the
  flasher can save them before and restore them after, see "The COMM jack".
- Up to V2.1 a message was not saved if the page closed in the same moment as SAVE was pressed, because the command that came next took its place (**emulated**).
- Up to the first builds of V2.2 SAVE could lock the radio, see "The radio that stood still at ONE MOMENT".
- The protocol is in `patches/voice.h`. A head with V1.103 says "OLD MAIN" with an older main unit; nothing is sent then.
- The audio interrupt takes 53 % of the time while sending a message, 47 % with live speech; 65 % when listening, and up to 82 % with all of the filters on, no more than the most so far (estimated, as below).

**The radio that stood still at ONE MOMENT** (**radio**, 2027-01-01, once in many, with 2.2 or an earlier version). After SAVE the page said "ONE MOMENT" and stayed there. No key did anything, not even POWER, and only
pulling the DC cable helped. There are two halves:

- The head, certain (**emulated**, the same picture). It keeps the last frame from the main unit, and the page took it for a new one. So when the main unit fell silent after "I write", the page believed that for ever. The
  time limit of 9 s was there, but never ran. In that state the page ignored every key. And stock only looks at POWER in the main loop, which waits while a page of ours is open. Now only a new frame counts, EXIT always
  works, and POWER does, also in the editor of the CW messages.
- Why the main unit fell silent, **not known**. It could not be seen in the emulator, whose flash is never busy. What speaks for the writing itself: our program ran in the flash while that took up to 15,000 words, one at a time.
  So did the interrupts, one of which looked into the same sector a thousand times a second. The data cache was on, and the wait for the flash had no end. Radios with EdgeTX, some with the same STM32F429, stood still for good
  in about one of 30 updates while they wrote their flash, and [got interrupts off, the data cache off and a wait with an end](https://github.com/EdgeTX/edgetx/pull/7415); nobody there has seen the cause itself, either.
  ST's errata have a fault of the data cache in such moments, though only for chips with two banks.

`voice-main` does the same now, and a little more: the piece that waits is in RAM, so nothing at all reads the flash while it is busy. The benches watch that for every word. The radio stands still for as long as before or less. If the flash
should stay busy for 4 s, the unit starts again. So it does after a fault of the processor (`fault-main`, `fault-head`), where stock has an endless loop: with the transmitter on, that would be on until somebody pulls the cable.

**The radio that did not go off all the way** (**radio**, 2027-01-01, local build `c8d8a0` of V2.2). After POWER was held, one still heard the radio, and the microphone was lit. The likely cause is the restart after a fault, which was new in
that build. Stock's main unit cuts the supply (PB8, `0x0800c4c6`) and then goes on in a loop (`0x0800c4cc`) while the voltage falls (**static**). When the voltage is too low for the processor, it fails. Stock stands still then, but `fault-main`
started the unit again, and the first thing that it does is to switch PB8 on (`0x0800b360`). The head had too little voltage as well, and may have stood still. Now `fault-main` looks at PB8 first and does nothing if the supply is cut
(**emulated**: a fault before and after the cut, with stock's own code for the pin). With that the radio goes off as it should (**radio**, 2027-01-01, local build `8eb7b1`: "works nicely"), which speaks for this cause. The fault itself has not been seen: the emulator has no voltage.

**Break-in.** From the end of the last element until one hears the band again, with Break-In on (**emulated**, with 5 ms for a pass of the main loop):

| | Stock, QSK Time 0 | V1.119, BK Delay 50 ms | 0 ms | 0 ms and RX Delay 30 ms | 0 ms and RX Delay 20 ms |
|---|---|---|---|---|---|
| Paddle, 20 WPM | 175 ms | 175 ms | 132 ms | 108 ms | 98 ms |
| Paddle, 30 WPM | 155 ms | 155 ms | 112 ms | 88 ms | 78 ms |
| Straight key, 20 WPM | 116 ms | 116 ms | 86 ms | 62 ms | 52 ms |

- In stock 60 ms of the 175 are the gap that belongs to the last element. The next 50 are a hang time that stock puts in place of 0 (`0x0800e04a`), so its 0 ms is really 50, less
  than the 100 ms of the next step. Then stock switches off, and waits 9 ms for the relay and the amplifier (`0x0800c306`, a call of `0x0800dfac(10)`, which goes round nine times). Then
  the receiver stays muted for 80 blocks, 53 ms, as after every change-over. Up to V1.118 these notes left out the 9 ms.
- Between letters there are 180 ms at 20 WPM and 120 ms at 30. So in stock one hears something between words, hardly anything between letters, and nothing between dits.
- The antenna relay is K5B, a HRB1-S-DC12V, driven from PD0 (**static**, from the schematics on the internet). Its maker allows it 5 ms each way. Stock waits
  on the way to receive, but on the way to transmit it does not: PD0 goes on at `0x0800bfdc`, and the first element is under way before the relay has closed. The end of that
  element does not move, so it is shorter than the others by the time that the main loop needs to notice it.

V1.119 (`qsk.h`, `keyer-main`, `settle-main`, `qsk-head`):

- BK Delay has a real 0 besides the 50 ms, which are called so now. It is one more bit; the byte in stock's settings is 0 for both. The transmitter still stays on until the last
  edge has gone out, 8 ms.
- RX Delay in the topic CW is the mute after CW: 20, 25, 30, 35, 40, 45 or 53 ms, which is stock's and what a radio has that never saved it. Other modes keep 53 ms, and so does
  the change to transmit.
- What was made for those 53 ms does not know about it: the S-meter, the scope and the estimate for I and Q leave out the first 53 ms as before, and are the same to the bit. Only the
  sound comes earlier. The jolt of switching over is still going on then, so what removes slow changes from the audio works from the first moment, from 250 Hz
  down to 38 Hz as the jolt fades, and the sound comes up in 5 ms. Without that a jolt as large as those of `tests/receiver/settle_test.go` was heard as a thump of 33 dB above the noise; with
  it there is nothing above the noise (**emulated**; what the radio's own jolt is like is not known).
- The key goes to the transmitter through a delay line in `keyer-main`. It opens when the relay has had 7 ticks of the 1071 Hz timer. From then on all of the
  keying is as much later as the first element had to be, so every element and gap has the length that the keyer gave it. The sidetone is not delayed. With 5 ms for a pass
  of the main loop the first dit goes out 12 ms after the press instead of 6. This is so with all choices of BK Delay.
- With a straight key below 24 WPM, and with BK Delay 0 at any speed, each element is a transmission of its own. The main loop is not equally quick each time, so the delay only
  gets longer within a word, never shorter, until there has been no transmission for 0.3 s.
- A CW message stays on the air between its dits, as with a paddle. Before, with BK Delay 0 ms and below 24 WPM, the transmitter went off in each gap.

**The order of switching back.** Going back to receive, stock tunes the radio to where the receiver listens, and only then switches off the amplifier and the antenna relay (**static**, and **emulated** with stock beside ours). Tuning takes about 1 ms
and the relay up to 5 ms more. So for a moment the transmitter can be on the air in another place:

| | Where it goes | Is the amplifier still on? |
|---|---|---|
| CW | one pitch below the dial, and above it in CWR | In stock only with a straight key: the audio interrupt switches it off 68 ms after the last element, and the hang time is mostly longer. With our BK Delay 0 ms it is on with a paddle, too, at 20 and 30 WPM, but not at 10 |
| SSB | the same frequency | yes, with what is said at that moment |
| AM, FM | 100 Hz above the dial | yes, with the full carrier |
| FM with FM Shift | from 100 kHz below the dial up to the dial, where the repeater transmits | yes, with the full carrier |

- In CW no samples are sent any more then, so it can only be what the mixer lets through of its own frequency. How strong that is in the radio is not known. In the emulator it is nothing.
- `relay-main` switches the amplifier and the relay off first, waits until the relay has opened (6 ms), and then lets stock tune. The time comes out of stock's wait after it, so the radio receives at the same moment as before, within 0.7 ms.
  A tune-up has its own way back, with the same fix. `tests/transmitter/back_test.go` has all of it beside stock.
- Nobody has noticed it on the air. It was found while looking for the line on the scope, see "The line that was still there". With the new order "everything seems fine" on the owner's radio (**radio**, 2027-01-01, 2.2). Nobody has listened with another receiver.
- Not changed: in SSB, AM and FM the amplifier still goes off at once, without a fade, as in stock.

**The name.** Stock calls the switch QSK and the hang time QSK Time. To everyone else QSK is full break-in, where one hears the band between one's own dits, and the switch is called break-in:
BK-IN at Yaesu, where the manual of the FT-991A also has one switch it off to practise, BKIN and F-BKIN at Icom, and Kenwood's delay goes from 50 to 1000 ms, or FBK (**reported**, manuals). So since
V1.126 they are Break-In and BK Delay here, in the menu, in stock's windows for the KEY button, for the held buttons and in CW Focus. The help has the word QSK in it, for those who look for it.

**With PTT held** the key sends on stock, whether Break-In is on or off, and the transmitter stays on between the elements (**emulated**). From V1.119 to V1.125 nothing went out while the
microphone's key was held; with PTT at the ACC socket it did. The delay line waits until the radio transmits, and asked bit 30 of the frame to the head, which stock leaves alone for the microphone's
key. A test had set that bit by hand. Now it asks `0x2000bcb0`, which the main loop sets for everyone, and `tests/stuck/ptt_test.go` lets the main loop do it, beside stock.

**The first dits.** Stock's power control starts 40 dB down (since V1.134 it can go down to 60) after power-on, after a new power setting or mode, and after TUNE, and climbs while there is power. At 20 W and
20 WPM the dits then have 1.7, 6.2, 11.6, 15.5, 17.4, 18.7, 19.5 and 20.1 W (**emulated**, with a simple model of the amplifier; one with less gain takes longer). After that it keeps its gain, also
through long pauses, so it is only the first word after such a change. In SSB Clean TX starts from a good guess instead (V1.97).

From V1.118 on `clean-main` does it for CW, too (`carrier.h`), with Clean TX on or off:

- The gain that a band needed is remembered, for each of the ten bands as stock divides them for its filters, until the radio is switched off. The next start is 1 dB below it,
  and 4 ms after the edge, when the power is known, the rest is added: full power 12 to 18 ms after the press instead of in the eighth dit.
- On a band that has not been used since power-on it measures in the first dit: up in steps of 6 dB until the sensor shows 0.5 W, then all the way but 1 dB, at 2 dB in
  a block. That takes 20 to 36 ms, depending on how much gain the amplifier has (**emulated** with 700 to 12,000 W for full scale).
- After that it is all stock's control again, and in a word of its own nothing is different. Stock also takes back what is too much, a bad match and a low supply, as before:
  with the antenna gone after a good start there is no more power than from stock (**emulated**).
- With an amplifier that cannot give what is set, stock's gain goes on up to its end. The next start is where more gain began to be no use.
- Stock keeps the gain when one changes the band. Now a band that is known gets its own.
- TUNE sends its carrier in AM at 5 W, so nothing of this is in it.
- The dit in which the power comes up is 73 dB down from 1 to 2 kHz beside the carrier, the others 92, stock's 58.

**Side jack.** Can the jack on the head that is used for CAT and for flashing take a key as well? From the schematics on the internet (board 2.0.6; **static**):

- Its two contacts go to PC10 (USART3 sends) and PC11 (it receives), each through 100 ohms and 1 uH, with 1 nF and a protection diode to ground, and no level converter. The key
  jack on the back of the main unit has the same circuit, to PD8 and PD9 there. So a key can be read, if the two pins are inputs with a pull-up. Stock has a function that
  makes them that (`0x0801315c(1)`) and never uses it; at start-up it calls it with 0, for the CAT port. Which pin is the tip and which the ring is told differently in different places.
- While the port is a port, PC10 is an output and mostly high. A key that is held then, or a plug with two contacts only, shorts it through the 100 ohms, about 30 mA. So a key
  belongs in the jack only when the radio knows about it.
- V1.120 had a page for trying it. On the owner's radio (2026-12-27) both contacts were detected. The left paddle closes Contact 2, PC11, and the right one Contact 1, PC10.
  Its count rose by one for a slow press, and by more when the paddle was slapped: contacts that bounce.

Since V1.121 a key there sends (`sidejack.h` for the two units, `jack-head`, `keyer-main`; **radio**: "the side jack keyer works perfectly", 2026-12-27; the numbers here are **emulated**, with both units and stock's own code for the link):

- Side Jack in the menu, CW: CAT (stock, and the default), Paddle or Straight. With a key the pins are inputs and the serial port does not listen, so CAT is off. They
  become the port again only after both contacts have been open for 50 ms.
- The cable for flashing is in the same jack when the head starts again. Up to the first build of 2.0, a contact counted as soon as it had been open for 20 ms, and a cable whose line is high looks open. If the line then went
  low, the transmitter was on about 10 ms later and stayed on (**emulated**), until Stuck Key ended it. Nobody has seen that on a radio. It was found while looking for the red TX after flashing, which has another cause: see
  "Stuck key".
- So since 2.0 the head tests for a cable: it pulls contact 2 (PC11, where a cable sends) down for half a ms instead of up. A key only lets go of the line, and it goes down. The chip in a cable holds it up. Then neither contact
  counts until the line has been good for a whole second, because a chip without a supply lives on what our pull-up gives, and its line may go up and down by itself. That is also so at power-on, where the start-up screen
  takes longer, and when a key takes the place of a cable. There is a test every 7.5 ms until the contacts count, and after that only when nobody has keyed for 0.3 s. 1 nF and the 30 to 50 kOhm of the processor take 50 us
  for that (**static**). If a board had a resistor that pulls this line up, the radio would take it for a cable, and a key there would be dead.
- Not covered: a cable without a supply that is plugged in where a key has just worked. Its line is low from the beginning, as with a key that is held down. Stuck Key ends that.
- The settings' frames come every 28 ms, too seldom for a key. So the head sends 8 bytes of its own between two frames when a contact changes, and again every 20 ms while
  one is closed. They have the last 14 ms of both contacts. The main unit rebuilds the keying from that and delays all of a word by the same time. An element keeps its length
  within 1.5 ms.
- A frame that has begun is in the way for 8 ms. While somebody keys, frames wait for the moment after a change, for 0.2 s at most.
- Compared with the back, an element comes 3 ms later. If a frame is in the way of the first one after a pause, that word is up to 11 ms later.
- PC10 is what PD8 is on the back, and PC11 is PD9. So the same paddle sends the same in both jacks, and Key Type turns both round. If Key Type is a straight key and the side
  jack a paddle, the last kind of paddle counts, or Paddle R if there was none.
- Straight looks at Contact 2 only. A mono plug then works, although its sleeve closes Contact 1 all the time.
- Both jacks work at the same time. Two paddles are like one, and two straight keys, too. With a paddle in one and a straight key in the other, whichever is used first keeps
  the keyer until it rests. A key in either jack stops a CW message or a voice message, and the editor for CW messages hears both.
- Key Debounce is for both. A contact that is closed at power-on does not count until it has been open for 20 ms, and for a second since 2.0 if it is Contact 2. Contact 1 needs Contact 2 to be open at that time.
- Without a message for 110 ms the main unit takes the key for open, so a cable that is pulled out of the head does not leave the transmitter on.
- The head sends these messages only to a main unit with V1.121 or later. An older one would lose frames.
- Stock's receiver starts anew when nothing has come for 10 ms, and that could swallow a message. While there is a key at the side it stays ready.
- V1.120 to V1.130 had a page "Jack Test" that counted presses and bounces.

**Stuck key.** Stock transmits for as long as anything asks it to: a paddle under a book, a microphone between two cushions, a computer that has crashed with PTT on.
Other makers have two remedies. K1EL's keyers stop after 128 dits or dahs in a row (**reported**, K45 manual), and most radios limit the length of a transmission: Kenwood's TM-281 to 3, 5
or 10 minutes, 10 by default and never off, Yaesu's FT-450 to 1 to 20 minutes or not at all (**reported**, manuals). Since V1.125 the G90 has both (`stuck-main`, `stuck-head`, `patches/stuck.h`; all of it **emulated**):

- "Stuck Key" (topic CW): Off, 5, 10, 20, 30 or 60 s, 10 at first. It is for the paddles and the straight key in both jacks. A contact that has been closed for that long without a
  break is ignored until it has been open for 11 ms, so a bounce is no release. Each of the four contacts counts alone: the other jack goes on, and so do the CW messages. Counting dits as K1EL does would leave
  out the straight key. Sending is never taken for it, because every gap starts the count again; tested with 5 to 60 WPM and the 5 s limit. The sidetone stops too, also with Break-In off,
  so one can try it without transmitting. Whoever holds the key down to tune an amplifier needs a longer time, or lets go once.
- A contact that has been closed since power-on is ignored from the start, before the head has said anything. For the side jack that begins when the head has told about it: until then it only looks
  open. The microphone's key is treated the same way, by the head. A mono plug in a jack for a paddle, which holds one side down, is found like this, and the other side works.
- "TX Limit" (topic Transmit): Off, 1, 2, 3, 5, 10, 15, 20 or 30 min, 10 at first. It is for all that is not the keyer: the microphone's key, CAT, the ACC socket and VOX. For the last 10 s a window
  counts down, then the transmitter goes off, until everything that asked for it has let go. Every new press starts from zero. CW does not count: with a long BK Delay the transmitter stays on through a long
  over, and nothing is stuck. TUNE does not count either, it ends by itself.
- The main unit does the counting, in its timer interrupt, so it also ends when the main loop of the head hangs while its interrupt keeps sending "PTT is down". The head only has to let go of the
  microphone's key and of CAT, or it would go on showing that it transmits. CAT then has to ask again.
- The windows are KEY STUCK, PTT STUCK and TX LIMIT, for 4 s; the first two come back every 30 s, and TX LIMIT STOPPED stays until PTT is up.
- With an older head the main unit only ignores what has been closed since power-on. The two limits would be there without a way to switch them off.
- Not covered: a contact that opens for more than 11 ms again and again, as with a loose plug or with RF in the cable.

**The bit that says "transmitting".** The main unit tells the head in bit 30 of its reply that it transmits, and the head makes the red light and the red TX of it. Stock sets the bit when it begins and clears it when it
ends, and never looks at it in between. Two things came of that:

- *Red, but nothing is sent.* On the owner's radio the light and TX sometimes stayed red after the head had been flashed, without power and without a peak on the scope. No setting changed it, pulling the cable out of the side jack
  did not either, and a real transmission ended it (**radio**, 2026-12-31). The cause is ours (**emulated**, all of this comes out the same): `keyer-main` puts the answer to CW Auto Tune below bit 28 of the same word. When the
  head's first frame arrives, the CW decoder begins, and for 93 instructions it says that it has an answer while there is still in that memory what was there at power-on. If the timer came just then, all 32 bits of it went into
  the word, and bit 30 stayed. After a normal power-on both units start together; after flashing the head the main unit has been on for a minute, and the frame comes at any time. How often that hits cannot be told from the
  emulator. Now the answer is empty from the start, and `keyer-main` only writes its own 28 bits. With that the light is right on the owner's radio, too (**radio**, 2026-12-31).
- *Really on the air, and nobody asks for it.* The head lets go of the microphone's key only while bit 30 is not set, and the main unit only clears the bit when nobody asks any more. If PTT and the paddle, or PTT and VOX, begin
  within about 40 ms, neither unit knows of the other one's yet: the bit is set, and the key is reported as well. From then on each waits for the other, and the transmitter stays on after both have been let go: in SSB with an open
  microphone. Stock V1.81 does that in both units (**emulated**). Pressing PTT once more ended it in CW; with VOX on not even that. TX Limit ends it after 10 minutes, and stock has none.
- So since V2.0 `voice-main` works the bit out in every pass: it is set while somebody other than the microphone's key has the transmitter on. Whatever else gets in there is gone a few ms later.

**System menu.** Hold FUNC. Stock shows one of its lines at a time. Since V1.110 ours has ten topics, and in each a list of settings that scrolls
(`menu-head`; V1.93 to V1.109 had five pages, with SAVE and EXIT):

| Topic | Settings |
|---|---|
| Favorites | what you have pinned |
| Receive | AGC, RF Gain, PRE/ATT, Filter Mode, Filter Width, Filter Center, Filter Low, Filter High, Squelch |
| Noise | Digital NR, Auto Notch, Notch, Notch Pitch, Notch Width, Notch Follow, Peak Filter, Peak Width, Noise Blanker, NB Level, NB Width |
| CW | Speed, CW Message, CW Tone, CW Volume, Sidetone, Break-In, BK Delay, RX Delay, CW Focus, CW Decoder, Decoder Style, Text Color with a sample, Key Type, Iambic Mode, Dah Ratio, Side Jack, Key Debounce, Stuck Key |
| Voice | Mic Gain, Compressor, Clean TX, Voice Message, VOX, VOX Gain, VOX Delay, Anti-VOX, Mic Input, AUX IN Volume, AUX OUT Volume |
| Transmit | Power, Low Power, Tuner, SWR Sweep, SWR Limit, TX Limit, Country, License |
| Tuning | RIT, XIT, Split, Fast Dial, Dial Returns, Band Stack, Separate VFOs |
| Display | Span, Averaging, Contrast and Palette with a sample of the colours, VFO Scroll, Recenter, Daylight, Backlight, Dim After |
| Buttons | KNOB, VOL, MW, A/B, PRE, CMP, NB: what stock calls User define, and six more. F+PRE, F+VM: FUNC, then that button. Mic Up/Dn, Mic F1, Mic F2: the keys of the hand microphone |
| System | Battery, Low Batt Power, De-FUNC, FUNC Wink, Power On, Power Off, Power Beep, RCLK Tune, Version |

- The order is new in V1.155. What is needed often comes first, what belongs to a setting comes right behind it, and what is set once comes last. Favorites are saved by numbers that have nothing to do with the order, so they stay.

- After power-on it opens with the page of all topics. Any knob chooses one, OPEN or a press of the knob opens it. Later it opens where it was left,
  and each topic does, too.
- In a topic the dial goes from setting to setting and stops at the first and the last one. PREV and NEXT go to the topics beside it, whose names are
  at the top.
- VOL and the filter knob change the marked setting. The dial does so after a press: then the bar is only on the value, and green. Another press, or EXIT,
  lets go of it. V1.110 and V1.111 had it the other way round, the dial for the value and the two knobs for the lines. The owner found that confusing, because
  the dial had just chosen the topic.
- What is changed counts at once and stays. There is no SAVE.
- EXIT goes one level up: from a value to its line, from a topic to the page of all topics, from there to the radio, and from a list of choices without
  taking one. It was called BACK in all places but one until V1.111, too much like PREV. FUNC closes the menu from anywhere.
- PIN puts a setting on the page Favorites as well, with a star on its line, and UNPIN takes it off again. It is the same setting in both places.
- A press of a knob does what fits the line. If there are more than two names to choose from, it lists them all. A switch flips. In long numbers
  like Notch Pitch, RIT or Backlight it goes on to the next digit, which is marked as in stock's menu. On Version, CW Message and Voice Message it
  opens their page.
- Numbers and switches stop at their ends. Names go round.
- Below the settings it says what the marked one is for, in green what the present choice does, and in amber which button does the same without
  the menu. That last line follows the choices for the held buttons and the knobs. Until V1.154 it said "Knob: hold VOL, turn it" for the volume knob, which one could take for the filter knob, as that is called KNOB in the menu. Now it begins with "Filter knob" or "VOL knob". Filter Width and Center in Simple, Low and High in Edges name the filter knob as well, which sets them without being held. Since V1.156 the line also looks at what the filter knob is doing: "turn it" if that is enough, "press, turn" or "press 2 times" if it is
  for the filter and has to be told so, and "hold, turn" only while it is on the filter and has to leave it. With Notch Pitch on a knob the line Notch says how to turn it on or off there, whichever is next (V1.157). V1.155 always said "hold, turn", which one read as holding it while turning. The texts are in `topics.h`, 26 letters a line and three lines at most.
- The three colors of the help have rules since V1.160. Until then a gray line could end with a colon and go on in green, or worse, in the middle of a sentence: "The filter knob sets the" and "width. Press it: center". The owner found that odd.
  Gray is what the setting is for: whole sentences with a full stop, the same for every choice. Green is what the present choice does: on a line of its own, with a capital, and it can be read without the gray one. Amber is something
  to do: the button or the knob that gets there without the menu, or what is in the way ("Not with Filter Mode Stock"). It is always the third line. A setting with green words has exactly one gray line, so nothing moves from one choice to
  the next, and its list has the same two lines in the same place. The tests check all of this on every page that they read (`Help()` in `internal/emu/screen.go`).
- A value that is off, not set or cannot be set ("Off", "Not set", "---") is gray in the menu, so what is on stands out.
- What a button sets, too, is the same value, with the same range (`stock.h` has the bits; the tests press what the help says and compare settings and
  main screen). AGC and PRE/ATT are those of the VFO in use, the notch those of the kind of mode. The one difference: a click to the right switches on
  and one to the left off, where stock's small windows change over with any click.
- Filter Width, Center, Low and High are the passband itself, in steps of 50 Hz, whatever the filter knob has selected. They change with each other, so
  all of them are drawn anew. In CW the CW tone is added, as in the filter icon. With Filter Mode Stock they show "---" and the help says why, and so do
  the last three in AM and FM.
- CW Message and Voice Message: the dial chooses one of the four, the help shows how the CW message begins and which button sends it, and a press opens the
  page that FUNC and that button open. QUIT and SAVE there lead back to the menu. The page only opens in a mode that can send the message.
- Stock's lines keep their words in flash and their ranges, so nothing has to be set again. "LCD BL" is "Backlight", "Scope" of V1.91 is "Palette", "Band
  Stack Mode" says HAM or Full, "Handle Up Down" is "Mic Up/Dn" and says Frequency, Band or Volume, and the region is on the Version page.
- When it is written into the flash: stock's words as the menu closes, and only if one of them is another, because the flash wears out. Ours when the
  radio is switched off with POWER. So if the supply is pulled while the menu is open, what was changed on that visit is lost (**emulated**).
- A new filter mode is put to use when another line is marked or the menu closes, not while the dial goes past it: Stock resets the filters.

**What stock's settings mean** (**static** or **emulated**). Band Stack: with HAM the BAND keys stop on the ham bands only, with Full also in a range between them
if one has listened there before. RCLK Tune: the number is added to the 26 MHz of the reference clock, so 1 Hz of it is about half a Hz at 14 MHz.
Backlight: LOCK goes through five steps, and this is the brightest of them. NB Level: the blanker cuts what is 6.75 - level / 2 times as strong as
the average, so a higher level cuts more; one of the manuals on the web has it the other way round. NB Width: how slowly that average follows, 0.8 +
0.019 * width of it is kept from sample to sample, so with more of it longer noises are cut. It does nothing in AM and FM. Squelch n opens at 6 n - 123 dBm, about
S n, in all modes. RF Gain starts at 1 %.

**AM and FM.** Mode 6 is NFM and mode 7 is AM, as the main screen says and as stock's transmitter shows: with a tone in the microphone mode 6 keeps its level and swings
by 3.4 kHz, mode 7 has a carrier that goes up and down (**emulated**). Up to V1.110 our sources had them the other way round. What came of it: "License"
took 3 kHz to each side for FM and 5.5 kHz for AM, so its amber and the dashed lines were off by 2.5 kHz near the end of a segment (V1.101 to V1.110). The marks of the notch
were on the scope in FM, where they mean nothing, and missing in AM (V1.92 to V1.110). And "Sideband" on a held button said AM in FM (V1.86 to V1.110). The receiver was not
affected: there the number was right and only its name was wrong.

**FM for repeaters.** (V2.2, **emulated**. On 2027-01-01 the owner tried two repeaters and none opened. CW did not get to receivers nearby on 10 m either, so that says nothing about FM. Then a broadcast receiver beside the radio, on 88.7 MHz, had the owner's voice: the third harmonic of 29.5667 MHz, with the dial at 29.6667 and the shift on. On the fifth harmonic, 147.850 MHz with the dial at 29.6700, the tone squelch of an HT opened with the right tone in the G90, and not with another one close to it. So the tone, the shift and the voice work on the radio. No repeater has been opened yet, and the receiving side is only emulated. The HT's audio on 147.850 was scratchy, with no voice in it: the deviation is five times as much there, and it was close to the transmitter.) Stock has no CTCSS tone and no shift, and its deviation is that of a narrow channel. System
menu, topic Transmit: FM Tone (50 tones, 67.0 to 254.1 Hz), FM Shift (-100 kHz) and FM Deviation (Narrow or Wide). A radio starts with all three off, and then
the samples that it sends in FM are stock's, bit for bit.

*Transmitting.* Stock takes the microphone times 10, limits it to 0.16, filters it up to 3 kHz (+38 dB) and turns the carrier by the result: I and Q are 0.25 times its cosine
and sine (`0x08007ad8`). That is phase modulation, or FM with 6 dB more for each octave, as FM receivers expect it. `fm-main` does the same and adds to the
turn: a tone of 600 Hz of deviation, right within 0.02 Hz. Below 300 Hz a filter takes the voice away, or the repeater's decoder would hear it too.
Wide is 1.4 times as much. Measured with speech:

| | Peaks | 99 % of the time below |
|---|---|---|
| Narrow, which is stock's | 3.3 kHz | 2.6 kHz |
| Narrow, with a tone | 3.7 kHz | 2.7 kHz |
| Wide | 4.6 kHz | 3.6 kHz |
| Wide, with a tone | 4.9 kHz | 3.7 kHz |

*Receiving.* The gain of stock's audio filter (`0x080078bc`) depends on its upper edge: 46 dB at 3000 Hz, 42 at 4500, 31 at 6000, 23 at 7500 and 16 at 9000. In SSB, CW and AM the AGC
makes up for it. FM goes around the AGC. The head sends twice the half-width as the edge, so 9000 for the usual 4.5 kHz to each side, and there stock's FM is 20 dB quieter than SSB. With
a narrow filter it gets up to 30 dB louder. `fm-main` works out the gain from the coefficients that are loaded (`0x20001f7c`, and the factor at `0x2000000c`) and takes it back,
so the width does not change the volume. A voice of 2.5 kHz deviation is then 6 dB below one in SSB. It is not more because the noise with an open squelch is far louder than a
voice, in every FM receiver: here 10 dB louder than a voice in SSB. If a tone is set, a filter of fourth order at 300 Hz takes the repeater's own tone away: 100 Hz is 38 dB weaker than in stock, 400 Hz 1 dB at most.

*The width of the filter.* The same number sets the edge of a low-pass for I and Q ahead of the demodulator (`0x0800cff0`), so W9000 lets through 9 kHz to each side of the dial, 18 kHz in all. That is twice
what the label says and the scope shows. It is also the widest, in stock as in ours. A station with 5 kHz of deviation takes about 16 kHz. Distortion of two tones, 700 and 1900 Hz, with peaks of 5 kHz, from 200 to 3400 Hz:

| Filter | On its frequency | 1 kHz beside it | 2 kHz beside it |
|---|---|---|---|
| W4500 | 4.9 % | 63 % | 73 % |
| W6000 | 3.2 % | 7.1 % | 9.0 % |
| W7500 | 1.9 % | 4.0 % | 7.1 % |
| W9000 | 1.2 % | 2.4 % | 4.4 % |
| 12000, which the knob does not offer | 0.6 % | 1.1 % | 2.3 % |

12000 would let in 1.2 dB more noise, against a distortion that is already hard to hear.

*Down to the chips.* Looked at when no repeater opened, and nothing wrong was found (**emulated** with stock's own drivers, and read from its code):

- The synthesizer is a VersaClock 5 at I2C address `0xD4` with a crystal of 26 MHz. It runs at 2886 MHz, divided down to four times the frequency (`0x0800711c`). With the dial at 29.640
  and the shift it gets 29,540,000 Hz while transmitting, and is set once for each transmission. In AM and FM stock receives 100 Hz above the dial, and transmits right on it.
- The audio codec makes the 48 kHz from the same 26 MHz (`0x080053a8`): 26 MHz * 15.1236 / 4 / 2048 = 47,999.7 Hz. A tone is as exact as that, 6 ppm, and the crystal. Repeaters take about 0.5 %.
- The power comes up as in stock: 4 W after 0.1 s and all of it after 0.5 s in the first transmission after a change of the frequency or the power, and at once in the next one. A short press may be too weak.

*Its name.* While Wide is in effect, the main screen and the window of a button with Sideband say FM instead of NFM. NFM is 2.5 kHz of deviation, and WFM would be that of a broadcast station, 75 kHz.

*Who decides.* The head does, so that what it shows is what happens. It acts only in FM, with the VFO that transmits at 29.000 MHz or higher: below that, 47 CFR 97.307(f)(1)
does not allow this much deviation. The shift also needs a dial from 29.610 to 29.700 MHz and no split. Then the input, 29.510 to 29.600, is in the band. The head sends the number of the
tone, "wide" and "shift" in byte `0x35` of its frame. In stock that is the number of the memory channel, which the main unit never reads. Bit 7 of byte 3 says that it is
ours: that is the byte for the power below 1 W. The head leaves both alone with a main unit before 2.2, which would take that bit for an unknown power. The shift itself is done where XIT is done (`xit-main`), so the receiver stays where it is.

The colors for the license follow the input, with 2.5 kHz more to each side for Wide. The IARU plan for region 2 has the repeater inputs from 29.510 up, so FM is not amber there.

*Not in it:* the 1750 Hz burst that some repeaters in Europe want, a button for listening on the input, and a tone for each memory. TUNE stays on the dial. For another shift there is split, and the tone works with it.

**Lists.** FUNC, then hold VOL, MW, A/B, PRE, CMP or NB, or hold the filter knob while it is user-defined (with Notch Pitch: and the notch is off): all choices for it, in two
columns. The one so far is green, the marked one has a bar, and the bar is green while both are the same. Any knob
moves the bar, OK or a press of any knob takes the marked one, and EXIT leaves it as it was. The same lists open in the menu. Up to six choices are in one
column, in large letters, with a line or two on what the marked one does. Colours, Sidetone and Digital NR can be seen or heard before OK.

14 choices fit on the screen. With more, the columns move on by one when the bar leaves them, so the column it comes from stays in sight, and the
line below the title is a scroll bar. The lists have 18 and 19; made-up ones are tested up to 99. A new choice only needs a line in
its table, `functions[]` and `order[]` in `define-head` or `switches[]` in `button-head`. Up to 13 letters. The choices are saved in half a
byte each. That is enough for 14 on a button and 16 on a knob, and since V1.156 a bit for each in `struct latest` says that it is one of the later ones. So there is room for 28 and 32.

**Fast Dial.** Stock's dial is strictly linear: 30 clicks are 30 steps, however fast. System menu, topic Tuning: Off (stock, and what a radio starts with), Low,
Medium or High (`dial-head`).

| | One step more a click for every ... | At most |
|---|---|---|
| Low | 20 clicks a second above 15 | 4 |
| Medium | 10 | 8 |
| High | 5 | 16 |

- Up to 15 clicks a second it is the same as Off in every setting, and the first click the other way is a single step again, for aiming.
- The speed is measured over the last 128 ms. The frequency moves in whole steps, so its last digits stay what they were, and never more than 10 kHz a click,
  unless the step itself is larger.
- Only tuning gets faster: not RIT, XIT, memories, or anything else that the dial can set.

**Dial Returns.** After POW, KEY, NB and the like the dial is for that setting, in stock until 15 s after its last click, and whoever wants to tune has to wait or to press the dial. System menu, topic
Tuning: 3, 5, 10 or 15 s (stock, and what a radio starts with), since V1.139 (`dial-head`). While the radio transmits it is 3 s with every choice, so that the dial tunes when the over ends, and one can still turn the power or
the speed while sending. RIT, XIT and the notch keep their 15 s: they are set by ear, with pauses.
- How many clicks a turn of the real dial has is not known here, so the three strengths are a first guess.

**De-FUNC.** In stock FUNC stays on until it or the dial is pressed, also after A=B and all the others that are done at once, and the next key then does something else than one thinks. System menu, topic System: Off (stock), 3, 5, 10 or 30 s,
5 s at first (V1.155, `dial-head`, the owner's idea). It counts from the last moment when a key was down. As long as the dial is for what a key has opened, FUNC stays on, because the same key then goes on to the next value, and is another one
without FUNC. Tuning does not keep it on.
Since V1.159 the light of FUNC winks while it waits for a key, like a call on hold on an old office telephone (the owner's idea): twice a second, 470 ms on and 30 ms off (V2.0; 1 s and 0.1 s in V1.159, 1 s and 50 ms from V1.160 on). It is steady while a small window or a page is open that FUNC and a
key have opened. The light is pin PB10 of the head, on when it is low. A picture can keep the main loop busy for longer than the dark lasts, so the timer interrupt does all of it, to half a
millisecond. A page has a loop of its own, and must not wink: the timer only turns the light off if the main loop has been through in the last 0.1 s.
The time of De-FUNC ends in the dark of a wink, and the light stays off from there, also when the main loop is late.
FUNC Wink, below De-FUNC in the menu, turns that off (V1.160, on at first, the owner's wish). Then the light is steady as in stock. With De-FUNC off it winks for as long as FUNC is on. The lists for the knobs and buttons keep the light on, and FUNC goes off when they close. Before, the light went out when such a list opened, and after the one for the
filter knob FUNC stayed on.

**Country and License.** System menu, topic Transmit (`license-head`). The frequency is amber where the rules of the country do not let that license transmit with this mode, and red while transmitting there. It only shows; nothing is
blocked. License Off is stock to the last pixel. Up to V1.152 there was only the USA.

- It looks at everything that is sent, not at the dial: 2.8 kHz to one side in SSB and data, 75 Hz around the carrier in CW, 3 kHz to both sides in AM, 5.5 kHz in FM. So
  LSB is amber on 7.177 MHz for a General, whose segment starts at 7.175, and USB on 14.349 for all. XIT counts, and with split it is the other VFO that turns amber.
- `patches/license-head/countries.h` has two tables for each country. One says which license may use which band, and that is always the law. The other says what is sent where in a band. In the USA and in Japan that is law, too. Everywhere
  else it is the band plan of the IARU region, which is a recommendation: a phone signal at 14.090 MHz is amber in Germany, although no law forbids it. CW may be sent everywhere in a band.

| Country | Licenses | Bands | What is sent where |
|---|---|---|---|
| USA | Technician, General, Advanced, Extra | [47 CFR 97.301](https://www.ecfr.gov/current/title-47/part-97/section-97.301) | 97.305 (c), and 97.307 (f) (9) and (10): a Technician has CW on 80, 40 and 15 m, and SSB from 28.3 to 28.5 MHz |
| Canada | Basic, Honours, Advanced | [RBR-4](https://www.ece.unb.ca/petersen/amateur-radio-files/RBR04e-Operating-Standards-2022-Jul.pdf), issue 3 of July 2022. Basic without honours begins above 30 MHz | [IARU region 2](https://www.iaru-r2.org/wp-content/uploads/2020/02/IARU-Region-2-Band-plan.pdf) |
| UK | Foundation, Intermediate, Full | [Ofcom, OfW 611](https://www.ofcom.org.uk/__data/assets/pdf_file/0027/62991/amateur-terms.pdf) of 21 February 2024 | [IARU region 1](https://www.iaru-r1.org/wp-content/uploads/2021/06/hf_r1_bandplan.pdf) |
| Germany | Class N, E, A | [AFuV, Anlage 1](https://www.gesetze-im-internet.de/afuv_2005/anlage_1.html) | IARU region 1 |
| Australia | Foundation, Standard, Advanced | [Amateur Stations Class Licence 2023](https://legislation.gov.au/F2023L01648/asmade/2023-12-12/text/original/pdf), schedule 2 | [IARU region 3](https://www.iaru.org/wp-content/uploads/2020/01/R3-004-IARU-Region-3-Bandplan-rev.2.pdf) |
| New Zealand | New (the first three months and 50 contacts), General | [Notice of 2025](https://www.rsm.govt.nz/assets/Uploads/documents/gazette/radiocommunications-regulations-general-user-radio-licence-for-amateur-radio-operators-notice-2025.pdf) | IARU region 3 |
| Japan | 4th class, 3rd class, 1st or 2nd | [Order for the Radio Act](https://www.tele.soumu.go.jp/horei/law_honbun/72aa2604.html), article 3. The 4th class has no Morse code | The ministry's notice, as in the [plan of the JARL](https://www.jarl.org/Japanese/A_Shiryo/A-3_Band_Plan/bandplan20250717.pdf) of July 2025 |
| IARU Reg. 1, 2, 3 | Full | The bands that most countries of the region have | The plan of that region |

- 60 m in the USA is as it has been since 13 February 2026 (97.303 (h)): 5351.5 to 5366.5 kHz, and the channels around 5332, 5348, 5373 and 5405 kHz, where USB
  and data belong 1.5 kHz below the middle and CW in the middle. Canada has the same. The UK has its eleven segments, for Full only, and it is the only one where AM fits in. Elsewhere it is 5351.5 to 5366.5 kHz, and Australia and
  Japan have nothing there. No limit for the power is checked, on any band.
- Until a country has been chosen it is the one for which stock's region setting was made (`0x20007fdc`, saved at `0x0803e804`): Japan for JP, region 1 for EU, region 3 for CHN and ASIA, and the USA for the rest. A radio that had a license
  before V1.153 stays with the USA, and is not asked.
- A license belongs to its country (`licensed_in` in `patches/saved.h`). With another country it counts as Off, and it is back when the country is.
- **The first start.** A radio that has neither a country nor a license asks for both, once, when the main screen is there and the main unit has answered (`first_start` in `menu-head`; `power-head` calls it from the main loop). EXIT leaves
  everything as in stock, and it does not ask again. If the radio is turned off while the list is open, it asks at the next start.
- It stays white where the radio would not transmit anyway, such as on the broadcast bands. A jumper in the main unit (bit 4 of the second word of its frame; pin PB0, **static**)
  lets the radio transmit everywhere. With it set, the frequency is amber there, too.
- Dashed lines (#ff4040) on the scope and in the waterfall show where the segments end for the mode that is set, at their real frequency. All of the signal has to
  stay between them, so in USB the shaded passband reaches the line when the digits turn amber, not the amber line. With split they are for the other VFO. On 60 m
  each channel has two: 2.8 kHz apart, or 250 Hz in CW. In the waterfall they are part of the row, so they move down with it, and rows from before tuning keep theirs. In CW Focus
  they stand still since V1.132: there is only the waterfall, and the moving dashes looked like a station.
- Both settings are in the word of the zoom, which has room (`patches/menu.h`). A head with V1.100 or older starts with a span of 48 kHz after that and forgets them.

**What stock's system menu did to User define 2 to 4.** It starts with the line whose number is in a saved word that stock never sets. We keep User
define 2 to 7 in that word (2 to 4 at the time), so up to V1.88 the line depended on them. Worse, if there is no line with that number,
stock clears the word, and SAVE then put all three back to what they are on a new radio. That happened when 3 or 4 had been chosen (V1.85
to V1.88), or when 2 was "CW Volume" (V1.83 to V1.88). EXIT did no harm (**emulated**).

The stock filters are not brick walls. Calculated from their tables, "200 Hz" is about 290 Hz wide at -6 dB, "100 Hz" about 190.

**Emulated** (4674 tests): with zoom and RIT off the received spectrum is bit-identical to stock; a signal in the middle of the
real passband is drawn in the middle of the painted one at every RIT and zoom tried; tones land on the right pixel in SSB, CW and
CWR; two carriers 50 Hz apart separate; strong signals outside the view fold in below -80 dB; the painted passband lines up; stock
filter mode matches the stock image for every knob move tested; settings survive a save and reload. For the messages both patched
units run together: every element and gap is 1, 3 or 7 dits to the millisecond at 20 to 60 WPM, the text decodes correctly even
with 40 % of the frames lost, and with no message playing the keyer behaves exactly like stock, apart from the quick presses. Keying
is read back correctly from paddles at 12 to 60 WPM and from an uneven straight key. The editor's screen and keys, the voltage and the
volume bar are tested with the stock graphics library and main loop.

The zoom adds about 15 % to the receive interrupt (31,900 to 36,700 instructions a block in CW with NB off), and `settle-main` 3,100
instructions. The owner reports no trouble in use. RIT adds nothing to speak of. Transmitting costs far less to begin with (8,300), and
zoom adds 5,000. How much of the processor's time the receive interrupt takes is estimated under "Auto Notch". A zoomed picture
takes the main loop about twice as long as a stock one.

Run the tests with

    make test

They need clang, as the build does, and Unicorn. With 6 cores they take about 6 minutes and up to 1.2 GB of memory. The next time, Go only repeats those whose sources have changed. What the tests do most often in the emulator (calling a routine,
the head's screen, the paddle, the clock) is in C, in `internal/emu/fast.c`, and each image is only compiled once. Compiled images are in the folder `g90-refit` in the system's folder for caches, and can be deleted.

## Open

- CW Focus: can the text be read from where one operates, are 2.5 s right for the filter's card, and is the tuning line steady on real signals with fading and neighbours?
- Does the SWR meter agree with another one now, at 5 and at 20 W?
- Daylight in real sun: which palettes are best, and is anything hard to read? Does "Dim After" save enough to be worth it, in mA at the supply?
- The moving pictures on the real screen: is the CRT smooth, and does it look right at the real speed of the processor? Its time is an estimate here.
- The new CW decoder, the voltage colours and the battery setting on the radio. Real bands are messier than the simulated ones:
  examples of what it gets wrong, with speed and band conditions, would show what to work on.
- Is the filter knob steady with V1.88, and does cleaning help? If clicks go missing, the contact fails for whole clicks, and only cleaning or
  a new encoder helps.
- Fast Dial on the real dial: is Low, Medium or High right, and does it stay exact when turned slowly?
- Clean TX on the radio: how much gain the real amplifier has in reserve, and how quick its power sensor is, decide how much it helps.
- `g90-open`: "Clean TX" is done our own way (V1.95 and V1.97), and of "Wide RX" the separate ends (V1.95). Its sources are not published, there is no license, and its
  README says that most of it is not tested on a radio. So only its description was used, neither its files nor its code.
- Functions that could still go on the knobs: microphone gain, noise blanker, AVE. Their stock handlers take a number of steps already.

## Cleaner transmitting, wider SSB

All of this is **emulated**: stock's own main loop and interrupt, a computer voice into the microphone input, and a model of the amplifier (gain,
soft saturation at 30 W) and of its power sensor. How much gain the real amplifier has in reserve is not known, and the benefit depends on it.

| Address | What |
|---|---|
| `0x0800a47a` | CW edges: 0.005 a sample up (`0x0800a4b4`) and down (`0x0800a6de`), so a straight line of 200 samples, 4.2 ms. `0x20004b5c` = where it is, 0 to 1; times 0.75 |
| `0x2000009c` | microphone compressor (CMP): level, threshold, gain, and on or off at `+0x10`. One gain for each block of 32 samples |
| `0x20002010` | power control: power now `+8`, smoothed `+0xc`, wanted in dB `+0x14`, the gain used `+0x1c` and its memory `+0x24`, -40 to 0 dB |
| `0x080096ec` to `0x08009cce` | runs it for every block. Too much power: half of the error is taken off at once. Too little: 1 % of the error is added |
| `0x200016a2` | power sensor, 12 bits of 3.3 V; P = V (7 V + 3.5). `0x200016a4` is the reflected one, `0x200016a6` lowers the power when it is below 3500 |

**Speech.** In a pause the sensor reads nothing, so the control turns the gain back up to its maximum, from -8 dB in 0.1 to 0.2 s, and the next word
starts with too much. It then takes only some of that back: the amplifier saturates, so the sensor does not show how much too much it is. The gain
also changes in steps from block to block, which widens the signal even before the amplifier. Set to 20 W, 4 s of speech:

| Amplifier could give, in FM | Stock asks for up to | 3 to 6 kHz beside the channel | Look-ahead limiter, same mean power |
|---|---|---|---|
| 37 W | 18 W | -58 dB | -57 dB |
| 94 W | 46 W | -48 dB | -50 dB |
| 250 W | 104 W | -42 dB | -49 dB, never over 20 W |
| 94 W, CMP on | 179 W | -41 dB | -49 dB with a little less mean power, never over 20 W |
| 94 W, set to 5 W | 30 W | -44 dB | -52 dB, never over 5 W |

That was the plan, with a limiter that was told the gain of the amplifier. The one that was built has to find it out.

**The limiter** (`clean-main`, `limiter.h`; "Clean TX" on the Mic page, on unless it is switched off). For LSB, USB, L-D and U-D, in this order:

1. A leveller brings the peaks of the speech to 8 dB above the limit within about 10 ms, and back up in a second, but not in pauses. A pause is where
   the envelope is not much above the least that it was lately, so a fan beside the microphone is not turned up. In L-D and U-D the peaks come
   just to the limit, so nothing is squeezed there and a signal from a computer stays linear.
2. The limiter keeps the envelope at or below 0.75, what a CW carrier has. It knows 2 ms ahead what is coming: the smallest gain that is needed
   in that time, averaged three times. So speech is transmitted 2 ms later.
3. Stock's gain behind it now only makes up for the amplifier. It goes up only while something loud is sent: the largest envelope in 10 ms is compared
   with the largest power in that time and 3 ms more. In a pause it does not move.
4. If a loud sound gets 2 dB less out of the amplifier than a weak one, the amplifier is at its end, and it is not driven harder.
5. The gain goes from block to block in a slope, in all modes. Stock's steps are 32 samples long and are heard beside the channel.

What stays stock's: everything that takes power back. Too much power, a bad match and a low supply still lower the gain within the same block. When the
antenna or the supply goes bad in the middle of a word, stock comes down from 90 to 13 to 15 W of drive and ours from 30 to 5 W, in the same time. A weak
microphone gets no more than stock's highest gain, but for some ms up to 3 dB more while the gain is found. AM, FM and TUNE keep stock's control, and CW does after its first dit (V1.118, see Break-in).
With Clean TX off, what is sent in SSB, AM and FM is stock's to the bit.

Set to 20 W, 5 s of a computer voice through the whole emulated radio. The amplifier would give 4000 W for full scale and ends at 30 W:

| | Peaks | Asked of the amplifier | Mean | 3 to 6 kHz beside | 6 to 12 kHz |
|---|---|---|---|---|---|
| Stock | 27.5 W | 99 W | 2.3 W | -44.0 dB | -67 dB |
| Clean TX | 21.3 W | 31 W | 2.1 W | -47.2 dB | -86 dB |
| Stock, CMP on | 29.1 W | 226 W | 3.8 W | -42.2 dB | -61 dB |
| Clean TX, CMP on | 21.6 W | 32 W | 3.5 W | -45.5 dB | -79 dB |
| Stock, set to 5 W | 11.8 W | 23 W | 0.77 W | -42.5 dB | -46 dB |
| Clean TX, set to 5 W | 6.2 W | 7 W | 0.80 W | -51.8 dB | -91 dB |

With other amplifiers (its core in a loop with stock's control, `tests/limiter_loop.c`):

- It helps most when less than full power is set: at 1 to 10 W it is 8 to 10 dB better, because the amplifier is not at its end there. At 20 W the
  amplifier itself makes most of what is left. Set to 1 W, stock's peaks have 4.8 W and ours 1.7.
- An amplifier with little gain (600 W for full scale) is never overdriven by stock either, and there ours is no narrower.
- If the sensor is slow to rise (0.5 ms), it misses the tops and both send too much, ours less: 25 W instead of 29.
- An amplifier that cannot give what is set is driven with 2 to 4 times its end instead of 7 to 30 times, and is 0.6 to 2 dB less loud on average.
- Two tones 31 Hz apart, as PSK31 has them: distortion -77 dB before the amplifier, stock -21 dB, because its gain follows the beat.
- Steady noise 14 to 40 dB below the voice comes up by less than 1 dB in pauses of 6 s. After a knock on the microphone 20 dB louder than the voice, the
  voice is back within 7 s, after one of 40 dB within 18 s.
- After a new power, a new mode or TUNE, stock starts at -40 dB. Ours starts 1 dB below where it was for that power. After power-on the first word is
  used up for finding it.
- On another band, with 4 times more or less gain in the amplifier, the power is right after a word or two. The first peak can be as high as stock's
  usual ones.
- It takes 4,900 instructions a block, 36,700 in all, and 48,300 in the first block of a transmission. Receiving takes 40,600 in stock.

| Place | What |
|---|---|
| `0x080096ec` | SSB only, I and Q are complete in `0x200056f8`, the power control comes next: levels, limits and learns |
| `0x08009c36` | too little power: stock's step up, `+0x2c`, is 0 for SSB |
| `0x08009cbe` | the loop that multiplies I and Q by the gain, all modes: with a slope |
| `0x2002c700` | its memory, 1.3 KB of SRAM that nothing else uses |

The setting is bit 6 of the battery's byte (0 = On), and goes to the main unit as bit 26 of the zoom word, beside the sidetone's two. It is taken over
when a transmission starts. Stock's older parts ignore it. "V1.96" on the main unit with a newer head: with Clean TX off, that unit keeps the sound of the
sidetone that it had.

**CW edges** (`clean-main`). Share of the power beside the carrier, calculated, dits of 48 ms:

| Edge | 200 to 500 Hz | 500 to 1000 Hz | 1 to 2 kHz | 2 to 5 kHz |
|---|---|---|---|---|
| Stock, straight, 4.2 ms | -39 dB | -48 dB | -57 dB | -65 dB |
| Raised cosine, 5 ms | -39 dB | -62 dB | -77 dB | -92 dB |
| Raised cosine, 6 ms | -46 dB | -64 dB | -80 dB | -95 dB |
| Ours, 6p⁵ - 15p⁴ + 10p³, 6 ms | -40 dB | -70 dB | -91 dB | -112 dB |

From 10 to 90 % ours takes 3.0 ms, stock 3.3, so it should sound no softer. At half height the elements are as long as before, to 0.03 ms. The
receiver is not back before the end, also with the shortest BK Delay. In the whole transmitter (emulated, dits of 60 ms) stock has -40, -49, -58 and
-66 dB, and ours -40, -70, -74 and -78: beyond 1 kHz what is left are the steps of the power control. What the amplifier adds is not in these
numbers. Stock's own code still counts, in 288 steps instead of 200; the patch only bends the line.

After a change of the power or the mode the control starts at -40 dB, so the first half second of keying is weaker than the rest.

**Receiving.** Stock demodulates SSB at 12 kHz. With the edges set to 50 Hz and 7 kHz it is down by 9 dB at 5 kHz and has nothing above 6 kHz, and
the other sideband is only 12 dB down at 100 Hz. The filters after that go up to 12.7 kHz, and the frame from the head has room for 7 kHz. So
separate edges up to about 4.6 kHz only took the head; 7 kHz takes a demodulator of our own. One at 48 kHz with five elliptic sections for
each of I and Q is flat from 10 Hz to 7 kHz, with the other sideband 41 dB down at 100 Hz (calculated). The notch filter is at 12 kHz and would have to
move, too. The owner does not need it.
