package page

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// The voice messages are in the main unit, and flashing it erases them. Who wants to keep them saves them first, and restores them after it. Each is a click of
// its own, and nobody has to.

// has2 is a radio with Refit that is on and has two messages. What comes into it can take them.
const has2 = `
	const { voice } = await import('/tests/radio.mjs');
	r.voices = [voice(70000), null, voice(8000, 2), null], r.gets = true, window.before = r.voices.map(v => v && v.sum);
	r.isOn(); `

const (
	areBack = `JSON.stringify(radio.voices?.map(v => v && v.sum)) === JSON.stringify(window.before)`
	cells   = "document.querySelectorAll('.cell').length === 3 && !!document.querySelector('#start')"
)

// toMain is the page at the step for the main unit.
func toMain(t *testing.T) tab {
	t.Helper()
	p := open(t, usualWide, usualHigh)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.is("#title", "Flash the main unit")
	return p
}

// toSave is the page when it is about to save them.
func toSave(t *testing.T) tab {
	t.Helper()
	p := toMain(t)
	p.click("#save-voices")
	p.is("#title", "Save your voice messages")
	return p
}

// toRestore has saved them and flashed the main unit, and there it offers to restore them.
func toRestore(t *testing.T, more string) tab {
	t.Helper()
	p := toSave(t)
	p.flash(firmware.Main, has2+more)
	p.is("#todo", "2 voice messages saved")
	p.click("#start")
	p.is("#title", "Restore your voice messages")
	return p
}

func TestSavingAndRestoringTheVoiceMessages(t *testing.T) {
	t.Parallel()
	p := toSave(t)
	p.wait(cells)
	p.shoot("1-save")
	p.flash(firmware.Main, has2)
	p.said("Saving, ")
	p.said("until this page has your messages.")
	p.is("#todo", "2 voice messages saved")
	p.has("#now", "Messages 1 and 3 are in this browser now.")
	p.shoot("2-saved")
	p.click("#start") // it is on, so it starts again by itself
	p.wait("/^Writing, [1-9][0-9]%$/.test(" + howFar + ")")
	check.That(t, !strings.Contains(p.text("#panel"), "voice"), "it still speaks of them")
	p.is("#title", "Restore your voice messages")
	p.received(today(t, firmware.Main))
	p.wait(cells)
	check.That(t, strings.Contains(p.text("#panel"), "This page has messages 1 and 3. It waits until your radio is on."), "it says %s", p.text("#panel"))
	p.shoot("3-restore")
	pause(1000)
	check.That(t, ask[bool](p, "radio.voices.every(v => !v) && !radio.asked.includes('P')"), "nobody has clicked Restore yet")
	p.click("#start")
	p.is("#todo", "2 voice messages restored")
	p.has("#now", "Messages 1 and 3 are in your radio again.")
	check.That(t, ask[bool](p, areBack), "they are not as before")
	p.shoot("4-restored")
	check.That(t, !ask[bool](p, `/POWER|off and on/.test(document.body.dataset.said)`), "it asks for the POWER button: %s", ask[string](p, "document.body.dataset.said"))
	log := ask[string](p, "document.querySelector('#log').textContent")
	check.That(t, strings.Contains(log, "[saved voice messages: 1 (8.8 s), 3 (1.0 s)]") && strings.Contains(log, "[restored voice messages: 1, 3]"), "the log: %s", log)
	check.That(t, !strings.ContainsAny(log, "{}~|"), "there is data in the log: %s", log)

	// Somebody can have them as files, too.
	into := t.TempDir()
	_, err := chromedp.CallBrowser(p.ctx, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorAllow,
		BrowserContextID: chromedp.FromContext(p.ctx).BrowserContextID, DownloadPath: into})
	check.That(t, err == nil, "%v", err)
	p.click("#voices")
	for n, samples := range map[int]int{1: 70000, 3: 8000} {
		var have []byte
		for range 200 {
			if have, _ = os.ReadFile(filepath.Join(into, fmt.Sprintf("G90 voice message %d.wav", n))); len(have) >= 44+2*samples {
				break
			}
			pause(50)
		}
		check.Equal(t, len(have), 44+2*samples, "bytes of message", n)
		check.Equal(t, int(binary.LittleEndian.Uint32(have[24:])), 8000, "samples a second")
	}
	p.click("#on")
	p.is("#title", "Flash the head unit")
}

