package cw

import (
	"strings"
	"testing"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The callsign of the start-up screen is written on the same page as a CW message. tests/saved looks where it is kept.

const callsignAt = 0x2000587C

// callsign is what the start-up screen shows. The flash has to have the same.
func callsign(h *emu.Head) string {
	h.T.Helper()
	now := h.Read(callsignAt, 28)
	check.Equal(h.T, h.Read(emu.CallsignPage, 28), now, "the page in the flash")
	head := emu.AsWords(now[:8])
	length := 0
	if head[0] == 0xAA {
		length = head[1]
		check.That(h.T, length > 0, "it is there, and has no letters")
	}
	check.That(h.T, len(strings.Trim(string(now[8+length:]), "\x00")) == 0, "something is behind it: %q", now)
	return string(now[8 : 8+length])
}

// withCallsign is a radio with one, and what it writes into the flash from now on.
func withCallsign(t *testing.T, mode int, text string) (h *emu.Head, writes *int) {
	t.Helper()
	h, writes = emu.NewHeadIn(t, emu.Boot{Mode: mode}, emu.HeadPatches()...), new(int)
	h.Call(0x0800BCC0)
	if text != "" {
		EditCallsign(h, append(EditTypedCallsign(text), SaveText)...)
		check.Equal(t, callsign(h), text)
	}
	write := h.OnFlash
	h.OnFlash = func(at int, data []byte) { *writes++; write(at, data) }
	return h, writes
}

func TestWritingTheCallsign(t *testing.T) {
	t.Parallel()
	del, space, dial := EditKey(KeyNB, 3), EditKey(KeyFilter, 3), EditKey(KeyDial, 3)
	const long = "ABCDEFGHIJKLMNOPQRS" // 19 letters, as many as stock has
	for name, c := range map[string]struct {
		before string
		does   []any
		want   string
	}{
		"the first one":            {"", []any{EditTypedCallsign("KF1BER")}, "KF1BER"},
		"a sign and a space":       {"", []any{EditTypedCallsign("KI7QCF/P - 5"), space, dial}, "KI7QCF/P - 5 5"},
		"another one":              {"KF1BER", []any{times(6, del), EditTypedCallsign("NR7Y")}, "NR7Y"},
		"in the middle":            {"K4WL", []any{EditKnob(-2), EditTypedCallsign("S")}, "K4SWL"},
		"with the volume knob":     {"K4WL", []any{EditVolume(-2), EditTypedCallsign("S")}, "K4SWL"},
		"at the beginning":         {"F1BER", []any{EditKey(KeyVolume, 3), EditTypedCallsign("K")}, "KF1BER"},
		"all of it is deleted":     {"KF1BER", []any{times(9, del)}, ""},
		"it is full":               {"", []any{EditTypedCallsign(long + "TU"), space}, long},
		"the pause has no meaning": {"NR7Y", []any{times(4, EditKey(KeyAGC, 3)), EditKey(KeyCmp, 3)}, "NR7Y"},
	} {
		check.Each(t, name, func(t *testing.T) {
			h, _ := withCallsign(t, USB, "")
			h.Write(emu.MessagesPage, Messages(map[int]Message{1: {Text: "CQ CQ CQ DE KF1BER KF1BER K"}}, [4]byte{})) // it is in the memory of the page, too
			EditCallsign(h, edits(EditTypedCallsign(c.before), SaveText)...)
			script := []Edit{}
			for _, does := range append(c.does, SaveText) {
				if one, ok := does.(Edit); ok {
					script = append(script, one)
				} else {
					script = append(script, does.([]Edit)...)
				}
			}
			EditCallsign(h, script...)
			check.Equal(t, callsign(h), c.want)
		})
	}
}

func TestEXITLeavesTheCallsign(t *testing.T) {
	t.Parallel()
	h, writes := withCallsign(t, USB, "KF1BER")
	EditCallsign(h, append(EditTypedCallsign("QQ"), QuitText)...)
	check.Equal(t, callsign(h), "KF1BER")
	check.Equal(t, *writes, 0)
}

// The paddle writes, as in a message, and does not transmit: the main unit is told that a page is open, in every mode. A callsign is one word, so there
// are no spaces.
func TestThePaddleWritesTheCallsign(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, CWR, USB, LSB, AM, FM, LData, UData} {
		h, _ := withCallsign(t, mode, "")
		h.Put(FromMain+8, 0)
		open := 0
		look := EditDo(func() { open = h.Byte(EditorIsOpen) })
		EditCallsign(h, edits(EditDial(0), look, keying(h)(" KF1 BER /P"), SaveText)...)
		check.Equal(t, callsign(h), "KF1BER/P", "mode ", mode)
		check.Equal(t, open, 1)
		check.Equal(t, h.Byte(EditorIsOpen), 0)
	}
}

