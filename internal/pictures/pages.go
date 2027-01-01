package pictures

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

// Composed is one of these: its name, its file, and what makes it. root: the folder of the project.
type Composed struct {
	Name, File string
	Make       func(ctx context.Context, root string) ([]byte, error)
}

// Pages are the pictures that are made of others, or of a page, by their files. They need a browser.
var Pages = []Composed{{"zoom", "docs/images/zoom.gif", readmeFilm}, {"flasher", "docs/images/flasher.png", flasher}, {"banner", "docs/images/banner.png", banner},
	{"share", "web/share.png", share}}

// flasher is the page itself, as it is with a release of this version. The one in web/firmware is older, or there is none.
func flasher(ctx context.Context, root string) ([]byte, error) {
	release, err := thisVersion(root)
	if err != nil {
		return nil, err
	}
	return shot(ctx, root, "web/", map[string]string{"web/firmware/refit.json": string(release)}, 1240, 900, 1.5)
}

// thisVersion is a release that changes nothing. The page only shows its number.
func thisVersion(root string) ([]byte, error) {
	p, err := firmware.Find(root)
	if err != nil {
		return nil, err
	}
	files := map[firmware.Unit]firmware.NamedFile{}
	for _, unit := range []firmware.Unit{firmware.Main, firmware.Head} {
		patches, err := p.Patches(unit)
		if err != nil {
			return nil, err
		}
		stock, err := p.Stock(patches)
		if err != nil {
			return nil, err
		}
		files[unit] = firmware.NamedFile{Name: stock.Name(), Data: stock.File}
	}
	return p.Pack(files, "picture")
}

// placed puts pictures of the radio on a page.
func placed(at []picture) (html string) {
	for _, p := range at {
		html += fmt.Sprintf(`<img src="/docs/images/%s.png" style="left:%dpx;top:%dpx;width:%dpx">`, p.name, p.x, p.y, p.width)
	}
	return html
}

type picture struct {
	name        string
	x, y, width int
}

// around is the radio of the flasher page, so large that the logo is on its screen. It is a background, so it is dim, and without the words that the logo and the screens would cut.
// It is there twice: the one below is as dark as the page and hides the lines of the map, which would shine through the other.
func around(left, top, width int) string {
	return fmt.Sprintf(`<style>.stage { position: absolute; left: %dpx; top: %dpx; width: %dpx; margin: 0; } .stage svg { position: absolute; inset: 0; } .stage svg + svg { opacity: .65; }
		.stage svg:first-child * { fill: var(--back) !important; stroke: var(--back) !important; filter: none !important; } .stage .name, .stage .kind, .stage .sdr { display: none; }</style>
		<div class="stage" data-func="steady"></div>
		<script type="module">import { front } from "/web/js/drawings.js"; document.querySelector(".stage").innerHTML = front() + front();</script>`, left, top, width)
}

// banner is the head of the README.
func banner(ctx context.Context, root string) ([]byte, error) {
	return shot(ctx, root, "picture.html", page(`<!doctype html><link rel="stylesheet" href="/web/style.css"><style>
		body::before { height: 420px; mask-image: none; } body { overflow: hidden; } body > img { position: absolute; border-radius: 12px; box-shadow: 0 0 0 1px #4a4a4a, 0 14px 40px #000a; }
		.words { position: absolute; left: 239px; top: 58px; text-align: left; }
		.lead { margin: 26px 0 0; font-size: 23px; line-height: 1.45; } .eyebrow { margin-top: 24px; }</style>`+around(-243, -74, 1480)+`
		<div class="words"><img src="/web/logo.svg" width="370" height="90"><p class="lead">An open-source patch set<br>for the Xiegu G90</p><p class="eyebrow">Refit 2.1 for OEM 1.81</p><p>by KF1BER</p></div>`+
		placed([]picture{{"swr-bands", 772, 66, 262}, {"refit-main", 990, 66, 262}, {"cw-focus", 842, 126, 340}})), 1280, 420, 2)
}