// Who does not click there gets the same steps as ever, and the page asks the radio for nothing.
func TestNobodyHasToSaveTheMessages(t *testing.T) {
	t.Parallel()
	p := toMain(t)
	p.has(".strip", "The update erases them.")
	p.flash(firmware.Main, has2+"r.switchOff(500); r.switchOn(20000)")
	p.is("#title", "Flash the head unit")
	check.That(t, ask[bool](p, "!radio.asked.length"), "the page asks for %s", ask[string](p, "radio.asked.join()"))
	check.Equal(t, strings.Contains(ask[string](p, "document.body.dataset.said"), "oice message"), false)
}

func TestARadioWithoutMessagesToSave(t *testing.T) {
	t.Parallel()
	p := toSave(t)
	p.flash(firmware.Main, "r.stock = true; r.isOn()") // its firmware cannot send them
	p.is("#todo", "Your radio cannot send its messages")
	p.shoot("older")
	p.click("#on")
	p.is("#title", "Flash the main unit")
	p.click("#save-voices")
	p.flash(firmware.Main, has2+"r.voices = [null, null, null, null]")
	p.is("#todo", "Nothing to save")
	p.click("#start")
	p.is("#title", "Flash the head unit") // and there is nothing to restore
}

// The supply does not hold while it starts again. Then somebody has to press POWER, and the page says so.
func TestTheRadioGoesOffInsteadOfStartingAgain(t *testing.T) {
	t.Parallel()
	p := toSave(t)
	p.flash(firmware.Main, has2+"r.faults.drops = true")
	p.is("#todo", "2 voice messages saved")
	p.click("#start")
	p.is("#todo", "Press POWER on your radio")
	ask[any](p, "(radio.switchOn(radio.now() + 1000), 0)")
	p.is("#title", "Restore your voice messages")
}

func TestTheMessagesCannotBeSaved(t *testing.T) {
	t.Parallel()
	p := toSave(t)
	p.flash(firmware.Main, has2+"r.faults.mutes = 'G'")
	p.is("#todo", "Voice messages not saved")
	check.Equal(t, p.text("#now"), "The radio stopped answering.")
	check.That(t, ask[bool](p, "!!radio.voices && !radio.menus"), "the radio is not as it was")
	p.shoot("not-saved")
	p.click("#back")
	p.is("#title", "Flash the main unit")
	p.has(".strip", "The update erases them.")
	p.click("#save-voices")
	ask[any](p, "(radio.faults.mutes = '', 0)")
	p.click("#start")
	p.is("#todo", "2 voice messages saved")
}

// The radio is not there yet, or does not answer: the page says what to do and goes on by itself.
func TestTheMessagesCannotBePutBack(t *testing.T) {
	t.Parallel()
	p := toRestore(t, "r.faults.worn = true")
	ask[any](p, "(radio.faults.mutes = 'L', 0)")
	p.click("#start")
	p.is("#todo", "Turn your radio off and on again")
	p.shoot("again")
	ask[any](p, "(radio.faults.mutes = '', radio.switchOff(radio.now() + 1000), radio.switchOn(radio.now() + 3000), 0)")
	p.is("#todo", "Voice messages not restored")
	p.has("#panel", "The copy stays in this browser")
	p.shoot("not-restored")
	ask[any](p, "(radio.faults.worn = false, 0)")
	p.click("#start")
	p.is("#todo", "2 voice messages restored")
	check.That(t, ask[bool](p, areBack), "they are not as before")
}