func TestThePageOfTheCallsign(t *testing.T) {
	t.Parallel()
	for _, mode := range []int{CW, USB} {
		h, _ := withCallsign(t, mode, "")
		h.Call(0x0800BCC0)
		main := h.Look()
		var r emu.Reader
		look := EditDo(func() { r = emu.Reader{Picture: h.Look(), T: t} })
		page := func(does ...any) { EditCallsign(h, edits(append(does, EditDial(0), look, QuitText)...)...) }
		large := func(x, y int, want string, ink uint16) {
			t.Helper()
			text := r.Text(x, y, len(want), emu.Large)
			check.That(t, text.Text == want && text.On(emu.Black, ink), "at %d, %d is %v", x, y, text)
		}
		page()
		large(3, 0, "Callsign", emu.White)
		for x, key := range map[int]string{2: "SAVE", 68: "DEL", 126: "EXIT"} {
			large(x, 113, key, emu.White)
		}
		check.That(t, r.All(0, 16, emu.WIDTH, 17, emu.Gray), "there is no line below the title")
		check.Equal(t, r.Text(126, 5, 5, emu.Small).Text, " 0/19")
		check.Equal(t, r.Text(3, 99, 25, emu.Small).Text, "Shown when you turn it on")
		check.Equal(t, r.Text(3, 30, 24, emu.Small).Text, "SEND CW OR TURN THE DIAL")
		for n, c := range CallsignLetters[:40] {
			check.Equal(t, r.Cell(4+n%13*12, 53+n/13*11, emu.Small).Letter, byte(c), "cell ", n)
		}
		check.Equal(t, r.Text(4+40%13*12, 53+40/13*11, 5, emu.Small).Text, "SPACE")
		check.That(t, *h.LCD == *main, "the main screen is not as before")

		page(EditTypedCallsign("KF1BER"), EditKnob(-2)) // large, with the caret below the E
		large(3, 25, "KF1BER             ", emu.White)
		check.Equal(t, r.Text(126, 5, 5, emu.Small).Text, " 6/19")
		for _, y := range []int{39, 40} {
			amber := Where(r.Picture[y][:], func(c uint16) bool { return Same(c, InAmber) })
			check.Equal(t, amber, []int{35, 36, 37, 38, 39, 40, 41, 42}, "row ", y)
		}
	}
}

func TestThePageOfTheCallsignSaysWhetherItIsSaved(t *testing.T) {
	t.Parallel()
	for _, works := range []bool{true, false} {
		h, _ := withCallsign(t, USB, "NR7Y")
		if !works {
			h.OnFlash = func(int, []byte) {} // nothing gets there
		}
		says, waits := "", 0
		EditCallsign(h, edits(EditTypedCallsign("K"), EditDo(func() {
			before := h.OnDelay
			h.OnDelay = func(ms int) {
				if ms > 100 {
					row := emu.Reader{Picture: h.LCD, T: t}.Text(35, 99, 19, emu.Small)
					check.That(t, Same(row.Inks[0], InAmber) && h.LCD.Blank(0, 99, 35, 107), "beside %v is something else", row)
					says, waits = strings.TrimSpace(row.Text), ms
				}
				before(ms)
			}
		}), SaveText)...)
		want := map[bool]string{true: "SAVED", false: "SAVE FAILED"}[works]
		check.Equal(t, says, want)
		check.Equal(t, waits, map[bool]int{true: 400, false: 3000}[works])
	}
}

// After FUNC the same key has something else, and a short press goes through the memories.
func TestHoldingVMOpensThePage(t *testing.T) {
	t.Parallel()
	d := NewSaved(t)
	d.Call(0x0800BCC0)
	before, opened, polls := d.Look(), false, 0
	d.OnDelay = func(int) {
		polls++
		if r := (emu.Reader{Picture: d.LCD, T: t}); d.LCD.Blank(0, 0, 3, 14) && !opened {
			if title, err := r.TryText(3, 0, 8, emu.Large); err == nil && title.Text == "Callsign" {
				opened = true
			}
		}
		if opened {
			switch polls % 20 {
			case 0:
				d.Put(emu.Keys, KeyVM)
			case 10:
				d.Put(emu.Keys, 0)
			}
		}
		check.That(t, polls < 2000, "it does not close")
	}
	d.Hold(KeyVM)
	check.That(t, opened, "it does not open")
	for y := 12; y < 53; y++ { // the voltage, the meter and the scope wait for a frame
		check.That(t, d.LCD[y] == before[y], "row %d of the main screen is another one", y)
	}
}
