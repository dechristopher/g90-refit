package page

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

const (
	realSite = "https://g90refit.com/"
	counter  = "https://bits.rollstone.net/api/event"
)

type event struct {
	Name  string            `json:"n"`
	URL   string            `json:"u"`
	Props map[string]string `json:"p"`
}

// counted is what the page has sent to the statistics, and what it should not have asked for.
type counted struct {
	lock  sync.Mutex
	all   []event
	wrong []string
}

func (c *counted) first() event {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.all[0]
}

// flashed checks how each flash has ended, by what the statistics know of it. The page does not wait for them, so the last one may still be on its way.
func (c *counted) flashed(t *testing.T, want ...string) {
	t.Helper()
	var all []string
	for range 100 {
		all = nil
		c.lock.Lock()
		for _, one := range c.all {
			if one.Name == "Flash" {
				all = append(all, one.Props["unit"]+", "+one.Props["firmware"]+": "+one.Props["result"])
			}
		}
		c.lock.Unlock()
		if len(all) >= len(want) {
			break
		}
		pause(50)
	}
	check.Equal(t, all, want)
}

// onTheSite opens the page at its real address, where it counts, and with its real policy. Nothing leaves this computer: the test answers every request
// itself. blocked: as with a browser that lets nothing through to the statistics.
func onTheSite(t *testing.T, blocked bool) (tab, *counted) {
	t.Helper()
	check.NeedsStock(t)
	all, err := started()
	if errors.Is(err, browser.ErrNone) {
		t.Skip(err)
	}
	check.That(t, err == nil, "%v", err)
	c, refit := &counted{}, release(t)
	var ctx context.Context
	answer := func(ev *fetch.EventRequestPaused) {
		reply := fetch.FulfillRequestParams{RequestID: ev.RequestID, ResponseCode: 404}
		name, ours := strings.CutPrefix(ev.Request.URL, realSite)
		switch {
		case ours:
			name, _, _ = strings.Cut(name, "?")
			if name == "" {
				name = "index.html"
			}
			if body, err := os.ReadFile(filepath.Join(web(), filepath.FromSlash(name))); name == "firmware/refit.json" {
				reply.ResponseCode, reply.Body = 200, []byte(refit)
			} else if err == nil {
				reply.ResponseCode, reply.Body = 200, body
			}
			kind := mime.TypeByExtension(path.Ext(name))
			if strings.HasSuffix(name, ".mjs") || strings.HasSuffix(name, ".js") {
				kind = "text/javascript"
			}
			reply.ResponseHeaders = []*fetch.HeaderEntry{{Name: "Content-Type", Value: kind}}
		case ev.Request.URL == counter:
			var body []byte
			for _, part := range ev.Request.PostDataEntries {
				body = append(body, part.Bytes...)
			}
			var one event
			err := json.Unmarshal(body, &one)
			c.lock.Lock()
			if c.all = append(c.all, one); err != nil || ev.Request.Method != "POST" {
				c.wrong = append(c.wrong, ev.Request.Method+" "+string(body))
			}
			c.lock.Unlock()
			reply.ResponseCode, reply.ResponseHeaders = 202, []*fetch.HeaderEntry{{Name: "Access-Control-Allow-Origin", Value: "*"}}
		default:
			c.lock.Lock()
			c.wrong = append(c.wrong, "it asks for "+ev.Request.URL)
			c.lock.Unlock()
		}
		chromedp.Do(ctx, func(ctx context.Context, t *chromedp.Target) (none chromedp.Void, err error) {
			if blocked && !ours {
				_, err = cdp.Call(ctx, t, fetch.FailRequest, fetch.FailRequestParams{RequestID: ev.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
			} else {
				_, err = cdp.Call(ctx, t, fetch.FulfillRequest, reply)
			}
			return none, err
		})
	}
	ctx, end := chromedp.NewContext(all, chromedp.WithNewBrowserContext(), chromedp.WithListener(func(ev any) {
		if ev, ok := ev.(*fetch.EventRequestPaused); ok {
			go answer(ev)
		}
	}))
	t.Cleanup(func() {
		end()
		c.lock.Lock()
		defer c.lock.Unlock()
		check.Equal(t, len(c.wrong), 0, "%q", c.wrong)
	})
	p := tab{t, ctx}
	intercept := func(ctx context.Context, t *chromedp.Target) (none chromedp.Void, err error) {
		_, err = cdp.Call(ctx, t, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "http*"}}})
		return none, err
	}
	const somebody = "Object.defineProperty(navigator, 'webdriver', { value: false });" // and not a program, which it would not count
	check.That(t, chromedp.Do(ctx, browser.OnEveryPage(port+somebody), focused, intercept) == nil, "no tab")
	p.do(chromedp.EmulateViewport(usualWide, usualHigh), chromedp.Navigate(realSite))
	p.ready()
	return p, c
}

// How each flash has ended is counted once, with the unit and whose firmware it was.
func TestTheStatisticsKnowHowAFlashEnded(t *testing.T) {
	t.Parallel()
	p, c := onTheSite(t, false)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.flash(firmware.Main, "r.switchOn(3000); r.faults[20] = { error: true }")
	p.has("#now", "could not erase or write")
	p.radio(firmware.Main, "r.switchOn(3000)")
	p.is("#title", "Flash the head unit")
	p.received(today(t, firmware.Main))
	p.flash(firmware.Head, "r.switchOn(60000)")
	p.click("#stop") // nothing has happened yet, so there is nothing to count
	p.has("#start", "")
	p.flash(firmware.Head, "r.switchOn(3000, { held: true })")
	p.wait("/^Writing, [2-7][0-9]%$/.test(" + howFar + ")")
	ask[bool](p, "(window.confirm = () => true, true)")
	p.click("#stop")
	p.has("#now", "this unit has no firmware now")
	want := []string{"Main unit, Refit: The radio could not erase or write", "Main unit, Refit: Finished", "Head unit, Refit: Stopped by the user"}
	c.flashed(t, want...)
	check.Equal(t, c.first(), event{Name: "pageview", URL: realSite})

	p.do(chromedp.Reload())
	p.ready()
	p.click("#goal-stock")
	p.click("#go")
	p.flash(firmware.Main, "r.switchOn(3000)")
	p.is("#title", "Flash the head unit")
	want = append(want, "Main unit, Stock: Finished")
	c.flashed(t, want...)

	p.do(chromedp.Reload())
	p.ready()
	p.click("#goal-own")
	p.choose(stock("Disp", "1.81"))
	p.click("#go")
	p.is("#title", "Flash the head unit")
	p.flash(firmware.Head, "r.switchOn(3000, { held: true })")
	p.is("#title", "That's it. 73!")
	c.flashed(t, append(want, "Head unit, Own file: Finished")...)
}

// Many people block statistics, and the server may be down. The page must not mind.
func TestFlashingWithoutTheStatistics(t *testing.T) {
	t.Parallel()
	p, c := onTheSite(t, true)
	p.choose(stock("Main", "1.81"), stock("Disp", "1.81"))
	p.has("#panel", "Both files verified")
	p.click("#go")
	p.flash(firmware.Main, "r.switchOn(3000)")
	p.is("#title", "Flash the head unit")
	p.received(today(t, firmware.Main))
	p.flash(firmware.Head, "r.switchOn(3000, { held: true })")
	p.is("#title", "That's it. 73!")
	p.received(today(t, firmware.Head))
	c.flashed(t, "Main unit, Refit: Finished", "Head unit, Refit: Finished") // it has tried
}