// The main unit of an older radio says "Please reboot your rig." after an update, and then POWER does nothing until the DC cable has been out.
func TestRestoringTheMessagesOfAnOlderRadio(t *testing.T) {
	t.Parallel()
	p := toRestore(t, older)
	p.wait(cells)
	p.has("#panel", "Disconnect the DC power cable, wait 5 seconds, and connect it again. Then press POWER.")
	check.That(t, !strings.Contains(p.text("#panel"), "by itself"), "it says %s", p.text("#panel"))
	p.shoot("restore-older")
	p.click("#start")
	p.is("#todo", "Press POWER on your radio")
	ask[bool](p, "(radio.switchOff(radio.now()), radio.switchOn(radio.now() + 3000), true)")
	p.is("#todo", "2 voice messages restored")
	check.That(t, ask[bool](p, areBack), "they are not as before")
}

// Another day, and by then there is a new one.
func TestRestoringTheMessagesLater(t *testing.T) {
	t.Parallel()
	p := toRestore(t, "")
	p.click("#later")
	p.is("#title", "Flash the head unit")
	p.click("#skip")
	p.is("#title", "That's it. 73!")
	p.has(".strip", "Messages 1 and 3 are saved on this page. They are not in your radio yet.")
	p.shoot("done")
	p.do(chromedp.Reload())
	p.ready()
	p.click("#restore-voices")
	p.is("#title", "Restore your voice messages")
	p.wait(cells)
	p.shoot("restore")
	p.click("#back")
	p.is("#title", "Refit your G90")
	p.click("#restore-voices")
	p.flash(firmware.Main, "const { voice } = await import('/tests/radio.mjs'); r.voices = [null, null, voice(900, 9), null]; r.isOn()")
	p.is("#todo", "1 voice message restored")
	p.is("#now", "Message 1 is in your radio again. Message 3 did not change, because your radio has a newer one there.")
	check.Equal(t, ask[string](p, "radio.voices.map(v => v ? v.samples : 0).join()"), "70000,0,900,0")
	p.click("#on")
	p.is("#title", "Refit your G90")
	check.Equal(t, p.count("#restore-voices"), 0) // and this browser has forgotten them
}

// To stock, which cannot take them, and back another day.
func TestTheMessagesWaitForRefit(t *testing.T) {
	t.Parallel()
	p := toMain(t)
	p.click("#back")
	p.click("#goal-stock")
	p.click("#go")
	p.click("#save-voices")
	p.flash(firmware.Main, has2+"r.gets = false")
	p.has("#now", "You can restore them when you install Refit again.")
	p.click("#start")
	p.is("#title", "Flash the head unit")
	p.click("#skip")
	p.is("#title", "That's it. 73!")
	p.has(".strip", "You can restore them when you install Refit again.")
	p.shoot("stock")

	p.do(chromedp.Reload())
	p.ready()
	p.click("#go")
	p.has(".strip", "Messages 1 and 3 are saved on this page.")
	p.shoot("main")
	p.flash(firmware.Main, "r.switchOn(3000); r.gets = true")
	p.is("#title", "Restore your voice messages")
	p.click("#start")
	p.is("#todo", "2 voice messages restored")
	check.Equal(t, ask[string](p, "radio.voices.map(v => v ? v.samples : 0).join()"), "70000,0,8000,0")
}

// Nothing is erased, so Stop only stops.
func TestStoppingWhileItSaves(t *testing.T) {
	t.Parallel()
	p := toSave(t)
	ask[any](p, "(window.confirm = text => { window.asked = text; return true; }, 0)")
	p.flash(firmware.Main, has2+"const does = r.request.bind(r); r.request = byte => { if (!r.asked.includes('G')) does(byte); }") // one answer, and no more
	p.said("Saving, ")
	p.click("#stop")
	p.wait(cells)
	p.is("#title", "Save your voice messages")
	check.That(t, ask[bool](p, "!window.asked && !radio.menus"), "it asks %s", ask[string](p, "String(window.asked)"))
	ask[any](p, "(delete radio.request, 0)")
	p.click("#start")
	p.is("#todo", "2 voice messages saved")
}