// share is what a link to the flasher looks like when somebody posts it.
func share(ctx context.Context, root string) ([]byte, error) {
	return shot(ctx, root, "picture.html", page(`<!doctype html><link rel="stylesheet" href="/web/style.css"><style>
		body::before { height: 630px; mask-image: none; } body { overflow: hidden; text-align: center; } .logo { position: relative; margin: 70px auto 0; }
		.lead { position: relative; margin: 22px auto 0; font-size: 22px; }
		body > img:not(.logo) { position: absolute; border-radius: 13px; box-shadow: 0 0 0 1px #4a4a4a, 0 14px 40px #000a; }</style>`+around(-158, -50, 1680)+`
		<img class="logo" src="/web/logo.svg" width="428" height="104"><p class="lead">An open-source patch set for the Xiegu G90</p>`+
		placed([]picture{{"swr-bands", 92, 330, 330}, {"refit-main", 778, 330, 330}, {"cw-focus", 386, 292, 428}})), 1200, 630, 1)
}

func page(html string) map[string]string { return map[string]string{"picture.html": html} }

// still is for a page whose picture is always the same: it has a cable, nothing moves, and the noise on the radio's screen starts from the same number.
const still = `Object.defineProperty(navigator, 'serial', { value: { getPorts: async () => [] } });
{ let last = 90; Math.random = () => (last = last * 48271 % 2147483647) / 2147483647; }
{ const real = matchMedia; window.matchMedia = asked => real.call(window, asked.includes('prefers-reduced-motion') ? 'all' : asked); }`

// shot is a picture of a page of the project. instead: files that it does not have, or that are different here. The radio is not there.
func shot(ctx context.Context, root, path string, instead map[string]string, width, height int, scale float64) ([]byte, error) {
	address, stop := browser.Serve(root, instead)
	defer stop()
	data, err := browser.Picture(ctx, width, height, scale, browser.OnEveryPage(still),
		chromedp.Navigate(address+path), chromedp.Evaluate[chromedp.Void]("document.fonts.ready", chromedp.EvalAwaitPromise), chromedp.Sleep(900*time.Millisecond))
	if err != nil {
		return nil, err
	}
	p, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return PNG(few(p))
}

// readmeFilm is the film "zoom" for the README, which cannot play those of the page: the dial turns, and one sees less and less of the band.
func readmeFilm(ctx context.Context, root string) ([]byte, error) {
	folder := filepath.Join(root, "web", "films")
	list, err := os.ReadFile(filepath.Join(folder, "zoom.json"))
	if err != nil {
		return nil, err
	}
	var order []int
	if err := json.Unmarshal(list, &order); err != nil {
		return nil, err
	}
	file, err := os.ReadFile(filepath.Join(folder, "zoom.webp"))
	if err != nil {
		return nil, err
	}
	text, err := browser.ToPNG(ctx, file)
	if err != nil {
		return nil, err
	}
	sheet, err := png.Decode(bytes.NewReader(text))
	if err != nil {
		return nil, err
	}
	out, last := &gif.GIF{}, (*image.NRGBA)(nil)
	for n := 0; n < len(order); n += 2 {
		frame := on(framed(sheet.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(place(order[n])), 2, 10), color.NRGBA{13, 17, 23, 255}) // GitHub's own dark
		part := changed(last, frame)
		out.Image = append(out.Image, few(frame.SubImage(part)).(*image.Paletted))
		out.Delay = append(out.Delay, (order[n+1]+5)/10)
		out.Disposal = append(out.Disposal, gif.DisposalNone)
		last = frame
	}
	var made bytes.Buffer
	err = gif.EncodeAll(&made, out)
	return made.Bytes(), err
}

// changed is the smallest part of a picture that has all that is new.
func changed(before, now *image.NRGBA) (part image.Rectangle) {
	if before == nil {
		return now.Bounds()
	}
	for y := range now.Bounds().Dy() {
		for x := range now.Bounds().Dx() {
			if before.NRGBAAt(x, y) != now.NRGBAAt(x, y) {
				part = part.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return part
}
