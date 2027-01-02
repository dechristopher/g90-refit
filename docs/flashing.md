# Checks on the radio

Notes for those who change the firmware: in which order to flash a new build, and what to look at afterwards. How to flash is in [install.md](install.md). The page on this computer (`make serve`, then
http://localhost:8000) has the version that `make build` made last. Any other build goes in with "Flash files of your own" there, or with g90updatefw.

For radios whose serial number starts with V. The page also flashes older ones, see "Older radios" in [findings.md](findings.md), but nobody has done these checks on one. The stock bootloader is never touched, which should always leave a way back.

## Order

| Step | Flash | Check before going on |
|---|---|---|
| 1 | **Stock** V1.81 main, then **stock** V1.81 head | The radio works as before. This proves you can recover |
| 2 | `build/G90_MainUnit_v2.2.xgf` | Spectrum, audio, S-meter, paddle, transmit at low power on a clear frequency |
| 3 | `build/G90_DispUnit_v2.2.xgf` | The checks below |

Step 1 is only for the first time. Coming from an earlier build of ours, everything should also work between steps 2
and 3, except that prosigns do not show in the decoder's line until the head is done. The notch, the peak filter, Digital NR and Auto Notch need both: with
only the head flashed they can be set and seen, but not heard, and CW Auto Tune finds nothing. Voice messages need both, too; the head says so. From V1.107 on the zoom needs both as well: with one unit older than that the main unit sends 48 kHz, whatever the head shows. VFO Scroll needs both from V1.108 on; until then leave it at Center. The notch widths from 500 Hz on need both from V1.109 on; an older main unit makes 50 to 300 Hz of them. With only the main unit the sidetone is always Soft. The lower steps of CW Volume need both from V1.115 on; an older main unit sounds the same from 1 to 15. The CRT picture and the click come together from V1.116 on both. A key in the side jack sends from V1.121 on both; before that leave Side Jack at CAT. CW Focus works with an older main unit, but its text can miss repeated characters until both have V1.123. Stuck Key and TX Limit need both from V1.125 on; with only the main unit, a key that is down at power-on is ignored, and nothing else. CW with PTT held needs the main unit from V1.126 on, and the names Break-In and BK Delay the head. Otherwise either unit also works with the other one's older version.

To go back, flash stock V1.81 to the unit in question, or both files in `build/on-radio-2026-12-27-v1.122/`, the last
pair that was found good on the radio.

## Checks after step 3

Many of these transmit. A dummy load is best for that, but nothing here needs one. On an antenna: use one that is matched for the band (hold TUNE and look at the SWR),
set "Power" to 1 to 5 W unless the check says otherwise, find a clear frequency where you may send this mode, listen, ask if it is in use, and make your callsign the test
message. A dit or two at a time is enough for most checks. Leave the frequency if anybody turns up.

1. Hold the filter knob: "User define", choose "FFT Span", OK. The knob now sets the span. (If it was setting the filter, the first
   hold only ends that. Hold it again.)
2. Tune a steady carrier in CW and zoom in slowly. It should stay on the middle line of the grid (at 48 kHz: just beside it). Repeat in CWR.
3. Listen for clicks or dropouts at 16, 6.4 and 1.6 kHz, with NB off and then on.
4. Compare the S-meter at 48 kHz and 1.6 kHz: same reading.
5. Transmit at a span of 5 kHz or less, then go back to receive: the picture from before comes back, with no
   extra peak left of the dial, and moves again within a third of a second. Repeat with XIT at -300, and at 48 kHz.
6. System menu, Receive, "Filter Mode": Simple. Leave the menu, press the filter knob to swap width and centre, and check that the audio follows.
7. Switch off and on. The span, the filter mode and the filter should all be kept.
8. Zoom to about 3 kHz on two CW stations and turn RIT. The stations should stand still and the passband slide onto the one you hear.
   The spectrum may smear for a moment while RIT turns. The amber line stays on the dial.
9. In CW with the antenna on, zoom in from 25 to 1.6 kHz: no dark stripe one pitch from the dial, and no bright one either.
10. In CW, at 1.6 kHz span, transmit: the carrier is on the amber line.

CW messages:

11. FUNC, then MODE left: the editor opens. Enter a short text, press REP+ a few times, SAVE. Open it again: the text is still there.
12. Hold MODE left for a second: the message goes out and repeats. Stop it once with the paddle during a letter, once with the paddle
    during the pause, and once with a button. It must not start again.
13. FUNC, then MODE right: the text you send with the paddle appears in the editor, with sidetone and without transmitting.
14. Simple filter in CW: 500 Hz wide: turn Centre all the way down and up. It stops at the ends and stays 500 wide.
15. Hold MODE left in SSB: nothing happens. Switch off and on: nothing is sent, and the message is still stored.
16. FUNC, hold the dial, set XIT to +300 at a narrow span: the amber line moves, and when you send the carrier is on it. The label
    under the signal strength says X+300. Set RIT to -200 as well: R-200 X+300. Turn both back to 0: no label.
17. With the CW decoder on, send with the paddle: the text enters at the right and moves left, whole letters
    only, with some waterfall above it. Received text comes back after a word space.
    The spectrum loses one of its six sections, the waterfall gets it, and both are back when the decoder is off.

Volume and user define 2:

18. The volume should be about as loud as before flashing. Turn it down slowly: even steps, almost inaudible at the last one, then
    silence. Turn it up quickly from there: no clicks or bursts louder than where you stop. Try the phones too, carefully.
19. Transmit CW at a low volume: the sidetone is as loud as before, and the volume is right afterwards. If the
    sidetone is too quiet, note "CW Volume" in the menu (50 % is stock's default) before changing it.
20. FUNC, then hold the volume knob: choose "RF Gain", OK. Hold the knob: the popup shows RF GAIN, the bar is grey, and the knob
    changes it. Press the knob: it is the volume again, and the speaker or phones sign has not changed. Off and on: still RF Gain.
21. If you use AUX OUT: in a data mode its level does not change with the volume.

Paddle and supply voltage:

22. FUNC, then MODE left, so that nothing is transmitted. Tap single dits and dahs quickly, a little ahead of the sidetone: every tap
    sounds. Hold a paddle: evenly spaced elements, and none too many after letting go. Then squeeze, as you usually do.
23. The same on the air at your usual speed.
24. Straight key or bug, on the air or in the message editor: send a row of dits, then the same with "Key Debounce" in the system
    menu at Off, 5 and 10 ms. The dits should be fuller and more even with it.
25. System menu, System, "Battery": choose LiFePO4, and look again after switching off and on.
26. With an adjustable supply and LiFePO4 chosen, go down slowly while receiving: amber about four seconds after it shows 11.9 V, red
    after 11.4 V. Stay above 10.5 V. Transmitting does not change the colour.

CW decoder on the air:

27. With the decoder on and a 500 Hz filter, tune in a clear station by ear, not exactly: it is read up to 100 Hz to either side of
    your CW tone. Try a slow and a fast one. On an empty frequency nothing, or very little, is printed.
28. Send with the paddle while a station is being read: its last letters come first, then yours, and yours are not doubled. Then
    listen again: the answer is separated by a space.
29. Zoom to 1.6 kHz with the decoder on, NB on: no clicks or dropouts, and the paddle feels the same.
30. Send U and R run together, then BK the same way (Break-In off is enough): they show as underlined UR and BK.

The knobs, in simple filter mode:

31. Hold the filter knob: choose "Filter Center". FUNC, then hold the volume knob: "Filter Width". Hold the volume knob: now one knob sets
    the width and the other the center, and the dial still tunes. Press the volume knob: it is the volume again.
32. "RIT" on the filter knob: steps of 10 Hz, the dial tunes on, and the filter icon is back 1.5 s after the last turn.
33. "Freq 1 kHz" and "CW Tone" the same way. Off and on: the choices are still there, on the filter knob too.

The buttons:

34. Hold MW for a second: the filter mode changes. No memory screen opens, not even when you let go. Hold A/B: the popup says Break-In and
    OFF, the mode turns red, and the VFOs do not swap. Hold it again: ON.
35. FUNC, then hold MW: "User define 3: MW", choose "Sideband", OK. Hold MW in CW: CWR and back. Off and on: it still does that.
36. Choose "RIT/XIT" the same way, and set RIT and XIT to something. Hold: both are gone, also from the label. Hold again: both are back.
    Then "Span Wide": 48 kHz, and back to your span.
37. A short press of MW, A/B, PRE, CMP and NB, with and without FUNC: as before.
38. Zoom to about 3 kHz and set XIT to +300: a light blue line where the amber one was, and the amber line to its right. Move the filter's center: the light blue line stays. XIT back to 0:
    only the amber line.

After transmitting and at power-on:

39. In CW with the antenna on and a quiet frequency, send a few letters. As soon as the sidetone and the
    hang time are over, the noise is as loud as before, with no burst and no gap. The S-meter does not jump. The same with AGC SLOW, and in
    SSB. Then with NB on.
40. The same with a station on the frequency: it is as loud as before from the first moment.
41. Volume at your usual setting, radio off and on: silence, then the sound fades in over about 3 seconds. Try it once on a frequency with
    a loud station.
42. Change bands a few times: no loud noise afterwards. AM, FM and the data modes sound as before.

Knobs:

43. Turn each of the three knobs slowly, 20 clicks one way and 20 back: every click counts, none goes the wrong way, and you end where you
    started. Then quickly. The main dial should feel just as before.

Menus and test tone:

44. Change the CW volume, with "CW Volume" on one of the knobs or as you always did: every step sounds a short tone with the pitch of your
    sidetone. The same with the CW tone: you hear each new pitch, and turning quickly gives one tone that slides, without clicks. Do
    both while sending too: the sidetone goes on.
45. FUNC, then hold the volume knob: "User define 2: VOL". Turn the volume knob: the bar goes through all functions, one a click. Press it:
    saved, the list is closed, the speaker or phones sign has not changed, and the volume is what it was.
46. Hold FUNC, go to "Battery", FUNC. Hold FUNC again: "Battery". Off and on: the page of all topics.
47. Choose something for User define 2, 3 and 4. Then open the system menu, change something and close it: all three are still there.

Colours:

48. Hold FUNC, Display, "Palette". Turn the dial: the sample changes with every click. Close the menu, and look at the scope
    and the waterfall on a band with signals, with the decoder on and off. Can you still tell the amber line and the light blue one
    (with XIT on) from the trace, and weak signals from noise?
49. "Decoder": Auto is the colour of the trace. Choose another one and receive some CW: text and underlines have it.
50. Off and on: both are as you set them, and User define 2, 3 and 4 are, too.
51. "Classic" and "Auto" look as they did before.

Notch filter, and the other three buttons:

52. Tune in a steady carrier in USB, so that it whistles, and zoom to about 5 kHz. Hold NB: "NOTCH OFF", and a grey line in the passband.
    Turn the dial a click: "NOTCH ON", and the line is white, in a black gap.
53. Press NB: "N PITCH". Turn the dial until the line is on the carrier. The whistle is gone, and what is beside it gets louder, because the
    AGC no longer hears the carrier. The carrier itself is still on the scope, and the S-meter still shows it.
54. Press NB: "N WIDTH", 50 to 1500 Hz. Press NB: "N FOLLOW". Press NB: the filter icon is back, and the dial tunes.
55. Tune slowly up and down: the line stays on the carrier, and the whistle stays away. With "N FOLLOW" off the line stays where it is in
    the passband, and the whistle comes back when you tune.
56. The same in CW, with a station you can copy and a stronger one 150 Hz beside it. The decoder should read the wanted one better, too.
57. With the notch on, send with the paddle and send a stored message: both as always, and the notch is there again afterwards.
58. Off and on: the notch is off, and the width, the pitch and "N FOLLOW" are as you left them.
59. Hold PRE: 48 kHz, and back to your span. FUNC, then hold PRE, CMP or NB: "User define 5: PRE", 6
    and 7. MW, A/B and both knobs still do what you had chosen before.
60. Press NB as you always did: on and off, NB LEVEL and NB WIDTH are as before.

The new menus:

61. Hold FUNC: ten topics. All your settings are what they were before flashing.
62. System menu, Display, "Backlight": the dial changes it in tens, and the light follows. Press the dial: now in ones.
63. System menu, System, "ON/OFF Beep": a press of the dial lists the three choices, with a line on each. BACK: the old one.
64. System menu, Display, "Palette", press the dial: the list of all palettes, yours in green. Turn, look at the sample, BACK: your old one. Again, and OK: the
    line shows the new one.
65. System menu, Buttons: what each knob and button has. Press on one for its list. Compare with what they do.
66. FUNC, then hold each of VOL, MW, A/B, PRE, CMP and NB, and hold the filter knob (twice if it sets the filter): the list for it, with its
    choice in green. A press of the knob that you turn takes the marked one, and BACK does not.
67. Is every line easy to read, and does the bar follow the knobs without lag?

Tuner (needs the main unit's V1.94):

68. Short presses of TUNE, in SSB and in CW, at 48 kHz and at a narrow span: no line on the waterfall. The picture stands still for a moment
    and the sound is gone for 53 ms. Then stations are as loud as they should be.
69. Tuner in, turn the dial past a multiple of 100 kHz: the same, if the relays click there. If they don't, nothing stops.
70. Hold TUNE on a free frequency: it tunes as before. Then a short transmission: the picture comes back as fast as always.

Filter edges and CW edges (V1.95; the first need the head, the last the main unit):

71. System menu, Receive, "Filter Mode": Edges. In USB the box shows both ends, such as 300-2700. Press the filter knob and turn: only the low end moves, on the
    scope too, and the bass goes. Press again: the high end, and the treble. In CW they are the pitches that you hear.
72. FUNC, then hold the volume knob: the list is longer than the screen now, with a bar below the title. Choose "Filter Low". Hold the filter knob:
    "Filter High". Now each knob has its own end. Off and on: both are still there, and so are the filter mode and the filter.
73. Hold MW, if it still has "Filter Mode": Stock, Simple, Edges, and around again.
74. CW, slow and at your usual speed: power as before, and the paddle feels the same. If you have a second receiver, tune it 500 to
    1000 Hz beside your signal, first with the old main unit's firmware, then with this one: the clicks should be much weaker.
75. The same with a short hang time and Break-In on: the last dit is not cut off, and the receiver is back as fast as always.

Sidetone (V1.96, both units):

76. FUNC, then MODE left, and send with the paddle: each dit starts and ends softly, without a click. Nothing is transmitted there.
77. System menu, CW, "Sidetone": each new choice plays an R (dit dah dit) at your CW tone. Compare Soft, Warm and Stock, in phones too.
    Off and on: the choice is still there, and nothing is played at power-on. "Battery" is what it was.
78. CW, slow and at your usual speed, with Break-In on and off: the last dit is not cut off, and the timing feels the same.

Clean TX (V1.97, both units; LSB or USB):

79. System menu, Voice: "Clean TX" On. Set 5 W, talk normally, and watch the power meter: peaks near 5 W, also in the first word after a pause.
    Then 20 W. SWR and supply voltage as always.
80. Off, and the same words: this is stock. The peaks after each pause are higher, and the needle falls back while you talk. On again.
81. CMP on and off, a whisper and a loud voice, a long pause in the middle: no pumping, no clicks, nothing cut off at the start or the end.
82. If you have a second receiver, or a web receiver in reach: listen 3 to 5 kHz beside your signal, On against Off. That is where it should be quieter.
    On the channel, the voice should sound natural and be about as loud as before.
83. Change the power, the band, and hold TUNE once: the first words after it have about the right power.
84. If you use a computer, U-D or L-D, with an FT8 or PSK31 signal: steady power, at a level that does not depend much on the computer's volume.
85. CW, AM and FM once each: as before.

Peak filter and CW Auto Tune (V1.98, both units; with an antenna, in CW):

86. Tune in a station. Hold CMP: the popup says PEAK and 80 Hz, the noise and the neighbours drop, and the station stays as loud as it was, or gets a bit louder because the
    AGC has less to do. When the popup has gone, the filter icon has a golden spike.
87. Hold CMP twice (off, on), and press it while the popup shows: 150, 40, 80 Hz. At 40 Hz there should be little ringing. Turn the dial by 50 Hz: the station gets quieter.
88. Wait until the popup has gone and press CMP: the compressor, as always. Hold CMP in USB: CW ONLY.
89. With the peak filter on, the CW decoder reads as before, also a station 80 Hz off.
90. FUNC, then hold A/B or another button you can spare: choose "CW Auto Tune", OK. Tune 100 to 200 Hz beside a station and hold the button: the dial jumps, and the station has the
    pitch of your sidetone. Hold again: 0 Hz. The same in CWR.
91. Hold the dial for RIT, turn it to about +100, and hold the button: RIT moves, and the dial does not.
92. On a free frequency: NO SIG. With a weak station: how weak may it be before it says so, compared with what you can copy?
93. Off and on: the peak filter is off, and its width is what it was. Both buttons still have what you chose.

Power On, Power Off and "dit dit" (V1.99, "Noise" V1.100; the pictures only need the head):

94. Switch off: the screen collapses to a line, then to a dot that fades, and the light goes out. Switch on: a line opens into the logo. The two technical lines above
    it are gone. Is it smooth? If it flickers or jerks, say which part.
95. Switch off with the CW decoder on, with RIT on, and with a different palette: what collapses is the screen as it was.
96. System menu, System: Power Off "Band fade" and Power On "Refit", off and on. The same with Power On "Noise": static clears, and
    the logo is in it. Then "Stock": BYE and the logo, as before. Set what you like best.
97. Switch on and press a key at once: the main screen comes early, as before.
98. System menu, System, "ON/OFF Beep": "dit dit". Switch off in CW and in SSB: two dits at your CW tone and speed, and nothing at power-on. "Enable" and "Disable" as before.
99. After this the settings are what they were: frequency, filter mode, peak filter width, battery type, sidetone.

Fast Dial and License (V1.101, the head only):

100. Turn the dial slowly and quickly: as always, because Fast Dial starts Off. System menu, Tuning: Low, then Medium, then High. Slowly it is as before; spun, it runs away.
     The digits below the step stay what they were. Which one feels right?
101. Spin past a station and turn back: the first click the other way is one step.
102. Hold the dial for RIT, or select a memory: nothing is faster there.
103. System menu, Transmit: License, choose yours. In CW go from 14.024 to 14.026 MHz as a General: amber, then white. A dashed red line is at 14.025, on the scope and in the waterfall. The same at the upper end of the band. License Off: no dashed line.
104. SPLT on, with the other VFO outside your segment: the small frequency is amber. With XIT on, the edge moves by as much.
105. On a broadcast band the frequency should stay white. If it is amber, the radio is set to transmit everywhere (a jumper inside); please say so.

Digital NR and Auto Notch (V1.102, both units):

106. Tune to a quiet spot in SSB. System menu, Noise: Digital NR, Low, Medium, High. The noise gets quieter each time, evenly, without bubbles or chirps. "N" shows at the top.
107. Listen to a voice and to CW with it on and off: as loud as before, only the noise is gone. Which strength do you like best?
108. FUNC, then hold a button of your choice: "Digital NR". Hold it: on and off. Press it while the popup shows: the next strength.
109. Auto Notch On, in LSB or USB. Tune across a carrier, for instance a broadcast station on 40 m in the evening: the whistle vanishes after a moment, and the voice beside it stays.
110. **Listen for crackles** with everything on: Digital NR, Auto Notch, NB, the notch, a span of 1.6 kHz. Does the waterfall still run smoothly? Then transmit and come back.
111. CW with Break-In and Digital NR on: the noise comes back between words as before, only quieter.

Voice messages (V1.105, both units). Listen first, and with Clean TX as you usually have it:

112. In LSB or USB: FUNC, then MODE left. "VOICE MESSAGE 1", EMPTY. Speak: the meter should reach amber at times, and not red. The microphone gain is in stock's menu.
113. Hold the microphone's PTT, say a CQ, let go: are the first and the last syllable there, and nothing of the key? Then with REC, and any key to stop. "NOT SAVED YET". PLAY: is it clear, about as loud as a station, and are the keys not in it? Say it again quietly: PLAY is quieter, and so is what goes out.
114. SAVE. "ONE MOMENT" for a second or two, in which the radio stands still, then "SAVED" and back to the main screen. Does everything run as before?
115. FUNC, MODE left again: "SAVED" with its length. QUIT. Nothing may transmit while such a page is open, with or without PTT. Hold PTT while it closes: it waits until you let go.
116. On a clear frequency: hold MODE left for a second. The message goes out and one hears it (the CW volume sets how loud). Listen on another receiver: is it like your live voice? Is its end complete?
117. Send it again and press the microphone's key in the middle: you are live at once, and the radio receives again when you let go. Again, with the paddle, and with any button: it stops.
118. On the page turn the dial: REPEAT AFTER 5.0s, SAVE. Send it: it comes again until you stop it.
119. In CW the same keys still send and edit the CW messages, and their texts are still there.
120. Switch off and on: the voice message is still there. **After the next flash of the main unit, please look whether it still is.**
121. If you use VOX: it must not hang on after a message.

Which firmware is it?

122. At power-on the name under the logo, G90 Refit or your callsign, is golden.
123. System menu, System, "Version": V1.126. Two numbers mean that only one unit has it. Press a knob: the Version page. Up to V1.145 it has a wait for the main unit, and calls that BASE and the head APP.
    V1.81 on one of them means that this unit still has stock, or a build from before these numbers.

Spans and grid:

124. Coming from V1.106 or before, the span is 48 kHz once. Turn it: 40, 32, 25, 20, 16, 12.8, 10, 8, 6.4, 5, 4, 3.2, 2.5, 2 and 1.6 kHz. Off and on: it is kept.
125. From 40 kHz on the amber line is on a line of the grid, in the middle, in every mode. At 8 kHz the lines are 1 kHz apart, at 4 kHz 500 Hz. Put a station on the
     amber line and turn the dial by that much: it is on the next line.
126. At 1.6 kHz turn RIT slowly: the light blue line and the passband move together, a pixel every 10 Hz, and the station stands still.
127. In CW with the filter in the middle the passband is as wide on the left of the line as on the right, at every span.
128. "Span Wide" (hold PRE, if you left it there): 48 kHz and back. The first time after an update from V1.106 or before it goes to 5 kHz.

VFO Scroll (system menu, Display), with an antenna, at 10 or 8 kHz span in CW:

129. It says Center. Turn the dial: all is as before, with slanted trails in the waterfall.
130. Straight: the dial stays in the middle, and the trails are upright while you tune, also the parts from before.
131. Push: turn the dial slowly over 50 kHz or so. The scope stands still with its grid, the passband with its lines moves, and 16 pixels from the edge it takes the scope along.
     The stations stay sharp while you turn, and what you hear is always under the passband. Turn quickly, too, and back.
132. Page: at the edge the scope jumps, the passband is in the middle again, and the new part fills within a tenth of a second. No bright row in the waterfall.
133. Push at 48 kHz: near the edge the outer part of the scope stays empty. That is what the receiver cannot hear from there.
134. With Push off the middle, transmit: the carrier is on the amber line, the scope does not move, and afterwards the picture is there again.
     Again with XIT at +300, and in split, with the other VFO on the scope and far away.
135. Change the band, the span, the VFO and the mode: the passband is in the middle or at least on the scope, and nothing old is left in the wrong place.
136. Push in SSB at 10 kHz and in AM at 32 kHz: the whole passband stays on the scope. SSB at 3.2 kHz or less has no room for that, so it works as Straight.
137. With NB and Digital NR on, at 1.6 kHz with Push: no clicks or dropouts while you turn, and the paddle feels the same.

The wide notch, one for each kind of mode (V1.109, both units):

138. The first time after the update the widths and "N FOLLOW" are the ones you had. The pitch starts at 200 Hz above the CW tone, or at 1000 Hz.
139. In SSB with a loud station 2 kHz or so up, at 5 kHz span: NOTCH ON, "N WIDTH" 500 or 700 Hz, and put it on that station with "N PITCH". The gap is as wide as
     the number says, the other station is gone or faint, and the wanted one no longer drops when the other one speaks. Try 1000 and 1500 Hz: how much of the wanted voice is left?
140. "N PITCH" down to the lowest with 1500 Hz: the gap ends at 0 Hz, on the dial's line, and does not go on over the other sideband.
141. Leave it on in SSB and go to CW with MODE: no gap there. Switch it on in CW, too, 100 Hz wide. MODE through all of them: each has its own, and SSB still has the wide one.
142. With "N PITCH" open press MODE: the number changes to the one of that mode.
143. In SSB set "N FOLLOW" to OFF, in CW leave it ON. Tune: in SSB the gap stays in the passband, in CW it stays on the carrier.
144. Off and on: all are off. Switch each on: its width and pitch are the ones you had set, also on another band.
145. With 1500 Hz, NB, Digital NR and a span of 1.6 kHz: no clicks or dropouts. Send a CW message: the notch is there again afterwards.

The menu with topics (V1.110, the head only):

146. Hold FUNC. Turn any knob, and read what it says about each topic. Press the knob or OPEN. Turn the dial through the settings: it stops at the ends
     of the topic. PREV and NEXT go to the topics whose names are at the top. EXIT, then EXIT again. Hold FUNC: it opens where you left it.
147. Change something and close the menu with FUNC: it stays, without SAVE. Off and on: it still does.
148. PIN three settings from different topics: a star on each. Go to Favorites: all three, in that order. Change one there, and look at it in its topic. UNPIN
     one. Off and on with POWER: the others are still pinned.
149. Read the help of every setting. Which one does not tell you what you wanted to know? Which one is wrong?
150. Noise: Notch On, then turn "Notch Pitch" with a whistle in the passband until it is gone. Close the menu and hold NB: the popup has the same
     values. The other way round, too. The amber line in the menu names the button. Give NB something else (Buttons), and the line is gone.
151. Peak Filter in CW: On and off in the menu, and the golden spike in the filter icon comes and goes when the menu is closed.
152. The usual things once more, because the head's memory is laid out anew: CW messages, voice messages, all pictures at power-on and off.

Everything in the menu (V1.111, the head only):

153. Go through Receive, Noise, CW, Voice, Transmit, Tuning and Display. Is there a setting of a button or knob that you miss? For some of them, press the
     button that the amber line names: it has the same value. Change it there, and look in the menu.
154. While you listen, change AGC, PRE/ATT, RF Gain, Squelch and Digital NR in the menu: you hear it at once. CW Tone and CW Volume sound their test tone.
155. Filter Mode Simple: with the dial go on to Filter Width, Center, Low and High and change each: the others follow, and you hear it. In CW they are
     the pitch that you hear. Filter Mode Stock: "---".
156. RIT and XIT: press the dial, turn it, press it for the next digit, and so on until the bar is white again. The lines on the scope are where they belong when the menu is closed.
157. CW, CW Message: choose each of the four with VOL, press VOL, change something, SAVE: back in the menu it shows the new text. QUIT does not change it. The same with
     Voice Message in SSB, with PTT and PLAY. Close the menu and send one with the button that the amber line names.
158. PIN the settings you use most, for instance Speed, Filter Width, Power and CW Message. Is Favorites now quicker than the buttons?
159. Power and VOX in the menu do what they say. Tuner On and Off as with the button.
160. AM and FM: "Notch On" has a mark on each side of the carrier in AM, none in FM. With "License" on, near the end of a segment, FM turns amber earlier than AM.

The knobs in the menu (V1.112, the head only):

161. In CW, mark Speed with the dial. Turn VOL, then the filter knob: the speed changes at once, and the bar stays white.
162. Press the dial: only the value has a bar now, a green one. Turn the dial: the speed changes. Press it again: the dial goes through the settings.
163. The same with EXIT in place of the second press. EXIT once more: all topics. And again: the radio.
164. Turn the dial fast to the end of a topic: it stops there. PREV and NEXT for the others.
165. A press on Compressor flips it, a press on AGC lists the four choices. EXIT there: nothing has changed.
166. Is a click of the dial for each setting right, or does it go past the one that you want? Do VOL or the filter knob change something by themselves when nobody touches them?

Settings for each VFO (V1.113, the head only):

167. System menu, Tuning, "VFO A/B Split": Off. A/B changes the frequency, the mode, PRE/ATT and the AGC, and nothing else, as always.
168. Set it to Basic. On VFO A set a RIT, a narrow span and a narrow filter, then press A/B: B still has what both had before. Set something else there and go back and
     forth a few times. Filter icon, scope and the RIT sign are right at once, and there is no click or burst of noise that Off does not have.
169. Volume, CW tone, speed and power stay the same on both.
170. With split on, and both VFOs on clear frequencies: set XIT, and the amber line is on the other VFO's frequency plus XIT. Split off: XIT is that of the VFO you listen on.
171. Set it to Full. Notch On on VFO A, Digital NR on VFO B, the noise blanker on one of them, another tuning step: each stays where it was set.
172. FUNC, A/B: now B is like A in all of that. (Press FUNC again, it stays on.)
173. Switch off and on: both VFOs have their settings, and notch and peak filter are off.
174. Is the choice right for you: is something shared that you would like to have separate, or the other way round?

The decoder and our own keying (V1.114, the main unit only):

175. CW, Break-In Off, no antenna, "CW Decoder" on: send a few words, then wait two seconds. Each letter is in the line once, and nothing follows the last one.
176. The same with single letters and two seconds between them, slowly and fast, and with a loud and a soft CW Volume.
177. The same with a message from memory, and with Break-In On.
178. With the antenna, on a frequency with a CW station: key a few words with Break-In Off while it sends. Its letters are not between yours, and
     about a second after your last letter it is in the line again.

CW Volume (V1.115, both units):

179. Before you change it: your keying is as loud as before the update. The menu shows percent now: 14 % for stock's 1 and 50 % for stock's 10.
180. Turn "CW Volume" down slowly: each click is a little quieter, down to a whisper at 5 %, and then Off. Turn it up again from there: no click or burst, and 100 % is as loud
     as stock's 15 was. (Carefully with phones.)
181. Key with a paddle while you turn it: the tone gets louder and quieter without clicks. With Break-In on as well.
182. Which percent is right for the room? Can you still hear 5 %, and would you need anything quieter?
     Does 25 % sound about half as loud as 50 %?

Switching on and off (V1.116, both units):

183. "Power Off" on CRT, no antenna or a quiet band, the volume up: hold POWER. The noise stops, the radio clicks, and the screen collapses, all at once. Is it so, or
     does one of them come early or late?
184. The same with "ON/OFF Beep" on "dit dit", and on Enable: the sound is played to its end, then the click and the collapse.
185. Off and on a few times, also at once after the screen is dark: the radio comes back as always, with all its settings.
186. "Power Off" on Band fade and on Stock: as before.
187. "Power On" on "Fade in": the light comes up with the logo, to the brightness that "Backlight" says. Is it too fast or too slow?

Start-up screen (V1.117; the head is enough if the main unit has V1.116):

188. Power on: G90 Refit in gold under the logo and the version in grey below it. With a callsign saved in the radio: the callsign in gold, and G90 Refit with the version below.
     Is there time to read it, and does it look right?
189. The screen goes dark softly, and the main screen comes up softly. It has the right voltage and a live spectrum from the first moment that it can be seen. Is the fade too slow or too fast?
190. The same with each choice of "Power On", and with "Backlight" low and high. In the end it is as bright as before.
191. Hold any key while the logo is there: it goes on at once, without the fade. FUNC held still asks "Main Reset"; answer NO.

Full power from the first dit (V1.118, the main unit is enough; CW, 20 W, so make it short):

192. Switch the radio off and on. Send one dit, slowly after it a few more, and watch the power meter or a meter in the line: the first is as strong as the others. Up to V1.117 the
     first eight came up one by one.
193. The same after changing the power to 5 W and back, after going to USB and back, after holding TUNE, and on another band.
194. Set 5 W after sending at 20 W: the first dit must not kick above 5 W.
195. Listen on a second receiver, if there is one: the first dit sounds like the others, without a click.

Faster break-in (V1.119, both units; with an antenna and a band that one can hear; Break-In on):

196. System menu, CW: "BK Delay" has 0 ms and 50 ms now. 50 ms is what stock's 0 did, and a radio that had 0 shows 50 ms after flashing. "RX Delay" is 53 ms.
197. Leave both as they are and send with the paddle: everything sounds and feels as before. On a second receiver or with a wattmeter the first dit of a word is as long as the others.
198. "BK Delay" 0 ms, paddle at your usual speed: the band is there sooner after each letter, and no element is cut short or clicks. The relay switches once a letter, as before.
199. The same with a straight key or the bug: now the radio goes to receive after every element, at any speed. Is the relay a nuisance? Then 50 or 100 ms is better for the bug.
200. "RX Delay" from 53 ms down, step by step to 20 ms, with some letters at each: at which one does a thump or a click come with the sound, if at all? Stay one step above it.
     The same on another band and with the preamp on.
201. At 20 ms, watch the S-meter and the scope after sending: no jump and no line in the middle, as with 53 ms.
202. KEY five times: the small window has the same choices for "BK Delay" as the menu, and the dial changes them.
203. A CW message (hold MODE or BAND) with "BK Delay" 0 ms: the relay stays closed within a letter.
204. Switch off and on: both settings are still there. USB with PTT: nothing is different after letting go.

A key in the side jack (V1.121, both units; try it with Break-In off first: then nothing is sent). Have the key unplugged when you switch on. CAT is off while the jack is set to a key, and a computer
cable in it could then key the transmitter:

205. to 208. were about a page for tests, which is gone again. Plug the key into the jack on the side of the head, the one for flashing.
209. "Side Jack" to Paddle, then plug the paddle in: each paddle sends the same as in the jack on the back, also after changing "Key Type" from Paddle L to Paddle R.
210. Send a call or two at your usual speed, with Break-In on and off: the rhythm is as on the back. On a second receiver no element is short.
211. A key in each jack, one after the other and then both at once: two paddles work as one.
212. "Side Jack" to Straight, with a straight key or the bug: it sends with Contact 2. Try the paddle on the back in between: it still sends dits and dahs by itself.
213. Hold MODE or BAND for a CW message and touch the key at the side: the message stops at once.
214. Pull the plug out while the key is down: the transmitter stops.
215. Switch off and on with the key plugged in, but not pressed: it works, and "Side Jack" is as you left it.
216. Unplug the key and set "Side Jack" to CAT. If you use CAT: it works again. So does flashing the head, with any setting.

Sun and battery (V1.122; only the head is new, the main unit has the new number. All three are off after flashing):

217. System menu, Display, "Daylight" On: the menu turns to dark on light at once. EXIT: so has the main screen. Go through CW, SSB, a menu, the message editor and the
     lists: nothing is left dark, and everything can be read.
218. Take it into the sun, "Backlight" 100 %: is it easier to read than the dark screen? Try some palettes. All show stations dark on a light waterfall now.
219. The waterfall and the dial run as smoothly as before, also with the decoder on.
220. Switch off and on: the start is dark as before, and then the light main screen comes up. The CRT picture collapses from the light screen, in a black tube.
221. "Dim After" 15 s, and take your hands off: after 15 s the light goes down within a second. Turn the dial by one click: it is bright at once, and the frequency has moved.
     The same with a button (it does what it always does), with the microphone's PTT or the key, and while the menu is open.
222. LOCK still goes through its steps of brightness, also right after the light was down.
223. "Low Batt Power" in System, below "Battery": 5 W. To see it without an empty battery, set "Battery" to Lead-acid with the supply at 11.7 V or less, if yours can be set
     (not below 11 V). After about 8 s of receiving the voltage is red, and a window says LOW BATT, MAX 5W. POW shows 20>5W if it is set to 20.
224. Send a dit: the meter shows no more than 5 W. Bring the supply back to 13.8 V: the voltage turns white, and the full power is back.

CW Focus (V1.123, both units; off after flashing. Low power on a clear frequency for the checks that send, or Break-In off where it says so):

225. System menu, CW, "CW Focus" On, then EXIT in CW: the new screen. Go to USB: the usual one. Back to CW and CWR: the new one again. Menus and lists look as before.
226. Sit where you operate: can you read the text, the tiles and the numbers? The spectrum moves smoothly, and the dial feels no slower than before.
227. Let the filter knob set the filter and turn it: the corner at the top right has the width and both ends in Hz, and the filter's lines move in the waterfall.
228. Turn the volume. Press POW, KEY and the others with a small window and turn the dial: each is in the corner, with a bar if it has a range, and the waterfall and the S-meter stay free.
229. Tune slowly over a CW station: the mark on the line below the frequency goes towards the middle, and says TUNED when the pitch is your CW Tone. Turn away by one click: it follows at once.
     Between stations it is empty. If it jumps about on a real band, tell me when.
230. RIT, then XIT, then both: one tile, and the numbers below the signal strength. Split: SPL, and where it sends.
231. Switch NB, NR, PRE, the peak filter and the notch on and off: a tile comes, turns green, and is dimmed when it is off again. LOCK, ATT and AGC off are amber.
232. Break-In off: send with the paddle. Your text comes in amber, each character once, also EE and TTT. A word that does not fit goes to the next line as a whole.
233. With Break-In on, at low power: the same, with power and SWR in place of the signal strength. After it the received text goes on in its own colour.
234. Follow a contact for some minutes: is anything doubled or missing that the old screen would have had?
235. Tune the antenna: a card says so until it is done. Choose a memory and save one: the usual screen is there for that time, then the new one comes back.
236. "VFO Scroll" on Push or Page, "License" and "Daylight" with it: stations stay straight lines while the dial turns, the red dashes are there, and it can be read in the sun.
237. Switch off and on in CW: the picture that collapses is the new screen, and it is there again after the start.
238. "CW Focus" Off: everything looks as it did in V1.122.

New space on the scope (V1.124; the main unit is enough):

239. "VFO Scroll" on Push. Span 4 kHz, then widen it to 8 kHz, and turn the dial by some 10 kHz in one direction: the waterfall fills up to the edge, and stays filled when you stop.
     Do it five times or so, also with 1.6 to 5 kHz, and with Straight and Page. Before, about every second time the new part stayed black.

Stuck key and PTT (V1.125, both units. After flashing they are on: 10 s and 10 min):

240. System menu, CW, "Stuck Key" 5 s, and Break-In off, so that nothing is sent. Hold the straight key or the bug down: after 5 s the tone stops, and a window says KEY STUCK. Let go and send on
     as usual. The same with each side of the paddle.
241. Send for some minutes the way you always do, also long rows of dits with the bug: the window never comes.
242. Hold the key down and switch the radio on: no tone, and the window. Let go: it works. The same with a key in the side jack, and with PTT: PTT STUCK.
243. Hold the key in one jack down until it is ignored, and send with the one in the other jack.
244. Break-In on, 1 W, a clear frequency: hold the key down. The transmitter goes off after 5 s. Give your call.
245. Transmit, "TX Limit" 1 min. USB, 1 W, Mic Gain 0, and do not speak: so hardly anything is sent. Hold PTT: after 50 s a window counts down from 10, then the radio receives, and TX LIMIT STOPPED
     stays until you let go. Press PTT again: it transmits, and a short press shows no window. Set Mic Gain back.
246. With digital modes: a normal transmission is not cut. WSPR needs 2 min or more.
247. Set both to what you like. Off is stock's behaviour.

Break-In (V1.126, both units; low power on a clear frequency for 249 to 251). Xiegu's manual calls it QSK, and BK Delay QSK Time:

248. System menu, CW: "Break-In" and "BK Delay" are there, with the choices that you had as QSK and QSK Time. KEY four and five times, and A/B held: the windows have the new names, too.
     In CW Focus the first icon says BK.
249. CW, Break-In Off, hold the microphone's PTT and send with the key: you transmit, and stay on the air between the letters. Let go of PTT: you only hear the tone again. From V1.119 to V1.125
     nothing went out while PTT was held.
250. The same with Break-In On, and let go of PTT in the middle of a word: the rest of it goes out, too.
251. Break-In On without PTT: everything is as before.

Tuner (V1.131, both units). Tuning transmits 5 W, as it always did, and TUNE does not look at the band limits: look at the dial first. Listen, choose a clear frequency, and give your call:

252. Hold TUNE on a band where the antenna needs it. TUNING... is there for half a second or so, and then the radio receives. Send something at low power: is the SWR as low as before, or lower?
253. Hold TUNE there again, and once more after switching off and on: the same. A short press of TUNE only puts the tuner in, with what is saved.
254. Try all bands that you use. Where is it worse than before, or takes more than a second?
255. and 256. were about a page for tests, which is gone again.
257. CW Focus: the card ANTENNA TUNER is there as long as it tunes.

More of V1.130:

258. With an antenna that does not match, tuner off, 5 W on a clear frequency: the SWR on the screen should agree with another meter, from about 1.5 up. After TUNE it is 1.0. In CW it stays between the elements.
259. Your paddle: send the way that gave extra elements. System menu, CW, "Key Debounce" is for paddles, too, now: if some are left, try 8 or 10 ms. And is anything missing when you are quick?
260. Tuning, "VFO A/B Split" on Basic: another volume on each VFO, and A/B: the volume and its bar change at once, also after switching off and on. In CW Focus the corner does not show it.
261. "VFO Scroll" on Push, span 32 kHz: turn down by 30 kHz. The scope is full from edge to edge, and stays so. The passband stops earlier than before, about 34 pixels from the edge. At 48 kHz it hardly leaves the middle.

If it finds no match, a small window says so, and what was saved before stays. Do not take the antenna off to see that: tuning without one is hard on the transmitter.

V1.132 (the head is enough; the main unit only has the new number):

262. "License" on, CW Focus, and the end of a segment in view: the red dashes stand still, also while you tune past them.
263. On the usual screen, transmit at low power on a clear frequency: "SWR 1.3" or the like above the bar, and only "SWR" again some 2 s later.
264. System, Version: both units say "local" with six digits, the same ones.

V1.133 (both units). It transmits 2 W, so listen on the band first, and give your callsign:

265. Hold POW: a page for 10 m or whichever band the dial is on. Nothing is sent yet. PREV and NEXT go to the other bands and to "All bands".
266. SWEEP on the band of the antenna: TX in red for about a second, then the curve. Compare the SWR at the top with what the meter shows when you transmit on that frequency.
267. Press SWEEP again: the curve should look the same.
268. SWEEP on "All bands" (press the dial, or PREV and NEXT): ten tiles in some 9 s. Any key ends it.
269. EXIT: the dial, the mode, the tuner and the volume are as before, and scope and waterfall go on.
270. With "License" set to your class, the curve has a gap where you may not send.
271. Transmit, "SWR Sweep": a press of a knob opens the same page, and EXIT leads back to the menu.
272. TUNE still tunes as before.

V1.134 (both units). On a clear frequency, and with your callsign:

273. POW, then turn down: ... 2, 1, 0.5W, 0.2W, 0.1W, and no further. Transmit, "Power" in the menu has the same steps. Off and on again: it is still there.
274. 5 W, some dits, and then 0.5, 0.2 and 0.1 W with some dits each. If you have a second receiver, WebSDR or a friend who hears you: 10, 14 and 17 dB weaker than at 5 W.
275. On that receiver, at 0.1 W: is there anything but your signal, a carrier while the key is up, hum, a hiss around it? That cannot be calculated.
276. Back to 5 W: full power at once, and no more than before.
277. CW Focus: at 0.2 W it shows "0.2W" while you send, and no SWR.
278. FT8 or voice at 0.5 W, if you use them.

V1.135 (the head is enough if the main unit has V1.134; it only has the new number):

279. System menu, Tuning: the setting is called "VFO A/B Split" now, with Off, Basic and Full, and it is still what you had set. Is it clear what each of them does?
280. On Full: "VFO Scroll" on Push for VFO A, then A/B, and Page or Center for VFO B. Each keeps its own, also after switching off and on.
281. The VFOs on two bands, A/B a few times: the waterfall begins anew with Straight, Push and Page, and nothing of the other band is left in it.
282. On Off or Basic, VFO Scroll is the same for both, as before.

V1.136 and V1.137 (both units, for the SWR after TUNE):

283. CW Focus: FUNC, LOCK and turn the dial. The corner has the span in place of the signal strength, and the waterfall is free. 0.75 s after the last click the signal strength is back. Is that right?
284. Turn the dial again within 15 s: the span changes. Press the dial, or wait 15 s: the box is around a digit again, and the dial tunes.
285. The same with POW, KEY, RIT, the filter knob, and what you have on the volume knob. RIT and XIT are green in their row for that time. Is something hard to read in the small corner?
286. Something on the volume knob (hold VOL), wait until its name is gone, then hold A/B or another button with a window, and turn the volume: it changes the volume.
287. TUNE with an antenna that it can match: for 2.5 s the SWR in green and MATCHED, in CW Focus and as a small window on the usual screen. Does another meter agree, and is it long enough?
288. TUNE where the antenna cannot be matched, if there is such a band: NO MATCH in red, with the best SWR that it could get.

V1.138 (the head is enough if the main unit has V1.137):

289. CW Focus: press the filter knob and wait. The corner has the filter as long as you do nothing else, and the width at the top blinks. Too much, too slow, or right?
290. Turn the volume while the filter is there: it comes back after a moment. Turn the dial: the signal strength is back, the width at the top is steady, and the knob still sets the filter.
291. On both screens: press the filter knob, then POW, and wait 20 s. Turn the filter knob: it sets the filter, and the frequency stays. Hold the knob: now it is for User define again.

V1.139 (the head is enough if the main unit has V1.137), all without CW Focus:

292. Send a few words of CW at low power: TX in red at the top, in the middle of the signs. Between words it stays as long as Break-In keeps the radio transmitting. Does it flicker, or bother you?
293. System menu, Receive, Squelch: turn it up until SQL is there, at the top. Transmit: TX instead. Receive: SQL is back.
294. POW, KEY, NB, the filter and the volume: is the small window easy to read from where you sit, and does the bar help?
295. System menu, Tuning, Dial Returns: 3 s. Press POW and wait: the dial tunes again after 3 s. Back to 15 s, press POW, and send: 3 s after the last turn of the dial it tunes again.
296. RIT and XIT, one and then both: the box R is light blue as its line, X amber. A strong signal behind the numbers: can you read them?
297. 40 m or 80 m: the zero in front is grey. Is it too dark, or too bright? Then the same with Daylight.
298. Press the filter knob: its label is on light blue until you hold the knob.

V1.140 (the head is enough if the main unit has V1.137):

299. Hold POW, SWEEP, EXIT, without CW Focus: nothing of the page is left on the screen.
300. CW Focus: hold VOL, set something, and wait. The name goes together with the value.

V1.141 (the head is enough if the main unit has V1.137):

301. System menu, Display: VFO Scroll on Push, Recenter on 3 s. Tune until the passband is near an edge, and let go: after 3 s it glides back to the middle, and the trails with it. Is it smooth, and is it slow enough?
302. Turn the dial while it glides: it stops at once. Which time is right for you, 3, 5 or 10 s?
303. The same with Page, and in CW Focus.

V1.142 (the head is enough if the main unit has V1.137):

304. Hold POW and SWEEP: is the curve easy to read, and do the frequency and the SWR at the top say what you want to know first?
305. Turn the dial: the cursor goes along the curve, and the radio stays on its frequency. Does it go fast enough across the band?
306. Press the dial: all bands. SWEEP, then turn the dial to a tile and press it: that band opens. Press again: back.
307. The same with Daylight.

V1.143 (the head is enough if the main unit has V1.137):

308. Daylight on, in real sun if you can: is the waterfall white with dark stations, and is the trace of the scope easy to see? Look at a weak station that you can just hear.
309. System menu, Display, Contrast: with Daylight it says High. Try Medium. Daylight off: it says Stock there, and has a choice of its own. Try High on a noisy band and on a quiet one.
310. CW Focus: do weak stations show better in the waterfall, also with Stock?

V1.144 (the head is enough if the main unit has V1.137):

311. All of the head's code has been compiled in another way, and should do the same. Use it as always for a while: knobs, menus, both screens, sending CW, switching off and on. Is anything slower or different?

V1.145 (the head is enough if the main unit has V1.137):

312. A click of POWER: the screen is off. Hold POWER: the radio switches off, and the screen stays dark (V1.147).
313. A click of POWER, then a click of another key, or a turn of a knob: the screen is on again, and the radio stays on.

V1.146 (the head is enough if the main unit has V1.137):

314. System menu, System, Version, and press: both versions are there at once, and behind the main unit's the commit is written letter by letter. Is it easy to read, and is the wait all right now?

V1.147 (the head is enough if the main unit has V1.137):

315. The Version page again: are the larger numbers and the two small lines beside them right?
316. Daylight, outside if you can: small orange letters, such as "Button: POW" in the menu, XIT, or your own text in the decoder's lines. Can you tell them from black ones at once?

The web flasher, with V1.149:

317. Open the page and drop Xiegu's download on it as it is. It should show a check mark for the main unit and for the head unit. Then "Flash my G90".
318. Main unit, exactly as the page says: does it notice the radio by itself when you press POWER, and do the steps and pictures fit what you see on the radio?
319. Head: release VOL when the page shows "Erasing". Does the page say so soon enough?
320. System menu, System, Version: the same number for both units.
321. "Go back to stock 1.81" with both units, then Refit again. Which of your settings, messages and favorites are still there?
322. Something that goes wrong on purpose, once: start the head without holding VOL. The page should say that the radio started normally, and go on when you try again.
323. If you have another computer or browser, Firefox or Windows above all: does the page find the cable?

V1.148 (the head is enough if the main unit has V1.137):

324. Switch on: the logo of G90 Refit, your callsign, and the version. Is the logo sharp, is REFIT easy to read on its side, and are the gold and the white right on the real screen?
325. System menu, System, Power On: "Refit" puts the logo together piece by piece. Try the others, too. Does all of it stay long enough?
326. CW Focus with the decoder on: the text is one thin line now. Send something and listen to a station: yours is amber, the other one green. Is it large enough to read while you operate?
327. System menu, CW, Decoder Style: Big, and back to Thin. The text is still there after each change.

V1.149 (the head is enough if the main unit has V1.137):

328. After flashing, the callsign is gone once more. Enter it, switch off and on: it is there. Then flash the head once again, with the same file: the callsign is there without entering it.
329. Delete the callsign in its editor, switch off and on: only the logo and the version.

V1.150 (both units; it should look and sound exactly like V1.149):

330. The usual screen on a noisy band: turn the dial quickly, then the filter knob. Does the scope go along more smoothly than before? Do its colors look the same, with the see-through area under the curve and the passband?
331. System menu: go through a few topics. Is every help text complete, without strange letters? Hold FUNC, then MW: the list says what each choice does.
332. Listen for a while in CW and SSB, with and without Digital NR, Notch and Peak Filter. Send some CW with the paddle: the sidetone begins and ends as softly as before.
333. CW Focus: the waterfall, the red marks at the ends of the license, and the text at the bottom.

V1.151 (the head is enough if the main unit has V1.137). Turn the radio off with POWER for these, and leave the DC cable connected unless a check says otherwise:

334. Flash both units by the new steps on the page. Does POWER turn the radio off every time, also between the two units? If not, what is on the screen?
335. Enter the callsign, then flash the head again with the same file: the callsign is there. The CW messages and the Favorites are, too.
336. Turn the radio on, wait until the main screen is there, and pull the DC cable. Connect it and turn the radio on: are the callsign, the Favorites and CW Focus as before? If the Favorites are gone, the power does not last until
     our settings are written, and they need a better place as well.
337. Pull the DC cable as in 336 and then flash the head: the callsign is there.
338. Change one of the CW messages, delete the callsign, turn the radio off and on: no callsign, and all messages as they should be.

V1.152 (the head is enough if the main unit has V1.137):

339. After the first start wait 10 seconds, so that everything is in the new place once. Then change VFO Recenter, CW Focus and a favorite, close the menu, and pull the DC cable at once. All three are as you have set them.
340. The same with the menu still open, 4 seconds after the last change.
341. Move the notch with the knob, wait 6 seconds, and pull the DC cable: the pitch is still there. The notch itself is off, as always after power-on up to V1.153.
342. Set the filter knob to an unusual width, tune to another frequency, wait 10 seconds, and pull the DC cable. Is the frequency the new one or an old one? And the filter? That tells how far the emergency save gets: the frequency is at
     its beginning, the filters at its end.
343. In normal use: does anything stand still for a moment that did not before, such as the picture when you close the menu?

V1.153 (the head is enough if the main unit has V1.137):

344. If License is set when you flash: the radio does not ask, Country is USA, and License is as before.
345. If License is Off when you flash (set it to Off in V1.152 to see this): the radio asks for the country when the main screen is there. Is the text readable, and does it come at a good moment, after the fade?
346. Hold POWER while the list is open: the radio turns off. Turn it on again: it asks again. Choose the country and the license, and turn it off and on: it does not ask, and both are as you have chosen them.
347. System menu, Transmit: set Country to Germany. License is Off, and the choices are Class N, E and A. Set Country to USA again: your license is back.
348. UK and Full, USB, near 5.3 MHz, span about 50 kHz: a dashed line at each end of the segments. Do not transmit there.

V1.154 (the head is enough if the main unit has V1.137):

349. Turn the radio off with POWER before you flash. After the first start, are all settings as before?
350. Change Key Type and Iambic Mode with the KEY button, wait 2 seconds, and pull the DC cable. Both are as you have set them.
351. The same, but pull the cable at once after the last press. If the last change is there, too, the power lasts long enough for the last words. If not, only that last change is missing.
352. Pull the DC cable: does the screen go dark and stay dark? The logo must not appear for a moment.
353. Tune to another frequency and pull the DC cable at once. Then wait 40 seconds on a new frequency and pull it again. The second frequency must be there. The first one depends on 351.
354. Turn Notch and Peak Filter on, turn the radio off and on: both are on, and the notch is at the same place on the scope.
355. Does POWER turn the radio off as fast as before?
356. In normal use: does anything stand still for a moment that did not before? That could be a second after you change something.

V1.155 (the head is enough if the main unit has V1.137):

357. CW, FUNC and MODE left for the editor. Turn the volume knob: the cursor moves through the text, as with the filter knob. A press goes to the end, another one to the start. QUIT: the volume is what it was.
358. Key `CQ DE KF1BER K`. Go back behind the 1, DEL, wait a few seconds, and key a 1: no space comes with it. Then the same for a missing letter, without DEL.
359. Go to the end, wait, and key another word: it has its space. Go behind DE, and key a word: is it easy enough to get the two spaces right there?
360. FUNC, and do nothing: its light goes off after 5 s. FUNC, LOCK, and turn the dial for a while: FUNC stays on, and the second press of LOCK is still the averaging. 5 s after the dial tunes again, FUNC is off.
361. FUNC, wait 4 s, and hold the dial: it is XIT, not RIT.
362. System menu, System, De-FUNC: Off. FUNC stays on. Back to 5 s, turn the radio off and on: it is still 5 s.
363. The settings have a new order. Are the Favorites the same as before? Is something not where you look for it first?
364. Display, Span: what does the amber line say? Choose Span for the filter knob, then for the volume knob, then for none of them, and look again each time.
365. Filter Mode on Simple, and look at Filter Width and Filter Center: the amber line names the filter knob, and it is right. The same with Edges, Filter Low and Filter High.

V1.156 (the head is enough if the main unit has V1.137):

366. Choose Squelch for the filter knob, and look at Squelch in the menu: "Filter knob: turn it". Leave the menu and turn it. Then press the knob, so that it sets the filter, and look again: "Filter knob: hold, turn".
367. Filter Mode on Simple: do what the amber line of Filter Width says, and then that of Filter Center. Is it right each time, also after you have pressed the knob a few times?
368. FUNC, PRE: a list opens, with "Not set" at the top. Choose Low Power. FUNC, PRE again: it does it at once, and the light of FUNC goes out.
369. FUNC, hold PRE: the list for holding PRE. NEXT: the one for FUNC and PRE, and back. EXIT.
370. FUNC, VM: choose CW Focus. FUNC, VM again: on and off. FUNC, hold VM: the list, to choose something else. Hold VM alone: the callsign.
371. A short press of VM still goes to the memories and back, and PRE is still the preamp.
372. Low Power on a button, with your usual power set: 1 W and back. The small window and POW say the same. On the air with 1 W, on a clear frequency: does the meter agree?
373. Low Power is on: turn the radio off, disconnect DC, and turn it on again. The button still goes back to your usual power.
374. Daylight on a button, and CW Focus on another one, in CW and in USB: is the screen complete each time, and does the window say ON or OFF?
375. Split on a button: the same as FUNC and AGC. Turn it off again before you transmit.
376. Favorites on a button: your page opens. FUNC closes it.
377. Notch Pitch on a knob, with a whistle or a carrier: turn it. The notch is on with the first click, and the mark moves on the scope. Is it easier to find the whistle than with the NB button?
378. Mic Gain on a knob: the number is that of FUNC and POW.
379. Turn the radio off and on: the functions of 368 to 378 are where you have put them.

V1.157 (the head is enough if the main unit has V1.137):

380. Notch Pitch on the filter knob, and a whistle: turn it until the whistle is gone. Hold the knob: "NOTCH OFF", and the whistle is back. Turn it one click: the notch is on again, at the same place.
381. The same on the volume knob: hold it, turn it, and press it. The knob sets the volume, and the notch is still on. Hold it 2 times: the notch is off, and the knob sets the volume.
382. With the notch off, hold the filter knob: its list opens. With the notch on: FUNC, and then hold the knob.
383. Look at Notch in the menu, with the notch off and on: is the amber line right each time?

V1.158 (the head is enough if the main unit has V1.137). The usual screen unless it says CW Focus:

384. The scales: while you receive, the one for power and the box for the SWR are gray. Is the gray easy to see, and does it not disturb? Do the same with Daylight on.
385. Transmit on a clear frequency: power and SWR get bright, and the scale of the S-meter gray. With Break-In, send a few words: nothing may flicker between the dits. 2 s after the last one the gray is back.
386. Turn on the attenuator, the lock and split, and set AGC to off: all of them are amber. Break-In off: CW is amber, not red. Turn split off again.
387. Press POW 2 times, KEY 6 times, FUNC and KEY 2 times: every window has the name that the menu has. Are SWR LIMIT, MIC INPUT and DAH RATIO, which have a narrow space, easy to read? KEY TYPE has tall letters.
388. Tune to 13.500 MHz and press PTT for a moment: OFF BAND and NO TX in the small window, nothing on the scope, and nothing is transmitted. In CW Focus: a card OUT OF BAND.
389. CW Focus, FUNC and A/B: A=B in the corner for a moment. VM without a saved memory: a card MEMORY, EMPTY.
390. CW Decoder on: send something. Your own letters are amber, those of the others have the color as before.
391. Hold VM: the page for the callsign. Change it with the dial, and with the paddle, in CW and in SSB: the paddle does not transmit there. SAVE, and turn the radio off and on. EXIT without SAVE changes nothing.
392. FUNC and MODE left, in CW and in SSB: both pages have the same look, with EXIT at the right.
393. MW, to save a memory: a free one says EMPTY. Turn the dial to one that is in use and back.
394. Hold the filter knob until the list opens: "Filter knob" is its title. Hold MW after FUNC: "Hold MW".
395. If there is no Favorite: the page says so in its middle. Do not delete yours for this.
396. Daylight: hold PTT with low power. TX is white on dark red.

V1.159 (the head is enough if the main unit has V1.137):

397. Press FUNC and do nothing: its light winks, 1 s on and a moment off, and goes out after the time of De-FUNC. Is the wink easy to see, and is it not annoying?
398. FUNC, POW: the light is steady as long as MIC GAIN is there. Do the same with FUNC and KEY, VOL, and LOCK. When the window closes, it winks again until De-FUNC.
399. FUNC, A/B: A=B is done at once, and FUNC is still on, so its light winks.
400. FUNC, hold VOL: the light is steady while the list is there, and off when you leave it. The same with FUNC and MODE in CW.
401. FUNC, hold the filter knob, EXIT: FUNC is off.
402. Set De-FUNC to Off: FUNC winks until you press it again. Then set it back.
403. With a busy band on the scope, is the wink even?

V1.160 (the head is enough if the main unit has V1.137):

404. Menu: go through a few topics. Is it clear at once what is gray, green and amber below the settings? No sentence goes from one color into the next, and the amber line is always the lowest.
405. Filter Mode, AGC, Battery: open the list and turn. The gray line stays, and the green one says what the marked choice does.
406. What is off is gray at the right side. Is it still easy to read in daylight?
407. BK Delay at 0 ms: press the dial, and turn it. The value changes. Up to V1.159 the press did nothing there.
408. Usual screen: the other VFO is gray. Turn on split: it is white at once. A/B: the large one is always white.
409. Press POW: the box around the tuned digit is gone while the dial sets the power, and comes back when the dial tunes again.
410. RIT, and XIT with it: two rows in words below the signal strength, blue and amber. With XIT alone it is in the upper row.
411. VM without a saved memory: MEMORY and EMPTY in the small window, and nothing blinks. Do not delete yours for this.
412. FUNC and MODE left with an empty CW message, or hold MODE left: MEM 1 and EMPTY are amber.
413. FUNC winks for 50 ms now, half as long as in V1.159. Can you still see it at a glance? With a busy band on the scope: is it even? Hold VOL after FUNC, or open another page: the light is steady there.
414. Hold POW for the SWR page, All bands, SWEEP, EXIT: the usual screen is as before, with black between its parts. Do the same after a sweep of one band.
415. System menu, System, FUNC Wink is On, below De-FUNC. Off: the light is steady after FUNC, and De-FUNC still turns it off. It is still Off after you turn the radio off and on.

V1.162 (both units, from the page of the flasher):

416. System menu, System, Version: the header says FLASHED and today's date, as in 31 Dec 2026. Is the small word easy to read? The region is at the bottom right.
417. Open the page again after you turn the radio off and on: the same day. The word of the main unit still comes, about half a second later than before.
418. Another day, flash only one of the units: the header has the new day.

V2.0 (both units, from the page of the flasher, as everybody else will do it). It is V1.162 with another number, so these are about the way there:

419. Write down the settings that matter to you. "Go back to stock 1.81" with both units: does the page do what it says at every step, and does the radio work as stock?
420. Refit 2.0 from there, the main unit first. The start-up screen says v2.0. System menu, System, Version: 2.0 for both units, the same letters and digits behind both, and FLASHED with today's date.
421. Your callsign, settings, favorites, CW messages and voice messages: what is still there, and what is not?
422. The head asks the main unit for its number before it does these. TUNE: the window tells the SWR. POW, then the dial: the power goes down to 0.1 W. CW Focus with the decoder on: each letter comes once, and yours are amber, also with a full line. Side Jack, if you use it: the second key sends.
423. The files of the release, at the very end: the Version page has the hash of the commit for both units, and no "local".

A cable in the side jack (V2.0, the head). Turn Break-In off first: then a cable that keys only makes the sidetone, and nothing is sent.

424. "Side Jack" to Straight. The key works as before, also right after you turn the radio on. The same for Paddle, if you have one for that jack. If it is dead, the radio takes your jack for a cable: tell us.
425. Unplug the key, and plug in the USB cable, with its other end in the computer: no tone. Pull the other end out of the computer: no tone. Put it back in, and pull it out again: no tone.
426. Unplug the cable, and plug the key in again: it works a second later.
427. Flash the head with "Side Jack" still on Straight: no tone when the radio starts again, and none when you pull the cable out, whichever end comes first.
428. While the head is flashed, the radio on the page has a red power light, and the light above the arrow blinks like the real one: twice a second while the page says "Erasing", then three times a second.

The page after the transfer that stood still (V2.0, no new firmware; load the page again first):

429. A normal flash of both units: as before. If the page says "Trying again" on the way, it goes on by itself. What happened is in square brackets in "Messages from the radio".
430. Once, on purpose, with the main unit: pull the DC cable at about 20 %, wait 5 s, connect it, and press POWER. The page starts from the beginning by itself, without a click and without loading it again.
431. The same with the head unit, and VOL held in when you press POWER.
432. Once more with the USB cable instead: pull it out of the computer at about 20 %. The page says so. Do what it says, and it works again without loading the page.

Red TX only while the radio transmits (V2.0, the main unit):

433. Each time that you flash the head: afterwards the light is green, and TX is not red. It only happened sometimes, so watch for it for a while.
434. CW with Break-In on, 1 W, on a clear frequency: press PTT and a paddle at the same moment, and let go of both. The radio goes back to receive. Do that ten times.
435. USB with VOX on, 1 W, on a clear frequency: press PTT and say your callsign in the same moment, then let go. The radio goes back to receive, a little later than without VOX. Do that ten times.

The light of FUNC, twice a second (V2.0, the head):

436. Press FUNC and do nothing: its light winks twice a second and is only dark for a moment, until De-FUNC turns it off. Is it easy to see, and even with a busy band on the scope?
437. Click FUNC on the radio of the page: its light has the same rhythm as the real one.

Voice messages that end (V2.1, only the main unit has changed). Low power, a clear frequency, and a message of a few seconds:

438. Turn the radio on, and hold MODE left for a second. The first press sends the message: you hear it, and afterwards the light is green again. Do it three times.
439. The same with a repeat of 5 s: the light is green in the pause. Any button ends it.
440. Press the microphone's PTT in the middle of the message: you are live at once. Let go: the light is green.
441. Only if you have a PTT switch or an amplifier at the accessory socket. The amplifier is keyed for all of the message. The switch does nothing while the message is on the air, and ends the repeats in the pause.

FM for repeaters on 10 m (V2.2, both units). Turn the volume up slowly in FM: it is another level than before.

442. Turn the volume down first. FM on 29.6 MHz without a signal, squelch off: the noise is clearly louder than in stock (14 dB). Make the filter narrower and
     wider: the volume stays about the same. In stock it gets far louder with a narrow filter.
443. System menu, Transmit: FM Tone, FM Shift and FM Deviation are Off, Off and Narrow. Set them for a repeater that you can hear. On its frequency the scope says for example "-100k T100.0" in amber. With Wide, the mode is FM instead of NFM.
444. Turn the dial: at 29.600 and below only the tone is there, at 29.610 the shift comes too. In USB and below 29 MHz there is nothing, and with Wide the mode says NFM again there.
445. On a repeater, 5 W to begin with: listen, then press PTT and say your callsign. The sign stays on the scope. When you let go, you hear the repeater's carrier for a moment, or its beep. If not, try more power, and check the tone.
446. Ask for a report: is the voice clear, and is it as loud as the others? Compare Narrow and Wide.
447. With FM Tone on you do not hear a hum under the repeater's voices. With FM Tone off there may be one, if the repeater sends a tone.
448. If you have another receiver: 29.54 MHz is where you are heard when the dial is at 29.64, and with FM Shift off it is 29.64. A broadcast radio or an HT for 2 m beside the G90 can do it, too, on a harmonic. Use 1 W, FM Shift on and
     FM Tone 250.3, and give your callsign. Dial at 29.6667: your voice is on 88.7 MHz, and with FM Shift off it is not. Dial at 29.6700: the HT is on 147.850 MHz with its tone squelch at 250.3. It opens, and stays shut when the G90 has
     another tone. Its audio is bad there, which does not matter. Good on the owner's radio (2027-01-01), except that FM Shift off was not reported.
449. An FM voice message, if you have recorded one, opens the repeater as well. Keep it short.
450. Turn the radio off and on: the three settings are still there.

The page saves and restores the voice messages (V2.2, the main unit, and the page on this computer). The first try, on 2027-01-01, saved them, but the page gave up waiting for the radio after the transfer, and they only came
back after another restart and "Try again". Since then the page waits, and it only saves and restores when somebody clicks. The owner says that this "works well" (2027-01-01):

451. At the main unit, the three steps are as always. Below them: "The update erases them", with "Save them first". Leave that alone once and flash: nothing about messages comes up. (Only if there are none to lose.)
452. Record two messages, one short and one of 15 s, and listen to both. Write down where they are.
453. "Save them first", cable in, radio on, Save. About 6 s for a message of 15 s. Then the page names both. They are still in the radio.
454. "Flash the main unit". **Does the radio restart by itself, or does the page ask for POWER?** Both are fine, but please write down which it is, and if the speaker clicks.
455. After the transfer the page offers to restore them. Click Restore at once, while the radio still counts down. The page says "Wait until your radio is on" and goes on by itself, without another restart.
456. It says "2 voice messages restored". They are in the same places, the others are EMPTY, and both sound as before. Turn the radio off and on and listen to one again.
457. Once more, with "Do this later". The last page and the first page offer to restore them, also after the page was closed. The WAV files play on the computer.
458. Nothing else has changed at the jack: with a terminal at 115200 baud the radio still prints its page once a second, and CAT at the CI-V jack works.

SAVE cannot lock the radio any more (V2.2, both units). Once it stayed at "ONE MOMENT", and only without DC did the radio come back. With the fix it is "working well" (2027-01-01):

459. Record and SAVE ten times, short messages and some of 15 s. Each time "ONE MOMENT" for a second or two, and then "SAVED". Listen to the last one.
460. SAVE, and press EXIT while it says "ONE MOMENT": the page closes. The scope goes on after a second, and the message is there.
461. On the page of a message, hold POWER: the radio turns off. The same in the editor of a CW message, which does not save then.
462. If it should stay at "ONE MOMENT" once more: wait. After 9 s it says "NO ANSWER", and EXIT closes the page. Does the scope move then? Does POWER turn the radio off? Is the message there the next time? That says which unit it was.
463. Turn the radio off ten times: hold POWER until the screen is dark, and let go. Some of them with the USB cable in the COMM jack. Each time the sound stops, the light of the microphone goes out, and nothing comes back within 15 s. With
     the local build `c8d8a0` the main unit went on or started again. Since `8eb7b1` it "works nicely" (2027-01-01).

No short line beside the dial when the relay clicks back to receive (V2.2, the main unit). With the local build `8eb7b1` the owner saw one about 500 Hz from the dial, on the radio's own scope (2027-01-01).
With `6d88c9` there is "nothing in sight", with a CW tone of 500 and of 800 Hz (2027-01-01):

464. CW with a paddle, BK Delay 100 ms, RX Delay 53 ms, the span as it was then. Send a few letters at low power on a clear frequency, give your callsign, and watch the place one CW tone below the dial. No line comes up when the relay clicks.
465. The same at 48 kHz and at a narrow span, and with VFO Scroll if you use it.
466. The rest of the scope moves again as early as before. Only a narrow strip one CW tone from the dial stands still for a second.
467. If there is still a line: change CW Tone from 500 to 800 Hz. If the line moves along, it is where the receiver is tuned. Please write down the span, how long it stays, and if it is there in USB, too.

The transmitter is off before the radio tunes back (V2.2, the main unit). Nobody has seen the fault on the air. With 2.2 "everything seems fine" (2027-01-01), without another receiver:

468. CW with BK Delay 0 ms, and once with a straight key. You hear the band again as early as before, and there is no new thump or noise. With another receiver, listen one CW tone below the dial: nothing when the relay clicks.
469. Hold TUNE: it finds a match as before, and the receiver comes back after it.

A radio whose serial number does not start with V (the page only, no new firmware). Not seen on a radio yet:

470. Flash the head unit with the page. Press POWER, with or without VOL held in: the page shows "Erasing" within a second or two, and never says that the radio is already on.
471. After the main unit, "Messages from the radio" ends with "Please reboot your rig." If you restore voice messages then, the page asks you to disconnect the DC power cable first.
472. Then the radio itself: the start-up screen shows G90 Refit, Version shows the same number for both units, and the radio receives and transmits.

Flashing the head erased the messages kept by the builds before `on-radio-2026-12-22-xit`. Later ones keep them next to the
settings, and there they do survive (seen on 2026-12-22). From 2.0 to stock 1.81 and back to 2.0, all of the owner's settings were still there (seen on 2026-12-31). A factory reset has not been tried on the radio.
